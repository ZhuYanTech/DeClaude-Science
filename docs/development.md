# 开发与发布

[首次贡献](../CONTRIBUTING.md) · [工作约定](../AGENTS.md) · [版本记录](versions.md) · [安装和更新](../README.md#安装和更新)

## 运行环境

使用 Apple Silicon Mac，安装 Xcode、Go（见 [go.mod](../go.mod)）、Node.js（[持续集成](../.github/workflows/release.yml)使用 24）和 Python 3。首次运行需要下载 Go 依赖。图标使用 Swift 和 iconutil，Xcode 26 及以上另编译图标目录。首次打包会在 `.build/dmg-tools` 安装[固定版本工具](../scripts/dmg-requirements.txt)。以下命令在仓库根目录执行。

## 按改动选择验证

| 改动 | 命令与通过标准 |
| --- | --- |
| [独立更新官网](#独立更新官网) | `make check-site` 校验双语内容、平台提示、截图、资源和下载地址。 |
| 中文文档 | `make check-docs` 核对版本、目标、链接、图片和脚本回归用例。手工打开截图与站外链接。 |
| 工作区或界面 | `make test` 检查格式、脚本语法、Go 竞态测试和静态分析。运行 `go test -count=1 -v -run '^TestPinnedAssets$' ./internal/shell`，确认是 PASS。缺少 /Applications 下的官方应用时会 SKIP。 |
| 首次启动 | `DCS_NPM_SMOKE=1 go test -count=1 -v -run '^TestNPMRuntime$' ./internal/shell` 下载约 198 MiB，校验固定内核与离线复用。准备好网络和可用的运行组件使用权限再执行。 |
| 恢复工作区 | `DCS_RESTORE_SMOKE=1 go test -count=1 -v -run '^TestRestoreWorkspace$' .` 在临时目录两次启动真实内核，核对退出后复制、恢复和重新打开。 |
| 安装与升级 | `make dmg` 构建并挂载检查拖放布局。完整的 `make check` 还会测试离线安装、重复安装、签名和忙碌时回退。 |

[交互测试](../main_test.go)使用真实内核。运行 `DCS_SMOKE_LANGUAGE=zh-Hans make smoke`，等日志打印 Ready、临时目录和测试服务地址。缺少已安装的匹配内核时会[按需下载](../internal/shell/source.go)。在 ego-lite 的 Node 环境中执行下段，替换临时目录。不要把一次性链接写进日志、截图或命令行。

```js
const root = '/private/tmp/dcs-替换为本次目录编号';
const net = await import('node:net');
const task = await createTaskSpace('DeClaude 本地验收');
const url = await new Promise((resolve, reject) => {
  let data = '';
  net.connect(root + '/open.sock').on('data', b => data += b)
    .on('end', () => resolve(data)).on('error', reject);
});
await task.page('p1').goto(url);
```

用设置中的自定义接口选择 OpenAI Chat Completions，将 Ready 行最后的网址加上 `/v1`，无密钥，选择 lab-alpha。新建测试项目并发送一句话，应收到 `Local model lab-alpha is connected.`。这是固定响应测试。论文对读需要另配真实模型。测试仍会检测本机 Magpie 和 Codex。结束时在临时目录创建空文件 `done`，等待测试清理并退出，再在 ego-lite 中结束验收空间。

## 独立更新官网

只改 `site/`、网站测试 `scripts/check-site.test.mjs` 或 [Site 工作流](../.github/workflows/site.yml)时，保留当前应用版本和已发布的下载链接。只需 Node.js 24 和 make。官网是静态文件，无需安装前端依赖或构建应用。

```sh
make check-site
python3 -m http.server 48715 --bind 127.0.0.1 --directory site
```

用 ego-lite 打开 `http://127.0.0.1:48715/` 验收改动。拉取请求只检查网站。合入 main 后，Site 在 Linux 上检查网站，核对最新正式版的 DMG 附件和 main 上的 `site/` 内容，部署至 [GitHub Pages](https://zhuyantech.github.io/DeClaude-Science/) 并比对公开首页。验收记录见 [Site 运行记录](https://github.com/ZhuYanTech/DeClaude-Science/actions/workflows/site.yml)。不改版本号、打标签或发布 GitHub Release 和 npm 包。

网站和应用同时改动时，main 上的 Site 只检查，网站跟随下方的应用发布流程上线。修改网站时尽量将其与其他无关改动分开提交和推送。

## 构建与发布

1. 依次更新 [Version](../internal/shell/customize.go)、[npm 版本](../npm/package.json)、[构建号](../scripts/Info.plist)和[首页](../README.md)。检查第三方许可与实际依赖一致。许可全文[嵌入应用](../main.go)，旧版[更新器](../internal/update/npm.go)对归档路径有白名单，添加归档文件前要验证旧版升级。
   同步 [site/index.html](../site/index.html) 的安装包和发布说明链接。运行 `python3 -m http.server 48715 --bind 127.0.0.1 --directory site`，用 ego-lite 验收双语、截图和平台提示。保留历史截图和实测记录对应的真实版本号。
2. 保留[开发进度](versions.md)中用户的目标原文和顺序，按[版本文档约定](../AGENTS.md#版本文档和发布)记录。当版收尾只留「本版目标」和一条「交付结果」，链接同一份 `docs/versions/vX.Y.Z.md`。详情标题用 `# vX.Y.Z · 标题`，二级标题依次为「更新说明」「验收证据」「已知限制」。更新说明按顶层目标从 1 连续编号，每项一行。逐项复核证据、最终截图、升级路径和限制。
3. 运行下列检查。[文档脚本](../scripts/check-docs.mjs)与[打包脚本](../scripts/package.mjs)把发布说明和 npm 首页里的相对链接固定到对应标签。核对 `dist/` 的 DMG、ZIP 和 tgz，在干净目录检验准备提交的同一棵文件树。检查失败或文档不完整时停止发布。
4. 将代码、文档、测试和证据一起提交并推送 main。确认 [Actions](https://github.com/ZhuYanTech/DeClaude-Science/actions/workflows/release.yml) 对该提交检查成功，才用 `git tag -a vX.Y.Z <已通过的提交> -m "DeClaude Science vX.Y.Z"` 创建附注标签，随后 `git push origin vX.Y.Z`。不要移动已发布标签。
5. [发布工作流](../.github/workflows/release.yml)按标签生成说明、上传附件并核对下载，以同一 tgz 发布到 npm。维护者需预先配置仓库密钥 NPM_TOKEN 或 [npm 可信发布](https://docs.npmjs.com/trusted-publishers/)。核对 GitHub Release 的说明、附件和 SHA-256，以及 Actions 摘要中的 npm latest、下载比对。打开对应版本 npm 页面检查安装入口。失败时报告所在步骤，解决原因后重跑原任务，复用已有附件。无需为发布状态再提交文档。
6. 发布校验通过后，`pages` 任务调用 [Site 工作流](../.github/workflows/site.yml)。只有标签中的网站与 main 当前网站一致且下载包已发布时，才部署并比对线上首页。仓库 Pages 使用 GitHub Actions，`github-pages` 环境允许 main 和版本标签 `v*.*.*`。若仅网站失败，重试失败的任务即可。用 ego-lite 打开[项目主页](https://zhuyantech.github.io/DeClaude-Science/)验证实际下载，核对 GitHub About 的 Website 与 [npm homepage](../npm/package.json) 一致。

```sh
make check RELEASE_TAG=vX.Y.Z
node scripts/check-docs.mjs --notes
```

[历史补发脚本](../scripts/supplement-013.sh)只处理 v0.1.3 的构建 4，常规版本不使用。
