"""Versioned, hash-checked backups. Never operates on the default home implicitly."""
from __future__ import annotations
import base64
import contextlib
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import sqlite3
import subprocess
import tempfile
import time

STORE = '.ai-doctor-backups-v2'
NAMES = re.compile(r'^(config\.toml|\.env|(?:state|logs|goals)_\d+\.sqlite(?:-wal|-shm)?)$')


def digest(data):
    return hashlib.sha256(data).hexdigest()


def blob(data, mode=0o600):
    return {'exists': True, 'data': base64.b64encode(data).decode('ascii'), 'sha256': digest(data), 'mode': mode & 0o777}


def root_path(home):
    home = Path(home).absolute()
    if home.is_symlink():
        raise ValueError('目标目录包含符号链接，请选择实际目录。')
    if not home.is_dir():
        raise ValueError('目标目录不存在。')
    return home.resolve()


def directory(home, create=False):
    folder = root_path(home) / STORE
    if folder.is_symlink():
        raise ValueError('备份目录不能是符号链接。')
    if create:
        folder.mkdir(mode=0o700, exist_ok=True)
    return folder


def atomic_write(path, data, mode=0o600):
    path = Path(path)
    if path.is_symlink():
        raise ValueError('目标文件是符号链接。')
    fd, name = tempfile.mkstemp(prefix='.ai-doctor-', dir=path.parent)
    try:
        with os.fdopen(fd, 'wb') as out:
            os.chmod(name, mode & 0o777)
            out.write(data); out.flush(); os.fsync(out.fileno())
        os.replace(name, path)
    finally:
        Path(name).unlink(missing_ok=True)


def record_path(home, ident):
    if not re.fullmatch(r'\d{16,30}', ident):
        raise ValueError('备份编号无效。')
    path = directory(home) / (ident + '.json')
    if path.is_symlink():
        raise ValueError('备份清单不能是符号链接。')
    return path


def save(home, ident, data):
    directory(home, True)
    atomic_write(record_path(home, ident), json.dumps(data, ensure_ascii=False).encode(), 0o600)


def capture(path):
    if path.is_symlink():
        raise ValueError('目标文件是符号链接，请先核对。')
    if not path.exists():
        return {'exists': False, 'sha256': None}
    if not path.is_file():
        raise ValueError('目标不是普通文件。')
    return blob(path.read_bytes(), path.stat().st_mode)


def validate_name(name):
    if not NAMES.fullmatch(name):
        raise ValueError('备份中存在越界或不支持的文件名。')


def allowed_root(home, root):
    home = root_path(home); root = root_path(root)
    allowed = {home, home / 'sqlite'}
    # Respect the same sqlite_home resolution used by the vendored engine.
    import tomllib
    config = home / 'config.toml'
    if config.is_file() and not config.is_symlink():
        try:
            value = tomllib.loads(config.read_text()).get('sqlite_home')
            if isinstance(value, str):
                p = Path(value).expanduser(); allowed.add((p if p.is_absolute() else home/p).resolve())
        except (ValueError, OSError):
            pass
    if os.environ.get('CODEX_SQLITE_HOME'):
        allowed.add(Path(os.environ['CODEX_SQLITE_HOME']).expanduser().resolve())
    if root not in allowed:
        raise ValueError('数据库目录与当前配置不一致，已停止恢复。请先核对 sqlite_home。')
    return root


def begin(home, names, kind, root=None):
    home = root_path(home); root = allowed_root(home, root or home)
    names = list(dict.fromkeys(names))
    if not names:
        raise ValueError('没有需要备份的文件。')
    for name in names:
        validate_name(name)
    ident = str(time.time_ns())
    meta = {'version': 2, 'created': datetime.now(timezone.utc).isoformat(), 'kind': kind,
            'root': str(root), 'status': 'pending', 'files': {name: {'before': capture(root/name)} for name in names}}
    save(home, ident, meta)
    return ident


def begin_database(home, root, paths):
    root = allowed_root(home, root)
    names = [p.name for p in paths]
    if not names:
        raise ValueError('未找到可备份的数据库。')
    all_names = [name + suffix for name in names for suffix in ('', '-wal', '-shm')]
    ident = begin(home, all_names, '数据库', root)
    meta = load(home, ident)
    # Online SQLite backup folds WAL into the saved DB. Corrupt originals retain raw bytes + sidecars.
    for name in names:
        fd, temp = tempfile.mkstemp(dir=directory(home), suffix='.sqlite');os.close(fd)
        try:
            try:
                with contextlib.closing(sqlite3.connect((root/name).as_uri()+'?mode=ro', uri=True, timeout=5)) as src:
                    with contextlib.closing(sqlite3.connect(temp)) as dst:
                        if src.execute('pragma quick_check').fetchone()[0] != 'ok':
                            raise sqlite3.DatabaseError('corrupt')
                        src.backup(dst)
                meta['files'][name]['before'] = blob(Path(temp).read_bytes())
                meta['files'][name]['sqlite_valid'] = True
                for suffix in ('-wal','-shm'):
                    meta['files'][name+suffix]['before'] = {'exists': False, 'sha256': None}
            except sqlite3.DatabaseError:
                meta['files'][name]['sqlite_valid'] = False
        finally:
            Path(temp).unlink(missing_ok=True)
    save(home, ident, meta)
    return ident


