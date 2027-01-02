# DeClaude Science

面向科研工作者的科研工作台：以 Claude Science 0.1.76 为科研内核，实现免登录、自定义模型、中文支持、科研查看器、拓展其他能力等自建科研生态。

[中英文项目主页](https://zhuyantech.github.io/DeClaude-Science/) · **[下载 v0.1.6 DMG](https://github.com/ZhuYanTech/DeClaude-Science/releases/download/v0.1.6/DeClaude-Science-0.1.6-darwin-arm64.dmg)**　[Apple Silicon Mac](npm/package.json) · [macOS 13 及以上](scripts/Info.plist) · [ZIP 和 SHA-256](https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v0.1.6) · [本版说明 v0.1.6](docs/versions/v0.1.6.md)

本版仅提供 macOS 安装包。Windows 和 Linux 命令行版即将推出。

## 在会话里分析，在查看器里核对

新建项目后，从输入框的“＋ → 附加文件”导入数据。点击文件名，在会话旁打开原表，边看分析边查数据。下图用 **11 个模拟测光点** 演示了这一过程。左侧光变曲线的最低点对应右表 21:15 那一行，相对亮度为 0.967。

![会话中的光变曲线、生成的图表与摘要，右侧为原始观测表](docs/versions/v0.1.5/session-zh.png)

- **管理科研项目**　按项目整理会话、文件和成果。用 `@` 引用成果，用 `#` 引用会话，按 ⌘K 搜索。右上角可打开实时笔记本、导出会话或下载成果。[查看会话工具](docs/versions/v0.1.5/coachmark-zh.png)
- **查看科研文件**　可在工作区中打开表格、图片、PDF 和笔记本，也提供分子结构、基因组和多序列比对等[专用查看器](internal/shell/translate.go)。能否预览取决于格式、文件大小和内核支持。
- **切换中英文**　在 Settings → General → Language 选择跟随系统、简体中文或 English，保存工作后应用并重新加载。界面切换保留项目名称、原始数据和模型回答。[中英文实测](docs/versions/v0.1.5.md#验收证据)

## 选择模型

打开“设置 → 功能 → 模型”。可选用本机检测到的 Magpie、ChatGPT，或点“添加模型 → 自定义接口”，按服务商提供的协议、基础地址和模型 ID 配置。保存后设为首选，也能在会话输入框中切换。

![深色模式下的模型来源、自定义接口、默认模型和审阅设置](docs/versions/v0.1.5/models-zh.png)

进入本地工作区无需登录。调用模型仍需对应服务可用，可能需要账号或密钥。自定义密钥只保存在进程内存，退出后需重新输入。发送附件前请确认[哪些数据会提供给模型](SECURITY.md)。

## 扩展科研工作流

在“设置 → 功能 → 技能”管理常用技能。点“添加技能”，可通过会话描述需求、从头编写、上传技能包或从 GitHub 导入。还可以在“专家智能体”中为特定任务配置技能和连接器，在“计算”和“权限”中管理运行环境和授权。

![中文技能管理界面，展示通过会话创建、从头编写、上传和导入四个入口](docs/versions/v0.1.5/skills-zh.png)

## 安装和更新

1. **安装**　[核对下载文件](docs/install.md#安装前)后打开 DMG，把 DeClaude Science 拖入 Applications。应用使用本地签名，未经 Apple 公证。如 macOS 阻止打开，请先[核实来源和提示类型](docs/install.md#安装前)。
2. **启动**　无需预装 Claude Science 或 Node.js。[启动程序](internal/shell/source.go)先检查本机 Claude Science 0.1.76（806773b6）和专属缓存，缺少匹配内核时从 npm 下载约 198 MiB。[适配过程](internal/shell/runtime.go)保留官方应用原件。
3. **更新**　在“设置 → 通用 → 关于”选择“检查更新”，保存工作后点“更新并重启”。自动更新默认关闭。也可退出后用 DMG 替换原副本。[npm 安装、旧版升级与版本不同步](docs/install.md#更新与版本差异)。

[首次下载中断或模型不可用](docs/install.md#遇到问题) · [旧工作区定位、备份恢复与卸载](docs/install.md#定位与备份) · [实测系统与模型](docs/install.md#实测范围)

新项目默认保存在 `~/.declaude-science`。已有旧库时[沿用原目录](internal/workspace/workspace.go)。请在“设置 → 通用 → 许可用途”按实际情况选择。

## 许可与参与

自有代码和原创文档采用 [MIT](LICENSE)。官方运行组件、第三方依赖、图标与商标的条件见[许可范围和推广前待办](docs/licensing.md)及[第三方声明](THIRD_PARTY_NOTICES.txt)。项目独立维护，不代表 Anthropic。

[贡献指南](CONTRIBUTING.md) · [行为准则](CODE_OF_CONDUCT.md) · [路线图与三个入门任务](docs/roadmap.md) · [问题反馈](https://github.com/ZhuYanTech/DeClaude-Science/issues/new/choose) · [私密报告漏洞](https://github.com/ZhuYanTech/DeClaude-Science/security/advisories/new)

[开发、构建与发布](docs/development.md#构建与发布) · [版本记录](docs/versions.md) · [最新发布](https://github.com/ZhuYanTech/DeClaude-Science/releases/latest) · [npm 0.1.6](https://www.npmjs.com/package/@zhuyan-tech/declaude-science/v/0.1.6)
