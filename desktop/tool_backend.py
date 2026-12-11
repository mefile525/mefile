"""Desktop bridge for pinned third-party diagnostic tools. No network installation at runtime."""
from __future__ import annotations
import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import platform
import shutil
import hashlib
import sqlite3
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import backup_manager as backups

def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module

def capture_main(module, argv):
    output = io.StringIO()
    old = sys.argv
    try:
        sys.argv = [module.__file__, *argv]
        with contextlib.redirect_stdout(output), contextlib.redirect_stderr(output):
            code = module.main()
    finally:
        sys.argv = old
    return code, output.getvalue()

def snapshot_files(home, names):
    directory = home / ".ai-doctor-tool-backups" / str(time.time_ns())
    directory.mkdir(mode=0o700, parents=True, exist_ok=False)
    manifest = {}
    for name in names:
        src = home / name
        if src.is_symlink():
            raise ValueError("配置文件是符号链接，请先核对目标位置。")
        manifest[name] = {"existed": src.exists()}
        if src.is_file():
            fd = os.open(directory / name, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, "wb") as f:
                f.write(src.read_bytes())
    (directory / "manifest.json").write_text(json.dumps(manifest))
    return directory

def database_backup(paths):
    folder = paths.sqlite_home / (".ai-doctor-db-backup-" + str(time.time_ns()))
    folder.mkdir(mode=0o700)
    for path in paths.existing_db_paths():
        if path.is_symlink():
            raise ValueError("数据库是符号链接，请先核对路径。")
        dst = folder / path.name
        try:
            with contextlib.closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True, timeout=5)) as source:
                with contextlib.closing(sqlite3.connect(dst)) as target:
                    source.backup(target)
        except sqlite3.DatabaseError:
            # Corrupt databases need a byte-for-byte recovery copy while Codex is closed.
            dst.unlink(missing_ok=True)
            shutil.copy2(path, dst)
            for suffix in ("-wal", "-shm"):
                side = path.with_name(path.name + suffix)
                if side.exists():
                    shutil.copy2(side, dst.with_name(dst.name + suffix))
        dst.chmod(0o600)
    return folder

def reconnect(event, home):
    module = load("upstream_reconnect", ROOT / "third_party/reconnecting-doctor/codex_reconnect_doctor.py")
    args = ["--codex-home", str(home), "--json"]
    kind = event["Cmd"]
    backup = None
    if kind in ("reconnect-fix", "reconnect-http"):
        backup = backups.begin(home, [".env", "config.toml"], "代理配置")
        args.append("--fix-env" if kind == "reconnect-fix" else "--disable-websockets")
    try:
        code, output = capture_main(module, args)
    finally:
        if backup:
            backups.finish(home, backup)
    if not output.strip():
        _, output = capture_main(module, ["--codex-home", str(home), "--json"])
        data = json.loads(output)
        data["actions"] = [{"changed": False, "note": "未找到通过验证的代理，或目标配置缺失。请先处理检查结果。"}]
    else:
        data = json.loads(output)
    provider = data.get("provider", {})
    candidates = data.get("proxy_candidates", [])
    good = [c for c in candidates if c.get("connect_ok")]
    lines = ["重连诊断结果",
             f"发现 {len(candidates)} 个代理候选，其中 {len(good)} 个通过了 HTTP CONNECT 验证。",
             "已找到可连接的代理。请核对它是否与 Codex 使用的一致。" if good else
             "尚未找到通过验证的代理。先打开代理客户端，核对系统代理、HTTP/Mixed 端口和线路。",
             f"当前服务商 {provider.get('active_provider') or '默认'}",
             f"WebSocket 设置 {provider.get('supports_websockets', '未设置')}",
             "代理端口通过 CONNECT 只说明隧道握手成功，流式连接仍需要在 Codex 中复测。"]
    for item in data.get("actions", []):
        lines.append(("已更新" if item.get("changed") else "未更新") + "：" + item.get("note", ""))
    if backup:
        lines.append(f"修改前配置已备份，编号 {backup}。可在「备份与恢复」选择；请重新启动 Codex。")
        changed = any(item.get("changed") for item in data.get("actions", []))
        try:
            check_code, check_output = capture_main(module, ["--codex-home", str(home), "--json"])
            check = json.loads(check_output)
            count = sum(bool(c.get("connect_ok")) for c in check.get("proxy_candidates", []))
            lines.append("自动复测：" + (f"发现 {count} 个可握手代理。" if check_code == 0 and count else "仍未确认可用代理，请处理线路或配置。"))
            if kind == "reconnect-http":
                actual = check.get("provider", {}).get("supports_websockets")
                lines.append("HTTP 对照设置回读：" + ("WebSocket 已关闭。" if actual is False else "未确认 WebSocket 已关闭，不能视为设置修复通过。"))
        except Exception:
            lines.append("自动复测未完成，不能确认恢复。")
        if not changed or code:
            lines.append("本次修复未完成或没有实际修改，不能确认故障恢复。")
        lines.append("实际 Codex 鉴权、模型生成和流式连接未验证；代理握手成功不能证明 Codex 可用。")
    if code:
        lines.append(f"工具退出码 {code}，请检查以上未完成的项目。")
    return "\n".join(lines)