def finish(home, ident):
    meta = load(home, ident)
    root = allowed_root(home, meta['root'])
    for name, entry in meta['files'].items():
        now = capture(root/name)
        entry['after'] = {'exists': now['exists'], 'sha256': now['sha256']}
    meta['status'] = 'ready'
    save(home, ident, meta)


def load(home, ident):
    if ident.startswith('go:'):
        filename = ident[3:]
        if not re.fullmatch(r'[\w.-]+\.json', filename):
            raise ValueError('旧备份编号无效。')
        path = root_path(home)/'.ai-doctor-backups'/filename
        if path.is_symlink() or path.parent.is_symlink():
            raise ValueError('旧备份路径不能为符号链接。')
        data = json.loads(path.read_text())
        before = blob(base64.b64decode(data.get('Data') or '', validate=True), data.get('Mode', 384)) if data['Existed'] else {'exists':False,'sha256':None}
        return {'version':2,'created':filename[:-5],'kind':'系统代理配置（旧版）','root':str(home),
                'status':'ready' if data.get('Ready') else 'pending','legacy':str(path),
                'files':{'config.toml':{'before':before,'after_go':data.get('After')}}}
    if ident.startswith('proxy:'):
        stamp=ident[6:]
        if not stamp.isdigit():raise ValueError('旧备份编号无效。')
        folder=root_path(home)/'.ai-doctor-tool-backups'/stamp
        if folder.resolve()!=folder:raise ValueError('旧备份路径不能为符号链接。')
        data=json.loads((folder/'manifest.json').read_text())
        if set(data)!={'.env','config.toml'}:raise ValueError('旧备份清单无效。')
        files={}
        for name,entry in data.items():
            before=capture(folder/name) if entry['existed'] else {'exists':False,'sha256':None}
            if entry['existed'] and not before['exists']:raise ValueError('旧备份文件缺失。')
            files[name]={'before':before}
            if 'after' in entry:files[name]['after']={'exists':entry['after'] is not None,'sha256':entry['after']}
        return {'version':2,'created':stamp,'kind':'代理配置（旧版）','root':str(home),'status':'ready' if all('after' in e for e in files.values()) else 'pending','files':files,'legacy':str(folder/'manifest.json')}
    data=json.loads(record_path(home,ident).read_text())
    if data.get('version')!=2:raise ValueError('备份版本不支持。')
    return data


def list_backups(home):
    home=root_path(home);folder=directory(home)
    ids=[p.stem for p in folder.glob('*.json') if p.stem.isdigit()]
    ids += ['go:'+p.name for p in (home/'.ai-doctor-backups').glob('*.json')]
    ids += ['proxy:'+p.parent.name for p in (home/'.ai-doctor-tool-backups').glob('*/manifest.json')]
    rows=[]
    for ident in ids:
        try:
            meta=load(home,ident);ready=meta['status'] in ('ready','restoring')
            rows.append({'ID':ident,'Label':f"{meta['created']} · {meta['kind']} · {meta['status']} · {', '.join(meta['files'])}",
                         'Restorable':ready,'Kind':meta['kind'],'Root':meta['root']})
        except (OSError,ValueError,KeyError,TypeError):
            rows.append({'ID':ident,'Label':ident+' · 备份损坏，不能自动恢复','Restorable':False})
    for root in {home, home/'sqlite'}:
        for p in root.glob('.ai-doctor-db-backup-*'):
            rows.append({'ID':'legacy-db:'+p.name,'Label':p.name+' · 旧数据库备份缺少修改后校验，只供人工核对','Restorable':False,'Kind':'旧数据库','Root':str(root)})
    return sorted(rows,key=lambda x:x['Label'],reverse=True)


