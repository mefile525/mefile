# Open-source sources and acknowledgements

Chinese version: [THIRD_PARTY_NOTICES.zh-CN.md](THIRD_PARTY_NOTICES.zh-CN.md)

Thanks to the following authors and contributors. The scope and licenses of the third-party projects ship with this software.

The integration layer, native UI, Chinese explanations and project-copy workflow are implemented by the AI 自检 (AI Self-Check) project.

## OpenAI and codex-action contributors
https://github.com/openai/codex-action
Pinned version 7c536bb5d85a1862fb9196883f1e73ac7f857114
License: Apache-2.0
Generates the CI workflow: run validation, invoke Codex, validate again. The template uses the pinned commit.

## Shreekant Agrawal (OpenAI) and Cookbook contributors
https://developers.openai.com/cookbook/examples/codex/build_iterative_repair_loops_with_codex
Pinned version b95ea38718e42c0ebe69c52811f0920a94f2913d
License: MIT
Reference for the review / repair / validate loop, applied to a bounded number of rounds inside a project copy.

## xdifu and codex-repair contributors
https://github.com/xdifu/codex-repair
Pinned version 53c91c5a48a1021f1077a982666bcc8989715548
License: Apache-2.0
Distributes the original repair engine; the window calls its check, preview, validated repair, backfill and restore commands.

## baixinpan and codex-reconnecting-doctor contributors
https://github.com/baixinpan/codex-reconnecting-doctor
Pinned version b3c9c54c61621a4ba64c9b2f2aea34425532c50c
License: MIT
Distributes the original diagnostic script; reuses proxy discovery, CONNECT validation, proxy inheritance and HTTP transport comparison.

## Python runtime
CPython developers, Astral and python-build-standalone contributors
https://github.com/astral-sh/python-build-standalone
Bundles CPython 3.13.18, 20261201 build. The corresponding license files are kept in the runtime directory.

Full license texts: `desktop/third_party/NOTICES.txt` and the `LICENSE` file of each upstream source.

The original community scripts are distributed at the pinned versions above without modification. The software calls them through a separate integration layer.

## SQLite 3.55.0
Authors: SQLite developers, including D. Richard Hipp and contributors.
Source: https://www.sqlite.org/download.html
Public-domain dedication: https://www.sqlite.org/copyright.html
Bundled official sqlite3 command-line executables for database recovery.

SHA3-256 of official download archives
osx-arm64 0317daee1cd64cae4f4e2dd7b973ee5a1a2cb1cbdd070bfc8e14b86be36a0510
osx-x64 33dcccff02e5f94fdc3e716e73e065a6fc8905c584c1f5ebc07382a8dce2dbb2
win-x64 44f171f4e6a60b71f07863c30047862cf0a0d0dc980e9db2c11bb14ed447d890
