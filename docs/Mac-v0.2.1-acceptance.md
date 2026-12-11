# Mac v0.2.1 acceptance record

Chinese version: [Mac-v0.2.1-acceptance.zh-CN.md](Mac-v0.2.1-acceptance.zh-CN.md)

This round of testing ran on the developer's Mac. Configuration, databases and repair projects used temporary directories. Native UI regression tests were driven through AppKit events, including real confirmation dialogs and configuration input fields.

## Paths that passed

- Window launch, API self-check, result update.
- Opening and cancelling the system proxy settings window.
- Selecting a diagnostic tool, entering a temporary configuration directory, confirming an HTTP transport repair.
- Repairing a temporary `config.toml`, then restoring it through the UI. The restored file is byte-identical to the original.
- One-click report export. The report contained the earlier self-check, repair and restore records; file contents were verified.
- Clicking "显示报告" (Show Report) opened the report folder through the system.
- Opening and closing the acknowledgements window.
- Quit button, Command-Q, red close button.
- Quitting while a line-stability check was running.
- Terminating child processes after cancelling an integration tool.
- Repairing a validation mismatch in a temporary database; the post-repair checksum matched expectations and a backup was kept.
- Configuration restore detecting a later edit, keeping the current content and prompting for review.

## Changes in this round

Mac report export now writes directly into the user's `Downloads/AI自检报告` directory, with an added "显示报告" (Show Report) button. The previous save dialog kept waiting during automated tests, so the export flow now depends less on that window. Report paths carry timestamps, so multiple results can be kept.

A full native UI regression test, `desktop/mac_e2e_test.go`, was added. It covers input, confirmation, repair, restore, file generation and quit.

## Verification scope

The external window-control tool timed out twice. This round's full flow used the software's own native event tests; the external tool's failure was not counted as a test pass.

Automatic restart of a Codex instance in active use is covered by a stand-in test. Real account authentication, online model repair of real projects and live GitHub Actions execution must be verified separately in an environment with the corresponding sign-in and authorization.

The three-minute anonymous line sampling completed 13 rounds: 13 valid egress results, 0 egress changes, 0 OpenAI connection failures, 0 egress lookup failures, 0 timeouts.

The final Mac package was unzipped and its signature, embedded UI and consistency with the tested source were verified; a temporary database check ran successfully using the bundled Python. Checksums of the source package and the installer were verified.

Go native regression tests, 8 Python integration tests and the 13 existing command-line tests passed.
