# 参与 DeClaude Science

先挑一个[首次贡献任务](docs/roadmap.md#适合第一次贡献的三个任务)，或在[问题区](https://github.com/ZhuYanTech/DeClaude-Science/issues)说明使用场景、改动范围和可验证的结果。安全问题走[私密报告](SECURITY.md)，参与讨论请遵守[行为准则](CODE_OF_CONDUCT.md)。

## 从哪里读代码

| 入口 | 职责 |
| --- | --- |
| [main.go](main.go)、[workspace](internal/workspace/workspace.go) | 窗口、启动顺序、工作区目录和本地服务 |
| [shell](internal/shell/runtime.go)、[模型设置](internal/shell/panel.js)、[语言](internal/shell/language.go) | 为独立副本适配内核和前端、配置模型、选择词典 |
| [models](internal/models/service.go)、[privatefile](internal/privatefile/read.go) | 模型目录、会话路由、安全读取配置 |
| [update](internal/update/service.go)、[npm 启动器](npm/bin/declaude-science.cjs) | 检查更新、替换应用、安装到用户目录 |
| [Makefile](Makefile)、[打包](scripts/package.mjs)、[发布](.github/workflows/release.yml) | 构建、离线安装验收与发布 |

## 提交一个小改动

1. 从最新 main 新建分支。先确认问题可复现。界面改动记录所在页面、语言和触发步骤。不要更改官方应用，改动限定在本项目的独立副本和资源适配层。
2. 纯文档至少跑 `make check-docs`，手动查看页面、截图和外链。代码改动先跑相应包的 `go test -count=1`，再跑 `make test`。提交前在 Apple Silicon Mac 跑 `make check`。贴关键输出，说明未跑或跳过的部分。
3. 界面或内核适配改动另跑 TestPinnedAssets 和 `make smoke`，按[开发指南](docs/development.md)打开真实工作区。首次下载相关改动加跑 TestNPMRuntime。界面截图只用测试项目，检查中文和英文，隐去账号、路径和未发表材料。
4. 一个合并请求解决一个问题，按[模板](.github/pull_request_template.md)列出范围、验收、限制和许可来源。遵循[版本文档约定](AGENTS.md#版本文档和发布)，保留用户目标和历史版本，发布由维护者执行。

请只提交你有权按本项目 [MIT 许可](LICENSE)提供的自有代码和文字。外部材料请先说明来源与条件，详见[分发范围](docs/licensing.md)。不要提交官方程序、内核缓存、论文原件、真实工作区或密钥。