def restore_tool_config(home):
    items = [item for item in backups.list_backups(home) if item['ID'].startswith('proxy:') and item['Restorable']]
    if not items:
        raise ValueError("没有可恢复的旧代理修复备份，请使用「备份与恢复」选择版本。")
    return backups.restore(home, items[0]['ID'])

DB_COMMANDS = {
    "db-check": ("doctor", False),
    "db-health": ("db-health", False),
    "db-preview": ("fix", False),
    "db-fix": ("fix", True),
    "db-backfill": ("manual-backfill", True),
    "db-recover": ("recover-state-db", True),
    "db-reset": ("reset-state-db", True),
}
def capture_database_check(module, args):
    """SQLite readers may create WAL/SHM; keep even those writes inside a private copy."""
    parser = module.build_parser()
    parsed = parser.parse_args(args)
    module._merge_global_args(parsed, parser)
    paths = module.resolve_codex_paths(parsed)
    moving = "数据库正在变化，本次检查未完成。请保存并退出 Codex 后重试。"
    def file_hash(path):
        state = path.stat()
        value = hashlib.sha256()
        with path.open('rb') as source:
            for block in iter(lambda: source.read(1024*1024), b''):
                value.update(block)
        end = path.stat()
        if (state.st_ino,state.st_size,state.st_mtime_ns)!=(end.st_ino,end.st_size,end.st_mtime_ns):
            raise ValueError(moving)
        return value.hexdigest()
    def fingerprints():
        result = {}
        for path in paths.existing_db_paths():
            for suffix in ("", "-wal", "-shm"):
                source = path.with_name(path.name + suffix)
                backups.validate_name(source.name)
                if source.is_symlink():
                    raise ValueError("数据库或附属文件是符号链接，请核对实际目录。")
                result[source.name] = file_hash(source) if source.exists() else None
        return result
    try:
        before = fingerprints()
    except FileNotFoundError as error:
        raise ValueError(moving) from error
    with tempfile.TemporaryDirectory(prefix="ai-doctor-db-check-") as temporary:
        dest = Path(temporary)
        for path in paths.existing_db_paths():
            for suffix in ("", "-wal", "-shm"):
                source = path.with_name(path.name + suffix)
                backups.validate_name(source.name)
                if source.is_symlink():
                    raise ValueError("数据库或附属文件是符号链接，请核对实际目录。")
                if source.exists():
                    if not source.is_file():
                        raise ValueError("数据库目标不是普通文件。")
                    shutil.copy2(source, dest / source.name)
                    (dest / source.name).chmod(0o600)
        try:
            if fingerprints() != before:
                raise ValueError(moving)
            for name, checksum in before.items():
                copied = dest / name
                if (file_hash(copied) if copied.exists() else None) != checksum:
                    raise ValueError(moving)
        except FileNotFoundError as error:
            raise ValueError(moving) from error
        check_args = list(args)
        while "--sqlite-home" in check_args:
            index = check_args.index("--sqlite-home")
            del check_args[index:index+2]
        check_args.extend(["--sqlite-home", str(dest)])
        code, output = capture_main(module, check_args)
        return code, output.replace(str(dest), str(paths.sqlite_home))

