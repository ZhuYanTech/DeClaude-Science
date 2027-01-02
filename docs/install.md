# 安装、升级和故障排查

[安装入口](../README.md#安装和更新) · [正式版和校验值](https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v0.1.6) · [隐私与安全](../SECURITY.md)

## 安装前

在“苹果菜单 → 关于本机”核对芯片和 macOS。当前包仅适用于 [Apple Silicon](../npm/package.json)，[系统下限为 macOS 13](../scripts/Info.plist)。[构建脚本](../Makefile)使用本地临时签名，没有 Apple 公证。请先核对来源和完整性。

1. 从上方正式版下载 DMG。在终端运行下列命令，逐字符比对发布说明中同名文件的 SHA-256。若不同，停止安装，确认文件名和下载来源，重新下载。相同只表示与发布页的文件一致。
2. 打开 DMG，拖至 Applications，推出映像，在“应用程序”打开 DeClaude Science。仅有 ZIP 时将解压出的应用放入可写的应用程序目录。不要直接在挂载的 DMG 里长期使用。
3. 若仅提示开发者无法验证或未公证，在确认可信后到“系统设置 → 隐私与安全性”选择“仍要打开”，再次确认。出现恶意软件、已损坏或组织策略阻止的提示时请停止，检查来源并联系管理员。不要全局关闭系统保护。参见 [Apple 指引](https://support.apple.com/zh-cn/102445)。
4. 首次启动会先检查本机固定内核，再查专属缓存。两者均不可用时从 npm 下载约 198 MiB。等启动卡片切到项目首页，再按[模型设置](../README.md#选择模型)配置模型。

```sh
shasum -a 256 "$HOME/Downloads/DeClaude-Science-0.1.6-darwin-arm64.dmg"
```

## 更新与版本差异

- **应用内**　从 v0.1.1 起，在“设置 → 通用 → 关于”检查更新。先保存工作、结束任务，再选择“更新并重启”。自动更新默认关闭，打开后会在启动时检查并尝试安装。参见[更新服务](../internal/update/service.go)。
- **手动**　v0.1.0、不能写入安装位置或无法访问 npm 时，先备份并完全退出。用本版 DMG 或 ZIP 替换自己平时启动的副本。从 0.1.5 或更早版本升级时，请确认打开的副本显示 0.1.6。重开后核对“关于”、项目和附件。
- **npm**　要求 Node.js 20 或更高。首次安装和升级均可用下面三行。`--install` 只安装到用户目录，直接运行 `declaude-science` 还会打开应用。见[启动器](../npm/bin/declaude-science.cjs)。

```sh
npm install -g @zhuyan-tech/declaude-science@0.1.6
declaude-science --version
declaude-science --install
```

**版本不同步时先查路径。** “关于”显示正在运行的版本，命令行显示 npm 所带版本。应用内更新[只替换当前应用](../internal/update/bundle.go)，不会改全局 npm 包。Finder 中用“前往文件夹”分别查看 `/Applications` 与 `~/Applications`。若有两个副本，退出后直接打开目标副本，再更新 Dock 快捷方式。命令行版本落后时单独升级 npm 包。只想用 DMG 时无需安装 Node.js。

## 遇到问题

| 现象 | 按顺序处理 |
| --- | --- |
| 首次下载中断或校验失败 | 检查网络能否访问 registry.npmjs.org 和磁盘空间，恢复后退出重开。[下载器](../internal/shell/source.go)只缓存通过校验的内核，未完成下载需重试。不要以其他版本替换固定文件。 |
| 模型目录为空、暂不可用或返回 400 | 在“设置 → 功能 → 模型”刷新对应来源。确认自定义服务支持所选协议、基础地址止于服务前缀、模型 ID 正确且额度可用。需要密钥时重新输入。能获取目录不保证能推理。先发一条不含附件的短消息。 |
| ChatGPT 或 Magpie 检测失败 | 确认本机 Codex 客户端或 Magpie 正常，明确提示未登录才检查登录状态。等待后刷新，也可改用自定义接口。[检测](../internal/models/discovery.go)独立运行，[状态判断](../internal/models/subscription.go)区分临时故障与账号问题。 |
| 提示工作区占用、不能安全退出或更新失败 | 保存任务，退出旧副本后重开。不要删除锁文件或运行中数据库。更新失败可用手动安装，见[替换逻辑](../internal/update/bundle.go)。 |
| 打开后找不到旧项目 | 检查 macOS 用户、是否打开了同名的另一应用，并按下一节检查旧库。不要把新建的空目录覆盖在旧库上。 |

## 定位与备份

在“设置 → 工作区 → 存储”核对实际位置。Finder 按 ⇧⌘G，依次粘贴路径。以下称第二个目录为配置目录。

- 新数据目录为 `~/.declaude-science`。
- 配置目录为 `~/Library/Application Support/DeClaude Science/workspace/home`，保存模型配置、语言、更新偏好及按需下载的缓存。
- 若配置目录下存在 `.claude-science/operon-cli.db`，[工作区](../internal/workspace/workspace.go)优先沿用这份旧库。此路径与用户主目录下的 `~/.claude-science` 不同。参见[新旧目录测试](../internal/workspace/workspace_test.go)。

**备份**　结束所有会话任务，按 ⌘Q 完全退出。复制整个配置目录和存在的新数据目录到受保护的备份位置，注明日期与应用版本。旧库包含在配置目录中。保留所有隐藏文件、数据库及可能存在的 encryption.key。另行备份项目引用的外部文件。备份完成前不要删除原件。

**恢复**　同样先退出，将当前位置的目录分别改名留作回退。把同一次备份的目录整体复制回原位置，避免合并两套数据库。目录须属于当前用户、仅本人可访问且不能是符号链接。打开后核对项目、历史、附件和模型配置，重新输入 API 密钥。若失败，退出后将恢复副本另存，再把原目录改回。[恢复测试](../main_test.go)只覆盖同机、同版本的新工作区。

**卸载**　先备份、退出，将使用的 DeClaude Science.app 移至废纸篓。通过 npm 安装的还需执行 `npm uninstall -g @zhuyan-tech/declaude-science`，并检查 `~/Applications` 中的副本。默认保留资料。如确认不再需要，把上述新数据目录和专属 `~/Library/Application Support/DeClaude Science` 移至废纸篓。不要动官方应用、Codex 配置或主目录的 `~/.claude-science`。卸载不会撤销服务商侧密钥。

## 实测范围

| 组合 | 本版证据与边界 |
| --- | --- |
| macOS 27.3.1（26C91）· Apple M5 Pro · arm64 · Claude Science 0.1.76（806773b6） | [0.1.6 验收](versions/v0.1.6.md#验收证据)覆盖主页与 macOS 打包。[0.1.5 验收](versions/v0.1.5.md#验收证据)覆盖真实内核和中英文切换。[0.1.4 验收](versions/v0.1.4.md#验收证据)另覆盖 npm 内核下载、离线缓存和同机恢复。 |
| 自定义 OpenAI Chat Completions → Magpie 0.1.8196 | [模型配置](versions/v0.1.5/models-zh.png)与[模拟测光分析](versions/v0.1.5/session-zh.png)。本机网关仍可转发到远程服务。 |
| 内置 Magpie 和 ChatGPT 来源 | 本机读取了两个目录。0.1.5 测光会话使用自定义接口。其他协议以[测试服务](../internal/models/service_test.go)覆盖为准。 |
| 其他芯片型号或 macOS 版本（含 13）、其他真实服务商、跨机器恢复 | 待验证。依次复测安装、新项目、同一示例与恢复，记录具体组合。Intel Mac、Windows、Linux 和任意其他内核不在当前安装包支持范围。 |
