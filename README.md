# DeClaude Science

DeClaude Science 是面向科研工作者的 macOS 工作台，可管理项目、查阅文件和接入自定义模型。基于 Claude Science 0.1.76（构建 806773b6），运行时在[专属工作区](internal/workspace/workspace.go)生成[适配副本](internal/shell/runtime.go)，保留官方应用原件。项目方向见[背景](docs/background.md)。

[本版说明 v0.1.3](docs/versions/v0.1.3.md) · [下载正式版](https://github.com/ZhuYanTech/DeClaude-Science/releases/latest) · [版本记录](docs/versions.md)

## 安装和更新

支持 [Apple Silicon Mac](npm/package.json)，需要 [macOS 13 或更高版本](scripts/Info.plist)。应用采用[本地签名](Makefile)，未做 Apple 公证。

**推荐使用 DMG。** 打开 [v0.1.3 构建 4 的 DMG](https://github.com/ZhuYanTech/DeClaude-Science/releases/download/v0.1.3/DeClaude-Science-0.1.3-build.4-darwin-arm64.dmg)，将 DeClaude Science 拖到 Applications，再从应用程序目录启动。也可将 [ZIP](https://github.com/ZhuYanTech/DeClaude-Science/releases/download/v0.1.3/DeClaude-Science-0.1.3-build.4-darwin-arm64.zip) 解压到可写的应用程序目录。参见[磁盘映像脚本](scripts/dmg.py)。

**已有 0.1.3 的用户**请先保存工作并退出，下载文件名含 `build.4` 的 DMG 或 ZIP，替换你平时打开的那份应用。通过 npm 安装的应用通常位于 `~/Applications`。修正版沿用 0.1.3，[应用内更新](internal/update/npm.go)不会提示同版本更新。可在中文会话选项中核对[两处“默认”](docs/versions/v0.1.3/session-zh.png)。

**首次启动。** 通过 DMG 或 ZIP 安装时，无需预装 Claude Science 或 Node.js。应用先检查本机官方内核，再检查已校验的专属缓存。两者都不可用时，[启动程序](internal/shell/source.go)会从 npm 下载约 198 MiB 的运行组件，在[启动卡片](internal/shell/startup.html)里显示进度。下载失败可恢复网络后重新打开应用。

**通过 npm 安装。** npm 上的 0.1.3 为初版。[npm 不允许重复发布同一版本](https://docs.npmjs.com/cli/v11/commands/npm-publish/#description)，构建 4 请用上方的 DMG 或 ZIP。npm 安装需要 Node.js 20 或更高版本。[启动器](npm/bin/declaude-science.cjs)将应用安装到 `~/Applications/DeClaude Science.app`。只安装时把第二行改成 `declaude-science --install`。

```sh
npm install -g @zhuyan-tech/declaude-science
declaude-science
```

**应用内更新。** 从 v0.1.1 起，在 Settings → General → About（设置 → 通用 → 关于）点击 **Check for updates（检查更新）**。如有新版，保存工作后点击 **Update and restart（更新并重启）**。开启 **Automatic updates（自动更新）** 会在启动时检查并安装新版，默认关闭。v0.1.0 用户需要先退出旧版并手动升级一次。参见[设置页](internal/shell/panel.js)和[更新服务](internal/update/service.go)。

应用内更新[只替换当前应用](internal/update/bundle.go)。应用版本以 About 为准，`declaude-science --version` 显示 npm 包内的版本。

## 界面语言

首次安装或从旧版升级后，默认按 macOS 首选语言顺序选择中文或英文。中文统一显示简体中文，没有匹配项时显示英文。打开 **Settings → General → Language**（设置 → 通用 → 语言），选择 **Follow system**（跟随系统）、**English** 或 **简体中文**。先保存工作，再点击 **Apply and reload**（应用并重新加载）。

[语言偏好](internal/shell/language.go)保存在 `~/Library/Application Support/DeClaude Science/workspace/home/declaude-language.json`，重开后保留。跟随系统时，更改 macOS 语言后请重开应用。切换界面语言不会翻译项目内容或模型回复。查看[中英文界面](docs/versions/v0.1.3.md#中英文界面)和[语言匹配规则](docs/versions/v0.1.3.md#已知限制)。

## 通过会话创建技能或专家智能体

在项目中打开“设置 → 功能”，进入“技能”或“专家智能体”。点击“添加技能”或“添加专家智能体”，选择 **通过会话创建**（Create in a session）。输入框会预填 `/Customize` 和创建请求。补充你希望完成的任务和要求，核对内容后再发送。参见[两个入口和草稿截图](docs/versions/v0.1.3.md#中英文界面)。

## 数据和模型

- **数据目录**　新工作区的项目、文件和历史记录默认保存在 `~/.declaude-science`。检测到旧版数据库时会继续使用 `~/Library/Application Support/DeClaude Science/workspace/home/.claude-science`。在 Settings → Storage（设置 → 存储）查看实际目录。模型配置、更新偏好和内核缓存仍在[工作区](internal/workspace/workspace.go)的 `home` 下。
- **模型**　在 Settings → Capabilities → Model（设置 → 功能 → 模型）添加自定义接口或选择模型。[Magpie 和 ChatGPT 检测](internal/models/discovery.go)在后台执行。两者均不可用时仍可打开项目并使用自定义模型。参见[启动入口](main.go)和[异常场景测试](internal/models/discovery_test.go)。
- **许可用途**　在 Settings → General → Licensing（设置 → 通用 → 许可用途，位于“关于”之后）按实际用途选择。未设置时默认选择 **Non-commercial use（非商业用途）**，已有选择优先。参见[默认值适配](internal/shell/runtime.go)。

## 构建与发布

在 Apple Silicon Mac 上安装 Go、Node.js、Python 3 和 Xcode。版本见 [go.mod](go.mod) 和 [GitHub Actions](.github/workflows/release.yml)。在项目根目录执行以下命令。

```sh
make check
```

[Makefile](Makefile) 的 `make check-docs` 可单独[核对版本、交付结果、仓库内链接与截图](scripts/check-docs.mjs)。`make check` 包含文档、格式、脚本语法、竞态测试、静态检查、构建、签名和安装包验收，输出到 `dist/`。首次打包会在 `.build/dmg-tools` 中安装[固定版本的工具](scripts/dmg-requirements.txt)。单独构建磁盘映像可用 `make dmg`。

没有本机官方应用时会跳过[真实内核资源测试](internal/shell/customize_test.go)。可用 `DCS_NPM_SMOKE=1 go test -count=1 -v -run TestNPMRuntime ./internal/shell` [实测公网下载和离线缓存](internal/shell/source_test.go)，或用 `make smoke` 打开[隔离的交互验收工作区](main_test.go)。

### 发布步骤

1. 同步 [应用版本常量](internal/shell/customize.go)、[npm 包版本](npm/package.json)和本页顶部的本版说明链接。更新安装和升级说明。
2. 按[工作约定](AGENTS.md#版本文档和发布)定稿。保留[版本目标](docs/versions.md)原文，沿用本版的「本版目标」「交付结果」三级标题。交付结果只写一条概要并链接本版详情。详情使用 `# vX.Y.Z · 标题`，包含「更新说明」「验收证据」「已知限制」三个二级标题。更新说明按顶层目标顺序从 1 开始编号，每项占一行。验收证据应链接到源码、测试或截图。
3. 用 `make check RELEASE_TAG=vX.Y.Z` 核对计划标签并完成检查。运行 `node scripts/check-docs.mjs --notes` 预览发布说明，人工核对目标、结论、截图和外部链接。将代码、测试、文档和证据一起提交到 main。
4. 确认该提交的 CI 通过，再对同一提交创建并推送 `vX.Y.Z` 附注标签。[工作流](.github/workflows/release.yml)从标签内的版本文档生成发布说明，上传安装包和校验值，向 npm 发布同一份 tgz，并验证公网版本和文件内容。正式附件以 GitHub Release 为准，验证结果见 Actions，检查结果写入 Actions 运行摘要，无需再提交发布状态。

v0.1.3 的文案修正版使用独立附注标签 `build-0.1.3-4`。按第 3 步指定 `RELEASE_TAG=v0.1.3`，在 main 通过检查后为同一提交打构建标签。[补发脚本](scripts/supplement-013.sh)只向原发布页追加构建 4 的 DMG、ZIP、说明和校验值，复核下载文件与原始 npm 包，不移动版本标签。

[npm 打包脚本](scripts/package.mjs)将 README 中的相对链接指向对应标签，方便从包页面查看同版资料。首次发布可用 GitHub Actions 仓库密钥 `NPM_TOKEN` 或为本仓库的 `release.yml` [配置 npm 可信发布](https://docs.npmjs.com/trusted-publishers/)。重试时复用已上传的同版安装包。
