# v0.3.0 diagnostics, re-check and unified restore implementation plan

Chinese version: [2026-12-10-reliability.zh-CN.md](2026-12-10-reliability.zh-CN.md)

The user asked for direct implementation based on the previous assessment. The existing Go + Python + AppKit/WinForms stack is kept; no new system is introduced.

## Constraints

- Do not modify the local Codex configuration, restart Codex, or perform real repairs or authenticated calls.
- All automated tests use temporary directories, simulated CLIs and an in-memory HTTP transport; native window and real network tests stay explicitly opt-in.
- No keys are sent by default; an anonymous HTTP response only proves the endpoint was reached, not that account, model or streaming requests succeed.
- Before restoring, verify the complete backup, the target path and the post-modification hash; database restores require Codex to be closed. Failures roll back and keep the backup.

## Implementation

1. [x] Add structured error classification (HTTP status plus `error.code`/`type`, request ID, `Retry-After`) and let users paste real error text; cover anonymous 401, authentication, quota, rate limiting, capacity, and HTML or non-service responses.
2. [x] Add unified re-check output: re-run the matching read-only checks after repair/restore; distinguish "configuration verified" from "actual usage not yet verified"; a failure or cancellation must never be reported as a successful restore.
3. [x] Unified Python backup manager: new backups plus compatible listing of legacy Go configuration/proxy/database backups; version-selected restore, verification, transaction log and rollback, database consistency and WAL/SHM protection.
4. [x] Wire error interpretation and unified backup selection into Mac/Windows; reports keep re-check conclusions.
5. [x] Isolated tests, static checks, cross-platform builds; update documentation and delivery packages without running the installed app.

## Acceptance focus

Do not guess at a ban when error evidence is insufficient; keep insufficient balance separate from rate limiting; restore the first file when the second file fails; refuse restore for corrupt backups, path traversal, later edits and incomplete backups; restore a file that originally did not exist; database restore refuses a running Codex; cancellation never reports success.

## Progress

Ruling: modify the single desktop source directory directly (not a Git checkout); do not create another source copy. Keep the existing version packages until the new package is verified.

Acceptance record: Go `go test -count=1 ./...`, `go vet ./...`; 28 Python backup/integration tests and 13 original CLI tests; JavaScript and new Python syntax checks all passed. Mac and Windows packages were built; final packaging verification is in the acceptance documents.

Ruling: do not run native window and real CLI tests; they are skipped by default to respect the user's constraints. The new error interpretation only analyses the supplied text and makes no real authenticated request.

Ruling: database read-only checks also run against a temporary copy, so SQLite cannot create or update WAL/SHM files in the original location or alter post-modification checksums.

Review: an independent read-only review found 4 issues marked Important; each was fixed with regression tests: interrupted-source state is preserved, concurrent edits are never overwritten by a rollback, an existence marker conflicting with data is refused, and oversized output stops the child process before waiting.

Final addition: verify the original file set and contents before and after copying a database, and verify the copy; if a running Codex changes the files, stop the check and ask the user to quit and retry, rather than treating results from an inconsistent copy as diagnostics. Matching regression tests were added.
