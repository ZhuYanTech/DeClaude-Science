# DeClaude Science

面向科研工作者的科研工作台：以 Claude Science 0.1.76 为科研内核，实现免登录、自定义模型、中文支持、科研查看器、拓展其他能力等自建科研生态。

## 目标

- 做成一个独立应用，并通过npm发布更新版，实现版本升级
- DeClaude，把和Claude相关模块去掉或替换，比如登录、模型、升级和连接器等
- 不断优化原Claude Science的使用体验
- 为中国科研工作者提供一个Claude Science的Alternative

## 安装和更新

当前支持 Apple Silicon Mac，需 macOS 13 或更高版本。打开工作台前，请先将 Claude Science 0.1.76（构建 806773b6）安装在 `/Applications/Claude Science.app`。安装包只含 DeClaude Science，不包含官方内核。应用使用本地签名，未做 Apple 公证。参见 [启动入口](main.go)、[安装包清单](npm/package.json) 和 [构建脚本](Makefile)。

使用 Node.js 20 或更高版本安装并启动。

```sh
npm install -g @zhuyan-tech/declaude-science
declaude-science
```

[命令行启动器](npm/bin/declaude-science.cjs)会将应用安装到 `~/Applications/DeClaude Science.app`。只安装时运行 `declaude-science --install`。也可以在 [GitHub Releases](https://github.com/ZhuYanTech/DeClaude-Science/releases) 下载对应的 ZIP 并解压到可写的应用程序目录。v0.1.0 用户需要先退出旧版并手动安装这次更新。

从 v0.1.1 起，在 **Settings → General → About** 点 **Check for updates**。如有新版，可查看对应的 GitHub 更新日志，保存工作后点 **Update and restart**。**Automatic updates** 默认关闭，开启后会在启动时检查、安装新版并重启。网络异常可继续使用当前版。参见[设置页](internal/shell/panel.js)和[更新服务](internal/update/service.go)。

应用内更新只替换当前运行的应用。命令 `declaude-science --version` 显示 npm 包内的版本，应用版本以 About 为准。旧版启动器会保留已经升级的应用。参见[安装逻辑](internal/update/bundle.go)。

## 构建与发布

在 Apple Silicon Mac 上安装 Go、Node.js 和 Xcode，按 [go.mod](go.mod) 与 [GitHub Actions](.github/workflows/release.yml) 选择版本。将 [CS Manager](https://github.com/ZhuYanTech/CS-Manager) 检出到本地，设置 `CS_MANAGER_DIR` 指向包含 [固定提交](scripts/prepare.mjs) 的仓库。

```sh
export CS_MANAGER_DIR=/path/to/CS-Manager
make check
```

[Makefile](Makefile) 执行格式、脚本语法、竞态测试、静态检查、构建、签名和安装包验收。产物在 `dist/`。没有官方应用的机器会跳过[真实内核资源测试](internal/shell/customize_test.go)。另可使用 `make smoke` 启动[隔离的交互验收工作区](main_test.go)。

[发布流程](.github/workflows/release.yml)在拉取请求和推送到 main 时检查 macOS 构建。将 [应用版本](internal/shell/customize.go) 和 [npm 版本](npm/package.json) 升到相同的稳定版，推送 main 后再推送带更新说明的 `vX.Y.Z` 附注标签。标签构建通过后以版本号创建 GitHub Release，并将同一份 tgz 发布到 npm。首次发布可使用 GitHub Actions 仓库密钥 `NPM_TOKEN`，后续可在 npm 为该仓库的 `release.yml` [配置可信发布](https://docs.npmjs.com/trusted-publishers/)。重跑发布时优先复用已上传的同版安装包。
