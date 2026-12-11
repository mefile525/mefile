# 开源来源与致谢

英文版：[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)

开源致谢

感谢以下作者和贡献者。第三方项目的适用范围和许可证随本软件提供。
集成层、原生界面、中文解释及项目副本工作流由 AI 自检项目实现。

OpenAI 与 codex-action 贡献者
https://github.com/openai/codex-action
固定版本 7c536bb5d85a1862fb9196883f1e73ac7f857114
许可证 Apache-2.0
CI 工作流生成，运行验证、调用 Codex 并再次验证；模板使用固定提交。

Shreekant Agrawal（OpenAI）与 Cookbook 贡献者
https://developers.openai.com/cookbook/examples/codex/build_iterative_repair_loops_with_codex
固定版本 b95ea38718e42c0ebe69c52811f0920a94f2913d
许可证 MIT
参考 review / repair / validate 循环，在项目副本中实施有限轮次修复。

xdifu 与 codex-repair 贡献者
https://github.com/xdifu/codex-repair
固定版本 53c91c5a48a1021f1077a982666bcc8989715548
许可证 Apache-2.0
分发原始修复引擎，通过窗口调用检查、预览、校验修复、回填及恢复命令。

baixinpan 与 codex-reconnecting-doctor 贡献者
https://github.com/baixinpan/codex-reconnecting-doctor
固定版本 b3c9c54c61621a4ba64c9b2f2aea34425532c50c
许可证 MIT
分发原始诊断脚本，复用代理发现、CONNECT 验证、代理继承与 HTTP 传输对照。

Python 运行环境
CPython 开发者、Astral 与 python-build-standalone 贡献者
https://github.com/astral-sh/python-build-standalone
随包提供 CPython 3.13.18，20261201 构建。对应许可文件保留在运行环境目录。

许可全文见 desktop/third_party/NOTICES.txt 及各来源的 LICENSE。

原始社区脚本按上述固定版本分发，未修改。软件通过单独的集成层调用它们。

SQLite 3.55.0
Authors: SQLite developers, including D. Richard Hipp and contributors.
Source: https://www.sqlite.org/download.html
Public-domain dedication: https://www.sqlite.org/copyright.html
Bundled official sqlite3 command-line executables for database recovery.

SHA3-256 of official download archives
osx-arm64 0317daee1cd64cae4f4e2dd7b973ee5a1a2cb1cbdd070bfc8e14b86be36a0510
osx-x64 33dcccff02e5f94fdc3e716e73e065a6fc8905c584c1f5ebc07382a8dce2dbb2
win-x64 44f171f4e6a60b71f07863c30047862cf0a0d0dc980e9db2c11bb14ed447d890
