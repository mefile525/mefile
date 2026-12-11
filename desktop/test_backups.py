import base64
import contextlib
import json
import os
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch
import backup_manager as bm

class BackupTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup)
        self.home=Path(self.temp.name)
        self.config=self.home/'config.toml';self.config.write_bytes(b'original')

    def changed(self):
        ident=bm.begin(self.home,['config.toml','.env'],'代理配置')
        self.config.write_bytes(b'changed');(self.home/'.env').write_bytes(b'new env')
        bm.finish(self.home,ident)
        return ident

    def test_versioned_restore_preserves_bytes_and_missing_file(self):
        ident=self.changed()
        self.assertIn(ident,[x['ID'] for x in bm.list_backups(self.home)])
        with patch.object(bm,'ensure_closed'):
            bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'original')
        self.assertFalse((self.home/'.env').exists())
        self.assertFalse(next(x for x in bm.list_backups(self.home) if x['ID']==ident)['Restorable'])

    def test_incomplete_and_external_edits_refused(self):
        ident=bm.begin(self.home,['config.toml'],'配置')
        with self.assertRaises(ValueError):bm.restore(self.home,ident)
        bm.finish(self.home,ident);self.config.write_bytes(b'later')
        with self.assertRaises(ValueError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'later')

    def test_second_file_failure_rolls_back_first(self):
        ident=self.changed();original=bm.atomic_write;calls=[]
        def fail(path,data,mode=0o600):
            if Path(path).name=='.env' and not calls:
                calls.append(1);raise OSError('simulated write failure')
            return original(path,data,mode)
        # Make original .env exist so restoring it uses atomic_write.
        meta=bm.load(self.home,ident);meta['files']['.env']['before']=bm.blob(b'old env',0o600)
        bm.save(self.home,ident,meta)
        with patch.object(bm,'atomic_write',side_effect=fail):
            with self.assertRaises(OSError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'changed')
        self.assertEqual((self.home/'.env').read_bytes(),b'new env')
        self.assertEqual(bm.load(self.home,ident)['status'],'ready')

    def test_damaged_backup_and_symlink_refused_before_any_write(self):
        ident=self.changed();meta=bm.load(self.home,ident)
        meta['files']['config.toml']['before']['data']=base64.b64encode(b'tampered').decode()
        bm.save(self.home,ident,meta)
        with self.assertRaises(ValueError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'changed')
        with self.assertRaises(ValueError):bm.begin(self.home,['../elsewhere'],'bad')
        outside=self.home/'outside';outside.write_bytes(b'no touch')
        self.config.unlink();self.config.symlink_to(outside)
        with self.assertRaises(ValueError):bm.restore(self.home,ident)
        self.assertEqual(outside.read_bytes(),b'no touch')

    def test_old_go_snapshot_visible_and_restorable(self):
        import hashlib
        folder=self.home/'.ai-doctor-backups';folder.mkdir()
        after=hashlib.sha256(b'\1'+b'original').hexdigest()
        (folder/'20260101.json').write_text(json.dumps({'Existed':True,'Data':base64.b64encode(b'old go').decode(),'Mode':384,'After':after,'Ready':True}))
        items=bm.list_backups(self.home);item=next(x for x in items if x['ID'].startswith('go:'))
        bm.restore(self.home,item['ID'])
        self.assertEqual(self.config.read_bytes(),b'old go')

    def test_database_restore_and_running_process_guard(self):
        db=self.home/'state_5.sqlite'
        with contextlib.closing(sqlite3.connect(db)) as c, c:c.execute('create table t(v)');c.execute("insert into t values ('old')")
        ident=bm.begin_database(self.home,self.home,[db])
        with contextlib.closing(sqlite3.connect(db)) as c, c:c.execute("update t set v='new'")
        bm.finish(self.home,ident)
        with patch.object(bm,'ensure_closed',side_effect=ValueError('Codex running')):
            with self.assertRaises(ValueError):bm.restore(self.home,ident)
        with patch.object(bm,'ensure_closed'):
            bm.restore(self.home,ident)
        with contextlib.closing(sqlite3.connect(db)) as c, c:self.assertEqual(c.execute('select v from t').fetchone()[0],'old')

    def test_database_new_wal_refused(self):
        db=self.home/'state_5.sqlite'
        with contextlib.closing(sqlite3.connect(db)) as c, c:c.execute('create table t(v)')
        ident=bm.begin_database(self.home,self.home,[db]);bm.finish(self.home,ident)
        (self.home/'state_5.sqlite-wal').write_bytes(b'external edit')
        with patch.object(bm,'ensure_closed'):
            with self.assertRaises(ValueError):bm.restore(self.home,ident)

    def test_backup_directory_symlink_refused(self):
        elsewhere=self.home/'elsewhere';elsewhere.mkdir()
        (self.home/bm.STORE).symlink_to(elsewhere,target_is_directory=True)
        with self.assertRaises(ValueError):self.changed()

    def test_restore_undo_snapshot_and_legacy_proxy(self):
        ident=self.changed();bm.restore(self.home,ident)
        undo=next(x for x in bm.list_backups(self.home) if x['Kind']=='恢复前保护备份' and x['Restorable'])
        bm.restore(self.home,undo['ID'])
        self.assertEqual(self.config.read_bytes(),b'changed')

    def test_manifest_failure_rolls_back_files(self):
        ident=self.changed();finish=bm.finish
        def fail(home,new_id):
            if new_id!=ident:raise OSError('simulate manifest write failure')
            return finish(home,new_id)
        with patch.object(bm,'finish',side_effect=fail):
            with self.assertRaises(OSError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'changed')
        self.assertEqual(bm.load(self.home,ident)['status'],'ready')

    def test_interrupted_restore_can_return_to_pre_restore_state(self):
        ident=self.changed();meta=bm.load(self.home,ident)
        journal='1799999999999999999'
        entries={}
        for name,item in meta['files'].items():
            current=bm.capture(self.home/name)
            target=item['before']
            entries[name]={'before':current,'after':{'exists':target['exists'],'sha256':target['sha256']}}
        bm.save(self.home,journal,dict(version=2,created='fixture',kind='恢复前保护备份',root=str(self.home),status='restoring',files=entries))
        self.config.write_bytes(b'original')  # Simulate death after the first file was restored.
        (self.home/bm.STORE/'restore.lock').write_text('99999999')
        self.assertTrue(next(x for x in bm.list_backups(self.home) if x['ID']==journal)['Restorable'])
        bm.restore(self.home,journal)
        self.assertEqual(self.config.read_bytes(),b'changed')
        self.assertEqual((self.home/'.env').read_bytes(),b'new env')

    def test_rollback_does_not_overwrite_concurrent_edit(self):
        ident=self.changed();meta=bm.load(self.home,ident)
        meta['files']['.env']['before']=bm.blob(b'old env');bm.save(self.home,ident,meta)
        original=bm.atomic_write
        def fail(path,data,mode=0o600):
            if Path(path).name=='.env':
                self.config.write_bytes(b'concurrent edit');raise OSError('fixture')
            return original(path,data,mode)
        with patch.object(bm,'atomic_write',side_effect=fail):
            with self.assertRaises(ValueError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'concurrent edit')

    def test_failed_interrupted_restore_remains_retryable(self):
        ident=self.changed();meta=bm.load(self.home,ident);journal='1799999999999999998'
        entries={}
        for name,item in meta['files'].items():
            current=bm.capture(self.home/name);target=item['before']
            entries[name]={'before':current,'after':{'exists':target['exists'],'sha256':target['sha256']}}
        bm.save(self.home,journal,dict(version=2,created='fixture',kind='恢复前保护备份',root=str(self.home),status='restoring',files=entries))
        self.config.write_bytes(b'original')
        original=bm.put
        def fail(path,entry):
            if Path(path).name=='.env':raise OSError('fixture')
            return original(path,entry)
        with patch.object(bm,'put',side_effect=fail):
            with self.assertRaises(OSError):bm.restore(self.home,journal)
        self.assertEqual(bm.load(self.home,journal)['status'],'restoring')
        bm.restore(self.home,journal)
        self.assertEqual(self.config.read_bytes(),b'changed')

    def test_corrupt_missing_flag_cannot_delete_existing_file(self):
        ident=self.changed();meta=bm.load(self.home,ident)
        meta['files']['config.toml']['before']['exists']=False
        bm.save(self.home,ident,meta)
        with self.assertRaises(ValueError):bm.restore(self.home,ident)
        self.assertEqual(self.config.read_bytes(),b'changed')

if __name__=='__main__':unittest.main()