def database(event, home):
    module = load("upstream_database", ROOT / "third_party/codex-repair/codex-repair.py")
    command, apply = DB_COMMANDS[event["Cmd"]]
    args = [command, "--codex-home", str(home)]
    arch="arm64" if platform.machine().lower() in ("arm64","aarch64") else "amd64"
    shell=ROOT / "sqlite" / arch / ("sqlite3.exe" if os.name=="nt" else "sqlite3")
    if shell.exists():
        try:
            usable = subprocess.run([str(shell), "--version"], capture_output=True, timeout=5).returncode == 0
        except (OSError, subprocess.TimeoutExpired):
            usable = False
        if usable:
            args.extend(["--sqlite3",str(shell)])

    if event.get("Binary"):
        args.extend(["--binary", event["Binary"]])
    if event.get("SqliteHome"):
        args.extend(["--sqlite-home", event["SqliteHome"]])
    backup = None
    if apply:
        backups.ensure_closed()
        parsed = module.build_parser().parse_args(args)
        module._merge_global_args(parsed, module.build_parser())
        paths = module.resolve_codex_paths(parsed)
        backup = backups.begin_database(home, paths.sqlite_home, paths.existing_db_paths())
        args.append("--apply")
    try:
        code, output = capture_main(module, args) if apply else capture_database_check(module, args)
    finally:
        if backup:
            backups.finish(home, backup)
    heads = {0: "本次命令执行完成。", 10: "发现数据库迁移校验差异。", 11: "发现历史记录索引尚未完成。",
             12: "发现校验差异和索引未完成。", 20: "未找到可用的后端迁移信息，检查项目已跳过。",
             21: "指定目录下没有适用的数据库。", 1: "部分检查未完成，请查看详细结果。"}
    text = heads.get(code, f"工具返回退出码 {code}。")
    if not apply:
        text += "\n检查基于采集时的数据库副本；运行中的 Codex 可能随后更改数据。"
    if backup:
        text += f"\n执行前数据库已备份，编号 {backup}；可在「备份与恢复」选择。"
        if code:
            text += "\n本次修复未完成，不能确认恢复。"
        check_command = "doctor" if command in ("fix", "manual-backfill") else "db-health"
        check_args = [check_command, *[v for v in args[1:] if v != "--apply"]]
        try:
            check_code, check_output = capture_database_check(module, check_args)
            text += "\n自动复测：" + ("对应数据库只读检查通过。" if check_code == 0 else f"仍有异常或未完成项目（退出码 {check_code}）。")
            text += "\n实际 Codex 启动、鉴权和模型生成未验证。\n复测详情：\n" + check_output[-16000:]
        except Exception:
            text += "\n自动复测未完成，不能确认恢复。"
    text += "\n修复仅适用于日志指向的数据库或启动故障。\n\n详细结果（原工具输出）\n" + output[-48000:]
    return text

def main():
    event = json.load(sys.stdin)
    home = Path(event.get("Home") or os.environ.get("CODEX_HOME") or Path.home() / ".codex").expanduser().resolve()
    kind = event["Cmd"]
    if kind == "backup-list" or kind == "reconnect-restore":
        items = backups.list_backups(home)
        print(json.dumps({"result": f"找到 {len(items)} 份备份。选择版本后会先核对文件是否被其他程序修改。旧数据库备份没有修改后校验，不能自动恢复。", "backups": items}, ensure_ascii=False), flush=True)
        return
    elif kind == "backup-restore":
        ident = event.get("BackupID", "")
        meta = backups.load(home, ident)
        result = backups.restore(home, ident)
        try:
            if any(".sqlite" in name for name in meta["files"]):
                result += "\n" + database({"Cmd":"db-health", "SqliteHome":meta["root"]}, home)
            else:
                config = home / "config.toml"
                if config.exists():
                    import tomllib
                    tomllib.loads(config.read_text())
                result += "\n自动复测：配置格式可读取。\n" + reconnect({"Cmd":"reconnect-check"}, home)
            result += "\n实际 Codex 使用未验证。请重新打开故障程序试用。"
        except Exception as error:
            result += "\n恢复后的自动复测未完成：" + str(error)
    elif kind.startswith("reconnect-"):
        result = reconnect(event, home)
    elif kind in DB_COMMANDS:
        result = database(event, home)
    elif kind == "project-repair":
        from project_engine import repair_project
        result = repair_project(event["Path"], event["Validation"], event["Codex"], int(event.get("Rounds", 3)))
    else:
        raise ValueError("未知工具操作")
    print(json.dumps({"result": result}, ensure_ascii=False), flush=True)

if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        print(json.dumps({"result": "操作未完成：" + str(error)}, ensure_ascii=False), flush=True)
        sys.exit(1)