def ensure_closed():
    if os.name=='nt':
        text=subprocess.check_output(['tasklist','/FO','CSV'],text=True,timeout=10)
    else:
        text=subprocess.check_output(['ps','-axo','comm='],text=True,timeout=10)
    if any(Path(line.strip().strip('"').split('\",\"')[0]).name.lower() in ('codex','codex.exe','chatgpt','chatgpt.exe') for line in text.splitlines()):
        raise ValueError('请先保存并完全退出 Codex，再恢复数据库。')


def decoded(entry):
    if not isinstance(entry.get('exists'),bool):raise ValueError('备份元数据损坏。')
    if not entry['exists']:
        if entry.get('sha256') is not None or 'data' in entry:
            raise ValueError('备份存在标记与数据或校验不一致，已保留当前文件。')
        return None
    try:data=base64.b64decode(entry['data'],validate=True)
    except Exception as e:raise ValueError('备份数据损坏。') from e
    if digest(data)!=entry['sha256']:raise ValueError('备份校验失败，已保留当前文件。')
    return data


def put(path,entry):
    data=decoded(entry)
    if data is None:path.unlink(missing_ok=True)
    else:atomic_write(path,data,entry.get('mode',0o600))


def restore(home,ident):
    home=root_path(home);directory(home,True)
    lock=directory(home)/'restore.lock'
    if lock.is_symlink():raise ValueError('恢复锁不能为符号链接。')
    fd=os.open(lock,os.O_CREAT|os.O_RDWR,0o600)
    try:
        try:
            if os.name=='nt':
                import msvcrt
                if os.fstat(fd).st_size==0:os.write(fd,b'0')
                os.lseek(fd,0,0);msvcrt.locking(fd,msvcrt.LK_NBLCK,1)
            else:
                import fcntl
                fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
        except OSError as error:
            raise ValueError('已有恢复任务在进行，请等待结束。') from error
        # OS locks are released on process death, so an interrupted journal can be recovered.
        return _restore(home,ident)
    finally:os.close(fd)


def _restore(home,ident):
    meta=load(home,ident)
    source_status=meta['status']
    if meta['status'] not in ('ready','restoring'):raise ValueError('备份未完成或已恢复，不能自动恢复。')
    root=allowed_root(home,meta['root']);files=meta['files']
    if not files:raise ValueError('备份清单为空。')
    is_db=any('.sqlite' in name for name in files)
    if is_db:ensure_closed()
    current={}
    for name,entry in files.items():
        validate_name(name);decoded(entry['before'])
        now=capture(root/name);current[name]=now
        if 'after_go' in entry:
            actual=digest((b'\1' if now['exists'] else b'\0')+base64.b64decode(now.get('data','')))
            valid=actual==entry['after_go']
        else:
            current_state={'exists':now['exists'],'sha256':now['sha256']}
            valid=entry.get('after')==current_state
            if meta['status']=='restoring':
                valid=valid or current_state=={k:entry['before'][k] for k in ('exists','sha256')}
        if not valid:raise ValueError('文件后来又被修改或上次操作未完成，已保留现状。请核对差异。')
    # Durable journal + undo copy exists before the first target write.
    transaction=str(time.time_ns())
    journal={'version':2,'created':datetime.now(timezone.utc).isoformat(),'kind':'恢复前保护备份',
             'root':str(root),'status':'restoring','files':{n:{'before':v,'after':{k:files[n]['before'][k] for k in ('exists','sha256')}} for n,v in current.items()},'source':ident}
    save(home,transaction,journal)
    changed=[]
    try:
        for name,entry in files.items():
            if capture(root/name)!=current[name]:raise ValueError('恢复期间文件发生变化，已停止。')
            put(root/name,entry['before']);changed.append(name)
        finish(home,transaction)
        # Preserve the source and mark consumed; a separate undo snapshot remains available.
        if meta.get('legacy'):
            Path(meta['legacy']).rename(Path(meta['legacy']).with_suffix('.restored'))
        else:
            meta['status']='restored';save(home,ident,meta)
    except BaseException:
        errors=[]
        for name in reversed(changed):
            try:
                now=capture(root/name)
                expected=files[name]['before']
                if (now['exists'],now['sha256'])!=(expected['exists'],expected['sha256']):
                    raise ValueError('恢复期间出现其他程序的编辑，未覆盖该文件。')
                put(root/name,current[name])
            except Exception as error:errors.append(str(error))
        journal['status']='rollback-failed' if errors else 'rolled-back'
        save(home,transaction,journal)
        if errors:raise ValueError('恢复中断且回滚未完成；请保留备份和恢复日志，勿继续修复。')
        # If final metadata write failed, allow the intact source to be retried after rollback.
        if not meta.get('legacy'):
            meta['status']=source_status;save(home,ident,meta)
        raise
    return '已按所选版本恢复，恢复前状态也已保留为保护备份。'
