# DeClaude Science

面向科研工作者的科研工作台：以 Claude Science 0.1.76 为科研内核，实现免登录、自定义模型、中文支持、科研查看器、拓展其他能力等自建科研生态。

## 目标

- 做成一个独立应用，并通过npm发布更新版，实现版本升级
- DeClaude，把和Claude相关模块去掉或替换，比如登录、模型、升级和连接器等
- 不断优化原Claude Science的使用体验
- 为中国科研工作者提供一个Claude Science的Alternative

## 安装和更新

当前支持 Apple Silicon Mac，需 macOS 13 或更高版本。应用使用本地签名，未做 Apple 公证。参见[应用清单](scripts/Info.plist)、[安装包清单](npm/package.json)和[构建脚本](Makefile)。

**拖放安装**　打开 [GitHub Releases](https://github.com/ZhuYanTech/DeClaude-Science/releases) 中对应版本的 DMG，将 DeClaude Science 拖到 Applications，然后从应用程序目录启动。也可将 ZIP 解压到可写的应用程序目录。参见[磁盘映像](scripts/dmg.py)和[发布流程](.github/workflows/release.yml)。

**首次启动**　从 v0.1.2 起，[启动程序](internal/shell/source.go)优先读取 `/Applications/Claude Science.app` 里的 0.1.76（806773b6）内核，其次读取已校验的专属缓存。两者均不可用时，会从 npm 下载约 198 MiB，在[主窗口](internal/shell/startup.html)显示进度。无需预装 Claude Science 或 Node.js。下载失败可联网后重新打开应用。原始内核只读，定制写入[临时运行副本](internal/shell/runtime.go)。

**数据与偏好**　新工作区的项目、文件和历史记录默认保存在 `~/.declaude-science`。升级时若检测到旧版数据库，会沿用 `~/Library/Application Support/DeClaude Science/workspace/home/.claude-science`，保留原项目和密钥。可在 Settings → Storage 查看实际目录。模型配置、更新偏好和内核缓存仍在专属工作区的 `home` 下。参见[工作区](internal/workspace/workspace.go)和[启动入口](main.go)。

在 Settings → General → Licensing 中，未设置过用途时默认选择 **Non-commercial use**。请按实际用途选择。已保存的选择优先。模型设置位于 Settings → Capabilities → Model。参见[设置适配](internal/shell/customize.go)和[用途默认值](internal/shell/runtime.go)。

**npm 安装**　使用 Node.js 20 或更高版本安装并启动。

```sh
npm install -g @zhuyan-tech/declaude-science
declaude-science
```

[命令行启动器](npm/bin/declaude-science.cjs)会将应用安装到 `~/Applications/DeClaude Science.app`。只安装时运行 `declaude-science --install`。v0.1.0 用户需要先退出旧版并手动安装这次更新。

从 v0.1.1 起，在 **Settings → General → About** 点 **Check for updates**。如有新版，可查看对应的 GitHub 更新日志，保存工作后点 **Update and restart**。**Automatic updates** 默认关闭，开启后会在启动时检查、安装新版并重启。网络异常可继续使用当前版。参见[设置页](internal/shell/panel.js)和[更新服务](internal/update/service.go)。

应用内更新只替换当前运行的应用。命令 `declaude-science --version` 显示 npm 包内的版本，应用版本以 About 为准。旧版启动器会保留已经升级的应用。参见[安装逻辑](internal/update/bundle.go)。

## 构建与发布

在 Apple Silicon Mac 上安装 Go、Node.js、Python 3 和 Xcode，按 [go.mod](go.mod) 与 [GitHub Actions](.github/workflows/release.yml) 选择版本。检出本仓库后在项目根目录执行以下命令。

```sh
make check
```

[Makefile](Makefile) 执行格式、脚本语法、竞态测试、静态检查、构建、签名和安装包验收。首次打包会在 `.build/dmg-tools` 的虚拟环境中安装[固定版本的打包依赖](scripts/dmg-requirements.txt)。`make dmg` 单独构建磁盘映像。`make check` 产出应用、DMG、ZIP 和 npm 安装包，均在 `dist/`。没有官方应用的机器会跳过[真实内核资源测试](internal/shell/customize_test.go)。可用 `DCS_NPM_SMOKE=1 go test -count=1 -v -run TestNPMRuntime ./internal/shell` [验证公网下载与缓存](internal/shell/source_test.go)。另可使用 `make smoke` 启动[隔离的交互验收工作区](main_test.go)。

[发布流程](.github/workflows/release.yml)在拉取请求和推送到 main 时检查 macOS 构建。将 [应用版本](internal/shell/customize.go) 和 [npm 版本](npm/package.json) 升到相同的稳定版，推送 main 后再推送带更新说明的 `vX.Y.Z` 附注标签。标签构建通过后以版本号创建 GitHub Release，并将同一份 tgz 发布到 npm。首次发布可使用 GitHub Actions 仓库密钥 `NPM_TOKEN`，后续可在 npm 为该仓库的 `release.yml` [配置可信发布](https://docs.npmjs.com/trusted-publishers/)。重跑发布时优先复用已上传的同版安装包。
