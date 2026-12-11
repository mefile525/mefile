import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

CLI = Path(__file__).with_name("ai-doctor").resolve()


class DoctorTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.root = Path(work.name)
        self.env = {"PATH": str(self.root) + os.pathsep + os.environ["PATH"],
                    "HOME": work.name, "CODEX_HOME": work.name}
        self.fake("codex", 'case "$1" in --version) echo "codex-cli 1.2.3";; *) echo "Logged in using ChatGPT";; esac')
        self.fake("curl", """python3 - "$@" <<'MOCK'
import os,sys
from pathlib import Path
args=sys.argv
if os.environ.get('CURL_FAIL'):
    sys.exit(int(os.environ['CURL_FAIL']))
if os.environ.get('OPENAI_API_KEY') in args:
    sys.exit(99)
Path(args[args.index('--dump-header')+1]).write_text('HTTP/1.1 '+os.getenv('STATUS','401')+' Response\\r\\nx-request-id: req_123\\r\\n\\r\\n')
print(os.getenv('BODY','{}'))
MOCK""")
    def fake(self, name, script):
        path = self.root / name
        path.write_text("#!/bin/sh\n" + script)
        path.chmod(0o755)

    def diagnose(self, *args, **env):
        result = subprocess.run([CLI, *args, "--json"], env=self.env | env,
                                text=True, capture_output=True, check=False)
        self.assertNotIn("secret-token", result.stdout + result.stderr)
        self.assertNotIn("private-message", result.stdout + result.stderr)
        return result.returncode, json.loads(result.stdout)

    def test_key_missing_and_network_observed(self):
        code, report = self.diagnose("api")
        self.assertEqual(code, 1)
        self.assertIn("key_missing", str(report))
        self.assertIn("http_reached", str(report))

    def test_codex_login_independent_of_api_key(self):
        code, report = self.diagnose("codex", STATUS="405")
        self.assertEqual(code, 0)
        self.assertIn("chatgpt_login", str(report))

    def test_auth_errors(self):
        for status, error, finding in [
            ("429", "insufficient_quota", "quota"), ("429", "rate_limit_exceeded", "rate_limit"),
            ("403", "", "denied"), ("401", "invalid_api_key", "invalid_key"),
            ("404", "model_not_found", "model_access")]:
            with self.subTest(error=error):
                code, report = self.diagnose("api", "--auth", STATUS=status, OPENAI_API_KEY="secret-token",
                    BODY=json.dumps({"error":{"code":error,"message":"private-message"}}))
                self.assertEqual(code, 1)
                self.assertIn(finding, [x["id"] for x in report["checks"]])
                self.assertIn("req_123", str(report))

    def test_nonofficial_base(self):
        code, report = self.diagnose("api", "--auth", OPENAI_API_KEY="secret-token",
                                     OPENAI_BASE_URL="https://secret-token@example.com")
        self.assertEqual(code, 1)
        self.assertIn("unsupported_endpoint", str(report))
        self.assertNotIn("req_123", str(report))

    def test_network_errors(self):
        for errno, finding in [(5,"proxy_dns"),(6,"dns"),(7,"connect"),(60,"tls_certificate"),(28,"timeout")]:
            with self.subTest(errno=errno):
                _, report = self.diagnose("api", CURL_FAIL=str(errno))
                self.assertIn(finding, [x["id"] for x in report["checks"]])

    def test_model_metadata_success(self):
        code, report = self.diagnose("api", "--auth", "--model", "demo-model",
                                     OPENAI_API_KEY="secret-token", STATUS="200",
                                     BODY='{"object":"model","id":"demo-model"}')
        self.assertEqual(code, 0)
        self.assertIn("authenticated", str(report))

    def test_bad_config(self):
        (self.root / "config.toml").write_text("model = [")
        code, report = self.diagnose("codex")
        self.assertEqual(code, 1)
        self.assertIn("config_invalid", str(report))

    def test_nonofficial_profile(self):
        (self.root / "config.toml").write_text(
            'profile="dev"\n[profiles.dev]\nmodel_provider="custom"\n')
        code, report = self.diagnose("codex")
        self.assertEqual(code, 1)
        self.assertIn("unsupported_endpoint", str(report))

    def compare(self, left, right):
        files = [self.root / "terminal.json", self.root / "ide.json"]
        for path, data in zip(files, (left, right)):
            path.write_text(json.dumps(data))
        return subprocess.run([CLI, "compare", *files], capture_output=True, text=True)

    def test_compare_env_and_network(self):
        _, terminal = self.diagnose("api", OPENAI_API_KEY="secret-token")
        _, ide = self.diagnose("api", HTTPS_PROXY="http://localhost:8888", CURL_FAIL="5")
        result = self.compare(terminal, ide)
        self.assertEqual(result.returncode, 1)
        for word in ("OPENAI_API_KEY", "代理", "解析", "运行配置"):
            self.assertIn(word, result.stdout)
        self.assertNotIn("secret-token", result.stdout)

    def test_compare_ignores_noise_and_notes_common_errors(self):
        _, terminal = self.diagnose("api")
        ide = json.loads(json.dumps(terminal))
        ide["time_utc"] = "different"
        ide["checks"][-1]["request_id"] = "private-message"
        result = self.compare(terminal, ide)
        self.assertEqual(result.returncode, 0)
        self.assertIn("共同异常", result.stdout)
        self.assertNotIn("private-message", result.stdout)

    def test_compare_codex(self):
        _, terminal = self.diagnose("codex", "--offline")
        self.fake("codex", 'case "$1" in --version) echo "codex-cli 1.3.0";; *) echo "Logged in using API Key";; esac')
        _, ide = self.diagnose("codex", "--offline")
        result = self.compare(terminal, ide)
        self.assertEqual(result.returncode, 1)
        for word in ("1.2.3", "1.3.0", "ChatGPT 登录", "API Key 登录", "CODEX_HOME"):
            self.assertIn(word, result.stdout)

    def test_compare_scope_and_input(self):
        _, api = self.diagnose("api", "--offline")
        _, codex = self.diagnose("codex", "--offline")
        for other in (codex, {}, {"mode":"api","checks":[123]}):
            result = self.compare(api, other)
            self.assertEqual(result.returncode, 2)
            self.assertNotIn("Traceback", result.stderr)
        _, online = self.diagnose("api")
        result = self.compare(api, online)
        self.assertIn("探测方式", result.stdout)
        self.assertNotIn("网络故障", result.stdout)

    def test_offline(self):
        _, report = self.diagnose("codex", "--offline")
        self.assertNotIn("req_123", str(report))
        self.assertIn("offline", str(report))


if __name__ == "__main__":
    unittest.main()
