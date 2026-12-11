# AI 自检 v0.3.0

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

供直连 OpenAI 的 Codex 与 API 用户排查配置和连接故障。解压桌面包后双击「AI自检」，窗口内即可操作。使用 ChatGPT 账号登录 Codex 时不需要填写 API 密钥。

**下载成品：** [Mac / Windows 安装包](https://github.com/mefile525/mefile/releases/latest)　|　English documentation: [README.md](README.md)

## 新增的诊断与修复工具

主窗口点击「诊断与修复工具…」，选择对应操作。

| 功能 | 集成来源 | 使用方式 |
| --- | --- | --- |
| 重连深入检查、代理继承修复、HTTP 传输对照 | baixinpan/codex-reconnecting-doctor | 检查 .env、当前服务商、系统代理及本机候选端口，通过 HTTP CONNECT 验证后给出结果 |
| 启动数据库检查、修复预览、迁移校验修复和历史索引回填 | xdifu/codex-repair | 默认选择检查或预览。执行写入前完全退出 Codex，工具会创建备份 |
| 损坏数据库恢复、状态数据库重建 | xdifu/codex-repair | 随包提供官方 SQLite 恢复工具。若该二进制与较旧 macOS 不兼容，引擎会尝试系统提供的 SQLite。重建会保留旧数据库备份，后续由 Codex 重建索引 |
| 项目检查、自动修复、重新验证 | OpenAI Cookbook 的修复循环 | 选择 Git 项目根目录及验证命令，在副本中最多修复三轮，使用本机已登录的 Codex CLI |
| 生成 CI 自动修复工作流 | openai/codex-action | 保存 YAML，按说明放入目标项目，配置 GitHub Secret 后启用 |
| 开源致谢 | 四个项目与运行环境作者 | 点击「开源致谢」打开独立窗口，查看作者、固定版本、来源和许可全文 |

### 项目与 CI 的使用条件

项目修复需要 Git 和 Codex CLI。选择实际的 Git 根目录，填写可重复的验证命令，例如 Python 的 python3 -m unittest、Go 的 go test ./...、Node 的 npm ci && npm test。副本包含 Git 已跟踪文件及未忽略的新文件，跳过依赖目录、符号链接、.env、auth.json 和 .codex。先核对文件复制范围，依赖需要在副本中准备。Python 默认命令使用随包解释器，其余语言工具需在电脑上可用。

软件会把副本和失败日志交给已登录的 Codex，消耗相应额度。修复完成后请检查副本，再自行合入原项目。软件不会提交或发布修改。

CI 生成器产出可编辑的 GitHub Actions 工作流。默认监听名为 CI 的工作流在可信 main 分支上的失败，也支持手动运行。需要根据自己的项目调整 CI 名称、分支与验证命令，并在仓库配置 OPENAI_API_KEY Secret。工作流验证失败后调用固定版本的 codex-action，再次验证并上传补丁产物，供人工检查。

### 第三方修复与备份

重连配置和数据库修复的自动备份统一登记在选定 Codex 目录的 `.ai-doctor-backups-v2` 中；主窗口「备份与恢复」可选择版本，显示涉及的文件、类别和目标目录。系统代理开关沿用原有 `.ai-doctor-backups` 格式，由同一个入口读取；旧代理备份也兼容读取。旧数据库备份若缺少修改后校验，仅列出供人工核对，不自动覆盖。

恢复前检查备份数据哈希、原文件是否存在及修改后哈希。文件后来改过、备份未完成、目标或备份文件是符号链接时会拒绝恢复。恢复前另存保护备份和持久日志；多文件恢复失败会回滚已写入的文件。若进程中途退出，下次可以选择状态为 restoring 的「恢复前保护备份」撤销；只有文件仍匹配操作前后已知状态才会执行。rolled-back、rollback-failed 或损坏的记录不能自动恢复，应保留目录供人工核对。

数据库写入和数据库备份恢复要求先退出 Codex。有效 SQLite 数据库通过一致性备份合并 WAL；损坏库保留原始数据库与 WAL/SHM 状态。备份可能包含代理凭据、配置和私密历史记录，应私下保管，不会加入导出报告。
重连脚本验证代理隧道，无法仅凭此判断流式请求或账号访问是否成功。数据库修复适用于日志指向数据库校验、回填或损坏的问题。具体依据会显示在结果中。

## 怎么使用

1. Codex 无法使用时，选择「Codex 命令行」，点击「开始自检」。结果包含本机登录状态、系统代理开关和网络响应。
2. 自己的 API 程序报错时，选择「OpenAI API」。图形进程读到的变量可能与终端或 IDE 中的变量不同。
3. 时好时坏时，点击「检测梯子稳定性」。约 3 分钟内采样 13 轮，显示出口变化、超时和官方 API 的 HTTP 状态。可以停止采样或直接退出。
4. Mac 点击「导出报告」即可保存到「下载/AI自检报告」，再点「显示报告」打开所在文件夹。Windows 可选择保存位置及文字或 JSON 格式。报告包含本次运行中已完成的检测结果。
5. 点击「解读报错」，粘贴不含密钥的错误信息；在本机分析错误码、请求 ID 和原因。点击「备份与恢复」选择要恢复的版本。
6. Mac 可点右下角「退出」、红色关闭按钮，或按 Command-Q；Windows 可点退出或关闭窗口。

### 理解结果

- 「通过」表示该项检查有预期结果。CLI 报告已登录，仍需由实际请求确认会话有效。
- 「信息」解释运行环境。图形进程没有 API 密钥时，请先确认自己的登录方式。
- 「需处理」后面会给出要核对的设置和复测办法。
- 本工具不发送密钥。匿名探测收到 401 属于预期响应。自己的带凭据请求收到 401 时，应检查密钥、登录状态和组织访问权限。
- 429 优先根据 error.code/type 区分余额耗尽、额度、支出上限及限流。没有错误正文时会明确说明不能区分；at capacity/overloaded 提示服务容量问题。匿名检测无法查询账号用量。
- 出口查询使用 ipify 的 IPv4 服务。按域名分流或应用自行设置代理时，OpenAI 可能使用另一出口。出口地址变化不能单独证明线路不稳。
- 单台电脑的数据通常无法确定账号封禁或平台内部 IP 风控。工具会保留不确定性并建议换网络或另一台设备对照。
- 重装系统仅在用户确认常规排查无效后的文字提示中出现。

## 配置备份和恢复

「Codex 系统代理…」允许确认后开启或关闭 respect_system_proxy。先检查版本是否支持，再在 CODEX_HOME（未设置时为用户目录下的 .codex）内备份 config.toml，通过 CLI 修改并回读验证。成功后尝试正常重启可识别的 Codex 桌面应用。终端与 IDE 中的会话需要手动重启。

备份位于配置目录下的 .ai-doctor-backups，包含完整旧配置，请作为私密文件保管。报告导出不包含备份。点击「备份与恢复」可选择版本，恢复修改前的内容及原文件是否存在的状态。若工具修改后配置又被其他程序改动，恢复会停止并提示核对，避免覆盖后续编辑。恢复后需手动重新打开 Codex。

每次系统代理、代理配置和数据库修复后，软件会重新运行对应的只读检查；恢复配置后检查 TOML 格式和代理状态，恢复数据库后检查数据库完整性。复测会保留在导出报告里。配置或握手检查通过仍不等于实际鉴权、模型生成或流式连接可用；这些项目会明确标注尚未验证。

API 的「恢复官方地址」修改用户环境变量，提供本次运行中的撤销按钮。该操作与 Codex 配置文件备份各自显示在对应操作中。

## 平台及限制

- Mac 适用于 Intel / Apple 芯片，macOS 12+，使用系统 AppKit 标准事件循环。
- Windows x64 使用系统 Windows PowerShell 5.1 和 Windows Forms。已交叉构建，尚未在 Windows 真机验证，作为测试包提供。
- Mac 使用本地签名。尚无 Windows 发布者签名或 Apple 公证，首次打开可能遇到系统提示。
- 检测面向本工具的启动环境。项目级配置、托管策略、应用内代理和 SDK 证书库可能不同。
- 测试使用临时配置和临时文件，不需要真实 API 密钥。

## 从统一源码构建

桌面版全部源码在 desktop/。旧目录的历史包保留供追溯，当前发布以 dist/0.3.0/ 为准。

构建需要 Mac、Go 1.25+、Python 3.11+ 和 uv。收件人使用成品无需安装这些开发工具。

~~~sh
python3 desktop/prepare_dependencies.py
python3 desktop/package.py
~~~

若 go 不在 PATH，使用 GO_BINARY 指定 Go 可执行文件。AI_DOCTOR_RUNTIME_ROOT 和 AI_DOCTOR_SQLITE_ROOT 可指定已准备好的依赖目录。脚本生成 Windows x64 ZIP 和 Intel/Apple 芯片通用 Mac ZIP。

~~~sh
cd desktop
go test ./...
# Mac 真实窗口点击和退出测试
AI_DOCTOR_WINDOW_TEST=1 go test -count=1 -v ./...
# 显式启用约三分钟的外网匿名采样测试
AI_DOCTOR_LIVE_TEST=1 go test -count=1 -v ./...
~~~

Python 集成测试可在 desktop 目录运行 python3 -B -m unittest -v test_backups test_integrations。正常测试不调用真实 Codex CLI；只有显式设置 AI_DOCTOR_REAL_CLI_TEST=1 才运行临时目录中的真实 CLI 开关测试。项目修复测试使用替身 CLI，外部模型与 GitHub CI 的实际调用需要用户后续验证。

## 命令行工具

保留 Python 3.11+ 和 curl 实现的命令行入口，适合在终端、IDE 运行配置或容器内采集和比较环境。

~~~sh
./ai-doctor codex
./ai-doctor api
./ai-doctor api --json > terminal.json
./ai-doctor compare terminal.json ide.json
python3 -m unittest -v
~~~

compare 退出码 0 表示未发现相关差异，1 表示发现差异，2 表示输入无效。两边可能有共同异常，仍应阅读报告。实际密钥鉴权可在后续自行使用 api --auth 验证。

## 开源许可与来源

第三方代码随包保留原许可证，感谢页与 THIRD_PARTY_NOTICES.md 列出作者及固定提交。第三方集成采用独立界面和调用层。项目主体采用 MIT 许可证，详见 [LICENSE](LICENSE)。

## v0.3.0 验证边界

本次只做临时目录、模拟 CLI、模拟 HTTP 的自动化验证和跨平台编译，没有修改开发者本机 Codex 配置，没有执行真实修复、鉴权请求、重启或原生窗口测试。Windows 未进行真机测试；本版本 Mac 新交互也尚未进行原生窗口点击验收。此前 v0.2.1 的窗口验收记录仅代表旧版本。

错误码分类依据：[OpenAI API 错误说明](https://developers.openai.com/api/docs/guides/error-codes)。本机配置和服务响应只构成诊断证据，不能据此断定 IP 污染或账号封禁。
