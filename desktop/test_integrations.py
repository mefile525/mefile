import contextlib
import io
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import project_engine
import tool_backend
import backup_manager

class IntegratedTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)

    def project(self):
        p = self.root / "project"
        p.mkdir()
        subprocess.run(["git", "init", "-q", str(p)], check=True)
        (p / "value.txt").write_text("bad")
        (p / "check.py").write_text("from pathlib import Path\nassert Path('value.txt').read_text() == 'good'\n")
        (p / ".env").write_text("OPENAI_API_KEY=never-copy")
        return p

    def test_project_repair_and_original_untouched(self):
        project = self.project()
        cli = self.root / "codex"
        cli.write_text("#!/bin/sh\ncat >/dev/null\nprintf good > value.txt\n")
        cli.chmod(0o755)
        with contextlib.redirect_stdout(io.StringIO()):
            text = project_engine.repair_project(project, f'"{sys.executable}" check.py', str(cli))
        self.assertIn("验证通过", text)
        self.assertEqual((project / "value.txt").read_text(), "bad")
        dest = Path(text.split("位于 ", 1)[1].splitlines()[0])
        self.addCleanup(lambda: __import__("shutil").rmtree(dest))
        self.assertFalse((dest / ".env").exists())

    def test_repair_limit(self):
        project = self.project()
        cli = self.root / "codex"
        cli.write_text("#!/bin/sh\ncat >/dev/null\n")
        cli.chmod(0o755)
        with contextlib.redirect_stdout(io.StringIO()) as output:
            text = project_engine.repair_project(project, f'"{sys.executable}" check.py', str(cli), 1)
        self.assertIn("轮数上限", text)
        dest = Path(text.split("保留在 ", 1)[1].splitlines()[0])
        self.addCleanup(lambda: __import__("shutil").rmtree(dest))
        self.assertEqual(output.getvalue().count("第 1/1"), 1)

    def test_database_readonly(self):
        home = self.root
        with contextlib.closing(sqlite3.connect(home / "logs_2.sqlite")) as c:
            c.execute("create table sample(value text)")
        with contextlib.closing(sqlite3.connect(home / "state_5.sqlite")) as c:
            c.execute("create table sample(value text)")
        event = {"Cmd": "db-health"}
        before = (home / "state_5.sqlite").read_bytes()
        result = tool_backend.database(event, home)
        self.assertIn("执行完成", result)
        self.assertEqual(before, (home / "state_5.sqlite").read_bytes())

    def test_database_consistent_backup(self):
        home = self.root
        path = home / "state_5.sqlite"
        c = sqlite3.connect(path)
        c.execute("pragma journal_mode=wal")
        c.execute("create table sample(value text)")
        c.execute("insert into sample values ('preserve')")
        c.commit()
        class Paths:
            sqlite_home = home
            def existing_db_paths(self): return [path]
        backup = tool_backend.database_backup(Paths())
        with contextlib.closing(sqlite3.connect(backup / path.name)) as saved:
            self.assertEqual(saved.execute("select value from sample").fetchone()[0], "preserve")
        c.close()

    def test_corrupt_database_backup_preserves_bytes(self):
        home = self.root
        path = home / "state_5.sqlite"
        original = b"not-a-sqlite-database"
        path.write_bytes(original)
        class Paths:
            sqlite_home = home
            def existing_db_paths(self): return [path]
        saved = tool_backend.database_backup(Paths())
        self.assertEqual((saved / path.name).read_bytes(), original)
        self.assertEqual(path.read_bytes(), original)

    def test_proxy_restore_checks_later_edits(self):
        home = self.root
        (home / "config.toml").write_text("old config")
        backup = tool_backend.snapshot_files(home, [".env", "config.toml"])
        (home / "config.toml").write_text("new config")
        (home / ".env").write_text("HTTP_PROXY=http://127.0.0.1:9999")
        manifest = json.loads((backup / "manifest.json").read_text())
        import hashlib
        for name, entry in manifest.items():
            entry["after"] = hashlib.sha256((home / name).read_bytes()).hexdigest()
        (backup / "manifest.json").write_text(json.dumps(manifest))
        (home / "config.toml").write_text("later edit")
        with self.assertRaises(ValueError):
            tool_backend.restore_tool_config(home)
        self.assertTrue((home / ".env").exists())
        (home / "config.toml").write_text("new config")
        tool_backend.restore_tool_config(home)
        self.assertFalse((home / ".env").exists())
        self.assertEqual((home / "config.toml").read_text(), "old config")

    def test_migration_checksum_repair_on_fixture(self):
        import hashlib
        module = tool_backend.load("fixture_database_repair", tool_backend.ROOT / "third_party/codex-repair/codex-repair.py")
        sql = b"CREATE TABLE sample (id TEXT PRIMARY KEY, value TEXT);"
        expected = hashlib.sha384(sql).digest()
        binary = self.root / "backend-fixture"
        binary.write_bytes(b"x" * 4096 + sql + expected + b"x" * 4096)
        db = self.root / "state_5.sqlite"
        with contextlib.closing(sqlite3.connect(db)) as c:
            c.execute("CREATE TABLE sample (id TEXT PRIMARY KEY, value TEXT)")
            c.execute("CREATE TABLE _sqlx_migrations(version INTEGER PRIMARY KEY, description TEXT, installed_on TEXT, success INTEGER, checksum BLOB, execution_time INTEGER)")
            c.execute("INSERT INTO _sqlx_migrations VALUES (1,'create sample','now',1,?,0)", (b"old-checksum",))
            c.commit()
        with contextlib.closing(sqlite3.connect(db)) as source:
            with contextlib.closing(sqlite3.connect(self.root / "logs_2.sqlite")) as target:
                source.backup(target)
        code, output = tool_backend.capture_main(module, ["fix-checksums", "--codex-home", str(self.root), "--binary", str(binary), "--apply"])
        self.assertEqual(code, 0, output)
        with contextlib.closing(sqlite3.connect(db)) as c:
            self.assertEqual(c.execute("SELECT checksum FROM _sqlx_migrations").fetchone()[0], expected)
        self.assertTrue(list(self.root.glob("state_5.sqlite.bak-*")))

    def test_reconnect_does_not_modify(self):
        home = self.root
        config = home / "config.toml"
        config.write_text('[features]\nrespect_system_proxy=true\n')
        module = tool_backend.load("fixture_reconnect", tool_backend.ROOT / "third_party/reconnecting-doctor/codex_reconnect_doctor.py")
        with patch.object(tool_backend, "load", return_value=module), patch.object(module, "env_candidates", return_value=[]), patch.object(module, "listener_candidates", return_value=[]), patch.object(module, "common_port_candidates", return_value=[]), patch.object(module, "macos_system_proxy_candidates", return_value=[]), patch.object(module, "windows_env_proxy_candidates", return_value=[]), patch.object(module, "test_direct_url", return_value="HTTP 401"):
            result = tool_backend.reconnect({"Cmd": "reconnect-check"}, home)
            failed_fix = tool_backend.reconnect({"Cmd": "reconnect-fix"}, home)
            self.assertIn("未更新", failed_fix)
            self.assertNotIn("Expecting value", failed_fix)
        self.assertIn("尚未找到", result)
        self.assertEqual(config.read_text(), '[features]\nrespect_system_proxy=true\n')

    def test_repair_retests_without_claiming_stream_success(self):
        module=type('Fixture',(),{})()
        data={'proxy_candidates':[{'connect_ok':True}],'provider':{},'actions':[{'changed':True,'note':'fixture'}]}
        with patch.object(tool_backend,'load',return_value=module), patch.object(tool_backend,'capture_main',return_value=(0,json.dumps(data))) as capture:
            result=tool_backend.reconnect({'Cmd':'reconnect-http'},self.root)
        self.assertEqual(capture.call_count,2)
        self.assertIn('自动复测',result)
        self.assertIn('未验证',result)
        self.assertTrue(backup_manager.list_backups(self.root))

    def test_database_apply_retests_even_when_repair_fails(self):
        from types import SimpleNamespace
        with contextlib.closing(sqlite3.connect(self.root/'state_5.sqlite')) as c, c:c.execute('create table sample(value)')
        class Paths:
            sqlite_home=self.root
            def existing_db_paths(me):return [me.sqlite_home/'state_5.sqlite']
        module=SimpleNamespace(build_parser=lambda:SimpleNamespace(parse_args=lambda a:object()),_merge_global_args=lambda *a:None,resolve_codex_paths=lambda a:Paths())
        with patch.object(tool_backend,'load',return_value=module),patch.object(backup_manager,'ensure_closed'),patch.object(tool_backend,'capture_main',side_effect=[(1,'repair failed'),(0,'health ok')]) as capture:
            result=tool_backend.database({'Cmd':'db-fix'},self.root)
        self.assertEqual(capture.call_count,2)
        self.assertIn('未完成',result)
        self.assertIn('自动复测',result)
        self.assertNotIn('故障已恢复',result)

    def test_unified_restore_dispatch_retests_selected_home(self):
        (self.root/'config.toml').write_text('model="fixture"\n')
        ident=backup_manager.begin(self.root,['config.toml'],'配置')
        (self.root/'config.toml').write_text('model="changed"\n');backup_manager.finish(self.root,ident)
        event={'Cmd':'backup-restore','Home':str(self.root),'BackupID':ident}
        with patch.object(sys,'stdin',io.StringIO(json.dumps(event))),contextlib.redirect_stdout(io.StringIO()) as out,patch.object(tool_backend,'reconnect',return_value='fixture readonly check') as check:
            tool_backend.main()
        result=json.loads(out.getvalue())['result']
        self.assertEqual(check.call_args.args[1],self.root.resolve())
        self.assertIn('自动复测',result)
        self.assertIn('未验证',result)
        self.assertEqual((self.root/'config.toml').read_text(),'model="fixture"\n')

    def test_unified_list_dispatch_is_readonly(self):
        ident=backup_manager.begin(self.root,['config.toml'],'配置');backup_manager.finish(self.root,ident)
        before={p.relative_to(self.root):p.read_bytes() for p in self.root.rglob('*') if p.is_file()}
        with patch.object(sys,'stdin',io.StringIO(json.dumps({'Cmd':'backup-list','Home':str(self.root)}))),contextlib.redirect_stdout(io.StringIO()) as out:
            tool_backend.main()
        self.assertEqual(json.loads(out.getvalue())['backups'][0]['ID'],ident)
        self.assertEqual(before,{p.relative_to(self.root):p.read_bytes() for p in self.root.rglob('*') if p.is_file()})

    def test_database_check_cannot_change_source_sidecars(self):
        from types import SimpleNamespace
        db=self.root/'state_5.sqlite';db.write_bytes(b'fixture original')
        class Paths:
            sqlite_home=self.root
            def existing_db_paths(me):return [db]
        module=SimpleNamespace(build_parser=lambda:SimpleNamespace(parse_args=lambda a:object()),_merge_global_args=lambda *a:None,resolve_codex_paths=lambda a:Paths())
        def check(module,args):
            target=Path(args[args.index('--sqlite-home')+1])
            (target/'state_5.sqlite').write_bytes(b'checkpoint by reader')
            (target/'state_5.sqlite-shm').write_bytes(b'reader sidecar')
            return 0,'ok'
        with patch.object(tool_backend,'capture_main',side_effect=check):
            tool_backend.capture_database_check(module,['db-health','--codex-home',str(self.root)])
        self.assertEqual(db.read_bytes(),b'fixture original')
        self.assertFalse((self.root/'state_5.sqlite-shm').exists())

    def test_database_copy_rejects_checkpoint_race(self):
        from types import SimpleNamespace
        db=self.root/'state_5.sqlite';db.write_bytes(b'before')
        class Paths:
            sqlite_home=self.root
            def existing_db_paths(me):return [db]
        module=SimpleNamespace(build_parser=lambda:SimpleNamespace(parse_args=lambda a:object()),_merge_global_args=lambda *a:None,resolve_codex_paths=lambda a:Paths())
        copy=tool_backend.shutil.copy2
        def checkpoint(source,target):
            result=copy(source,target);db.write_bytes(b'changed during copy');return result
        with patch.object(tool_backend.shutil,'copy2',side_effect=checkpoint),patch.object(tool_backend,'capture_main',return_value=(0,'ok')) as check:
            with self.assertRaisesRegex(ValueError,'变化'):
                tool_backend.capture_database_check(module,['db-health','--codex-home',str(self.root)])
        check.assert_not_called()

if __name__ == "__main__":
    unittest.main()
