# AI Self-Check v0.3.0

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A desktop tool for users of Codex (connecting directly to OpenAI) and the OpenAI API who need to diagnose configuration and connectivity problems. Unzip the package and double-click "AI自检" (AI Self-Check); everything runs inside the window. If you sign in to Codex with a ChatGPT account, you do not need to enter an API key.

**Download:** [Mac / Windows builds](https://github.com/mefile525/mefile/releases/latest)　|　Chinese documentation: [README.zh-CN.md](README.zh-CN.md)

## Built-in diagnostic and repair tools

Click "诊断与修复工具…" (Diagnostic & Repair Tools…) in the main window and choose an operation.

| Capability | Integrated from | How it works |
| --- | --- | --- |
| In-depth reconnect check, proxy inheritance repair, HTTP transport comparison | baixinpan/codex-reconnecting-doctor | Inspects `.env`, the active provider, system proxy and candidate local ports, then verifies them over HTTP CONNECT and reports the result |
| Startup database check, repair preview, migration validation repair, history index backfill | xdifu/codex-repair | Defaults to check or preview. Quit Codex completely before any write; the tool creates a backup first |
| Corrupt database recovery, state database rebuild | xdifu/codex-repair | Ships the official SQLite recovery tool. If that binary is incompatible with older macOS versions, the engine falls back to the system SQLite. Rebuilds keep the old database as a backup and let Codex rebuild its indexes afterwards |
| Project check, automatic repair, re-validation | OpenAI Cookbook repair loop | Choose a Git project root and a validation command; the tool repairs in a copy for at most three rounds using the locally signed-in Codex CLI |
| Generate a CI auto-repair workflow | openai/codex-action | Saves the YAML; follow the instructions to add it to a target project, configure the GitHub Secret, then enable it |
| Open-source acknowledgements | Authors of the four projects and the runtime | Click "开源致谢" (Acknowledgements) to open a separate window with authors, pinned versions, sources and full license texts |

### Requirements for the project and CI features

Project repair requires Git and the Codex CLI. Select the actual Git root and provide a repeatable validation command, for example `python3 -m unittest` for Python, `go test ./...` for Go, or `npm ci && npm test` for Node. The copy contains Git-tracked files plus new files that are not ignored; dependency directories, symlinks, `.env`, `auth.json` and `.codex` are skipped. Review the copy scope first — dependencies must be prepared inside the copy. Python commands use the bundled interpreter by default; other language toolchains must already be available on the machine.

The tool hands the copy and the failure log to your signed-in Codex, which consumes your quota. After a repair, review the copy and merge it into the original project yourself. The tool never commits or publishes changes.

The CI generator produces an editable GitHub Actions workflow. By default it reacts to failures of a workflow named CI on the trusted `main` branch and also supports manual runs. Adjust the CI name, branch and validation command for your project, and configure an `OPENAI_API_KEY` secret in the repository. After a failed validation the workflow invokes a pinned version of codex-action, validates again and uploads the patch artifact for human review.

### Third-party repair and backups

Automatic backups from reconnect configuration and database repair are registered together in `.ai-doctor-backups-v2` under the selected Codex directory. "备份与恢复" (Backup & Restore) in the main window lists versions and shows the files, category and target directory involved. The system-proxy switch keeps the original `.ai-doctor-backups` format and is read through the same entry point; legacy proxy backups remain readable. Legacy database backups that lack a post-modification checksum are listed for manual review only and are never restored automatically.

Before restoring, the tool verifies the backup data hash, whether the original file still exists, and the post-modification hash. Restore is refused when the file has been modified since, the backup is incomplete, or the target or backup file is a symlink. A pre-restore protection backup and a persistent log are written first; if a multi-file restore fails, files already written are rolled back. If the process dies mid-restore, the next run offers to undo through the "pre-restore protection backup" record in `restoring` state; that undo only runs while files still match the known pre- and post-operation states. Records marked `rolled-back`, `rollback-failed` or corrupt cannot be restored automatically and should be kept for manual review.

Database writes and database backup restores require Codex to be closed first. Valid SQLite databases are backed up consistently, with WAL merged; corrupt databases keep their original database, WAL and SHM state. Backups may contain proxy credentials, configuration and private history — store them privately. They are never included in exported reports.

The reconnect script verifies the proxy tunnel; that alone cannot prove streaming requests or account access succeed. Database repair applies to problems whose logs point at database validation, backfill or corruption. The evidence for each verdict is shown in the results.

## How to use it

1. When Codex stops working, choose "Codex 命令行" (Codex CLI) and click "开始自检" (Start Self-Check). Results cover local sign-in status, the system proxy switch and network responses.
2. When your own API program errors out, choose "OpenAI API". Variables seen by a GUI process may differ from those in a terminal or IDE.
3. When problems are intermittent, click "检测梯子稳定性" (Check Proxy Stability). It samples 13 rounds over about three minutes and shows egress changes, timeouts and the HTTP status from the official API. You can stop sampling or quit at any time.
4. On Mac, click "导出报告" (Export Report) to save into `Downloads/AI自检报告`, then "显示报告" (Show Report) to open that folder. On Windows you can choose the location and text or JSON output. Reports contain the checks completed during the current run.
5. Click "解读报错" (Interpret Error) and paste an error message that contains no secrets; error codes, request IDs and causes are analysed locally. Click "备份与恢复" (Backup & Restore) to pick a version to restore.
6. On Mac, use the "退出" (Quit) button at the bottom right, the red close button, or Command-Q. On Windows, use Quit or close the window.

### Reading the results

- "通过" (Pass) means the check produced its expected result. A CLI that reports a signed-in state still needs a real request to confirm the session works.
- "信息" (Info) explains the runtime environment. If a GUI process has no API key, confirm how you normally sign in.
- "需处理" (Action needed) is followed by the setting to verify and how to re-test.
- The tool never sends keys. A 401 on an anonymous probe is the expected response. A 401 on your own credentialed request means checking the key, sign-in state and organization access.
- For 429, `error.code`/`type` is used first to distinguish exhausted balance, quota, spending cap and rate limiting. When there is no error body the report says explicitly that the cause cannot be distinguished; `at capacity`/`overloaded` indicates a service capacity problem. Anonymous checks cannot query account usage.
- Egress lookup uses ipify's IPv4 service. With domain-based routing or an app-level proxy, OpenAI may use a different egress. A changing egress address alone does not prove an unstable line.
- Data from a single machine usually cannot establish an account ban or platform-side IP risk control. The tool keeps that uncertainty and suggests trying another network or device for comparison.
- Reinstalling the OS appears only as a text hint, after the user confirms routine troubleshooting has failed.

## Configuration backup and restore

"Codex 系统代理…" (Codex System Proxy…) enables or disables `respect_system_proxy` after confirmation. The tool first checks whether the installed version supports it, backs up `config.toml` inside `CODEX_HOME` (or `~/.codex` when unset), modifies it through the CLI and reads it back for verification. On success it tries to restart recognised Codex desktop apps normally. Sessions in terminals and IDEs must be restarted manually.

Backups live in `.ai-doctor-backups` inside the configuration directory and contain the complete previous configuration — treat them as private files. Exported reports never include backups. "备份与恢复" (Backup & Restore) lets you pick a version and restores the previous content plus whether the original file existed. If another program changed the configuration after the tool did, restore stops and asks you to review, so later edits are never overwritten. Reopen Codex manually after restoring.

After every system-proxy, proxy-configuration and database repair, the tool re-runs the matching read-only check; after a configuration restore it checks TOML syntax and proxy state, and after a database restore it checks database integrity. Re-checks are kept in the exported report. Passing a configuration or handshake check still does not mean authentication, model generation or streaming actually work — those items are explicitly marked as not yet verified.

"恢复官方地址" (Restore Official Endpoint) for the API modifies user environment variables and offers an undo button for the current run. It is reported separately from the Codex configuration-file backups.

## Platforms and limitations

- Mac builds support Intel and Apple silicon, macOS 12+, and use the standard AppKit event loop.
- Windows x64 uses the built-in Windows PowerShell 5.1 and Windows Forms. It is cross-built and has not been verified on real Windows hardware; it ships as a test package.
- Mac builds are locally signed. There is no Windows publisher signature and no Apple notarization, so the first launch may trigger a system prompt.
- Checks target the environment that launches this tool. Project-level configuration, managed policy, in-app proxies and SDK certificate stores may differ.
- Tests use temporary configuration and temporary files and need no real API key.

## Building from the unified source

All desktop source lives in `desktop/`. Historical packages in older directories are kept for traceability; the current release is defined by `dist/0.3.0/`.

Building requires a Mac, Go 1.25+, Python 3.11+ and uv. Recipients of a finished build do not need these development tools.

~~~sh
python3 desktop/prepare_dependencies.py
python3 desktop/package.py
~~~

If `go` is not on `PATH`, point `GO_BINARY` at the Go executable. `AI_DOCTOR_RUNTIME_ROOT` and `AI_DOCTOR_SQLITE_ROOT` can point at prepared dependency directories. The scripts produce a Windows x64 ZIP and a universal Intel/Apple-silicon Mac ZIP.

~~~sh
cd desktop
go test ./...
# Real Mac window click and quit test
AI_DOCTOR_WINDOW_TEST=1 go test -count=1 -v ./...
# Explicitly enable the ~3-minute anonymous external network sampling test
AI_DOCTOR_LIVE_TEST=1 go test -count=1 -v ./...
~~~

Python integration tests run from the `desktop` directory with `python3 -B -m unittest -v test_backups test_integrations`. Normal tests never call a real Codex CLI; the real CLI toggle test in a temporary directory runs only when `AI_DOCTOR_REAL_CLI_TEST=1` is set explicitly. Project-repair tests use a stand-in CLI — real calls to external models and GitHub CI must be verified by the user later.

## Command-line tool

A command-line entry point built on Python 3.11+ and curl is kept for collecting and comparing environments in terminals, IDE run configurations or containers.

~~~sh
./ai-doctor codex
./ai-doctor api
./ai-doctor api --json > terminal.json
./ai-doctor compare terminal.json ide.json
python3 -m unittest -v
~~~

`compare` exits with 0 when no relevant difference is found, 1 when differences exist, and 2 for invalid input. Both sides may share the same fault, so always read the report. Real key authentication can be verified separately with `api --auth`.

## License and sources

Third-party code ships with its original licenses. The acknowledgements window and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) list authors and pinned commits. Third-party integrations use separate UI and call layers. The project itself is released under the MIT License; see [LICENSE](LICENSE).

## v0.3.0 verification boundaries

This release was validated with automated tests in temporary directories, simulated CLIs and simulated HTTP, plus cross-platform builds. No developer Codex configuration was modified, and no real repair, authentication request, restart or native window test was performed. Windows has not been tested on real hardware; the new Mac interactions in this version have not yet been accepted through native window clicks. The earlier v0.2.1 window acceptance record applies to the old version only.

Error-code classification follows the [OpenAI API error guide](https://developers.openai.com/api/docs/guides/error-codes). Local configuration and service responses are diagnostic evidence only; they cannot prove IP contamination or an account ban.
