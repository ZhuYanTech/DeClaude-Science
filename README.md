# DeClaude Science

DeClaude Science 是基于 Claude Science 的非官方科研工作台，让你在独立的中英文工作区里管理项目，用自选模型对读论文、核对原文。

**[下载 v0.1.4 DMG](https://github.com/ZhuYanTech/DeClaude-Science/releases/download/v0.1.4/DeClaude-Science-0.1.4-darwin-arm64.dmg)**　[Apple Silicon Mac](npm/package.json) · [macOS 13 及以上](scripts/Info.plist) · [ZIP 和 SHA-256](https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v0.1.4) · [本版说明 v0.1.4](docs/versions/v0.1.4.md)

![DeClaude Science 项目首页，左侧为论文对读项目，右侧为最近会话](docs/versions/v0.1.4/projects.png)

**[跟着两篇公开论文做一次对读](docs/example.md)**　从配置模型到上传 PDF，亲自核对 ResNet 与 DenseNet 的测试错误率，再回到原表判断两行数据能说明什么。

## 安装和更新

1. **安装**　[核对下载文件](docs/install.md#安装前)后打开 DMG，把 DeClaude Science 拖入 Applications。应用使用本地签名，未经 Apple 公证。如 macOS 阻止打开，请先[核实来源和提示类型](docs/install.md#安装前)。
2. **启动**　无需预装 Claude Science 或 Node.js。[启动程序](internal/shell/source.go)先检查本机 Claude Science 0.1.76（806773b6）和专属缓存，缺少匹配内核时从 npm 下载约 198 MiB。[适配过程](internal/shell/runtime.go)保留官方应用原件。
3. **更新**　在“设置 → 通用 → 关于”选择“检查更新”，保存工作后点“更新并重启”。自动更新默认关闭。也可退出后用 DMG 替换原副本。[npm 安装、旧版升级与版本不同步](docs/install.md#更新与版本差异)。

[首次下载中断或模型不可用](docs/install.md#遇到问题) · [旧工作区定位、备份恢复与卸载](docs/install.md#定位与备份) · [实测系统与模型](docs/install.md#实测范围)

## 开始使用

- **模型**　在“设置 → 功能 → 模型”添加[自定义接口](docs/example.md#2-连接模型)，或选择检测到的 Magpie、ChatGPT 来源。自定义密钥仅保存在进程内存，退出后需重填。
- **项目**　点“新建项目”，在会话里用“＋ → 附加文件”导入论文。模型和工具可能收到附件内容，发送前请看[隐私与安全](SECURITY.md)。新项目默认存放在 `~/.declaude-science`，[已有旧库](internal/workspace/workspace.go)沿用原目录。
- **语言与用途**　界面[默认跟随系统](internal/shell/language.go)。在 Settings → General → Language 选择简体中文或 English，保存后应用并重新加载。在“通用 → 许可用途”按实际情况选择。
- **技能与专家智能体**　在项目内打开“设置 → 功能”，进入相应页面，点添加后选“通过会话创建”，检查预填请求再发送。[查看操作示例](docs/versions/v0.1.3.md#中英文界面)。

## 许可与参与

自有代码和原创文档采用 [MIT](LICENSE)。官方运行组件、第三方依赖、图标与商标的条件见[许可范围和推广前待办](docs/licensing.md)及[第三方声明](THIRD_PARTY_NOTICES.txt)。项目独立维护，不代表 Anthropic。

[贡献指南](CONTRIBUTING.md) · [行为准则](CODE_OF_CONDUCT.md) · [路线图与三个入门任务](docs/roadmap.md) · [问题反馈](https://github.com/ZhuYanTech/DeClaude-Science/issues/new/choose) · [私密报告漏洞](https://github.com/ZhuYanTech/DeClaude-Science/security/advisories/new)

[开发、构建与发布](docs/development.md#构建与发布) · [版本记录](docs/versions.md) · [最新发布](https://github.com/ZhuYanTech/DeClaude-Science/releases/latest) · [npm 0.1.4](https://www.npmjs.com/package/@zhuyan-tech/declaude-science/v/0.1.4) · [分享预览图](docs/versions/v0.1.4/social.png)
