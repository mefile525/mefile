# Open-source capability integration plan

The goal is to keep the existing checks and configuration restore, and to bring the available capabilities of four upstream sources into the native desktop tool.

- Keep the pinned diagnostic and repair code, licenses and NOTICE files under `third_party`; the acknowledgements window shows authors, sources, pinned commits and usage.
- Ship a standalone Python runtime with the Mac and Windows packages. Source builds can point at a prepared runtime path.
- Add a tools window. The reconnect check shows diagnostics first and backs up before writing proxy configuration or disabling WebSocket; the database section offers check, repair preview, execute and backfill modes and requires Codex to be closed before writing.
- Project repair runs in a copy of the Git project the user selects: run the given validation command, call the signed-in Codex CLI to repair, validate again, for at most three rounds. The original project and an inspectable copy are both preserved.
- The CI generator produces a workflow from codex-action, limited to a trusted branch and a failing test step, and asks for confirmation before saving the file. Secrets are configured through GitHub Secrets.
- Local verification uses temporary projects, databases and configuration only. It covers fault classification, read/write boundaries, repair loops, cancellation, workflow content, the native window and the package manifest.
