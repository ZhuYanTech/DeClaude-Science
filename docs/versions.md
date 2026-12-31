# 开发进度

你写每版要做什么。AI 保留目标原文，每次只在该版本下追加一条概要：实际做了什么、结果如何。值得保留的做法、问题和验证证据追加到 `versions/v版本号.md`，同一版本只用一个文件。项目背景见 [Background](background.md)。

## v0.1.2

### 本版目标：查漏补缺不乱代码

- MacOS版打包新增dmg，像主流应用一样，含图标，点击后加载窗口拖动图标到应用文件夹实现安装。
- 需要处理没有安装Claude Science的情况下，首次启动初始化时从npm下载及进度显示
- 默认data location 改为主目录 下的.declaude-science
- 启动画面：我观察到启动时有些状态更正在应用顶部标题栏，体验不好，同时Claude Science本身有启动加载页面，那就应该把所有初始化、加载、模型、项目加载等纳入到主界面一并展示，保留原加载动画或图标，把信息展示全面
- 设置 general-Licensing 默认为Non-commercial use
- Capabilities中model放到第一位、
- 修复模型问题，本机①安装Codex且已登录，但是暂不可用的情况下，错误提示是请先在本机 Codex 登录 ChatGPT，默认不是英文，后续版本要增加中英双语和语言自动识别和手动切换。修复判断逻辑和默认英文提示

### AI 执行记录 · [本版详情](versions/v0.1.2.md)

- 已生成 macOS DMG、ZIP 和 npm 包，完成首次内核下载与进度展示、新工作区默认目录、设置调整和 Codex 英文提示修复。`make check`、公网下载、缓存重启、挂载复制验签和设置页实测通过。未发布公网版本。[验收记录与截图](versions/v0.1.2.md#本机验收)
- 启动页改用工作台原版圆环，下方按顺序显示当前进度。Magpie 和 ChatGPT 只在后台检测，两者均不可用时已实测进入项目并通过自定义接口对话。重新打包及 `make check` 通过。[圆环与离线来源验收](versions/v0.1.2.md#圆环与可选模型来源)
- 按桌面版启动截图改为居中品牌卡片，使用橙色小圆环和逐项进度，下载对象和来源完整显示。深浅色、320 像素窄窗口、首次下载和缓存启动均实测通过，已重新打包。[启动卡片与下载文案](versions/v0.1.2.md#启动卡片与下载文案)
- 已发布 [GitHub v0.1.2](https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v0.1.2) 和 [npm 0.1.2](https://www.npmjs.com/package/@zhuyan-tech/declaude-science/v/0.1.2)。DMG、ZIP 和 npm 安装后的应用一致，0.1.1 更新器从公网升级临时副本通过。[正式发布与公网回验](versions/v0.1.2.md#正式发布与公网回验)

---

## v0.1.0

### 本版要做什么

- 第一个初始版，实现能打开，界面和Claude Science一样
  - 应用名显示为DeClaude Science 带版本标签
    - 设计一个适合的 logo，样子接近官方版，体现出 deClaude 的用意
  - 免登录直接进入主界面
    - 参考CS Manager的免登录实现
  - 设置按钮直接进入设置页，取消原文档菜单
  - 设置中的Model 放到Capabilities下，作为一个单独的菜单
    - 实现和CS Manager目前实现的模型管理一样功能，但UI保持原Claude Science
    - 参考CS Manager的自定义API实现
  - About 改为本应用相关
    - Check Update 暂时保留，等初始版发布后对接

### AI 执行记录 · [本版详情](versions/v0.1.0.md)

- 已整理项目背景和按版本协作的文档。应用代码尚未在本仓初始化，本轮未启动应用。
- 已建立本版详情文件，修复工作约定与背景文档中的 3 个断链。
- 已构建并启动 macOS Apple Silicon 版 DeClaude Science v0.1.0，验证免登录进入项目页、设置直达、Capabilities 下的 Model 与新版 About。自定义 API 在本机测试服务上完成双模型对话，Magpie 与 ChatGPT 已读到模型目录，`make check` 通过。[验收截图与边界](versions/v0.1.0.md#本机交付与验收)
- 修复 Magpie 与 ChatGPT 启动时未自动检测的问题。空配置打开 Model 即显示 8 个和 16 个模型，首选切换与刷新已实测，`make check` 通过。[自动检测与验收](versions/v0.1.0.md#magpie-和-chatgpt-自动检测修复)
- 完成双螺旋 D 标志，应用图标、原生窗口标题和工作台标题共用同一母图。已在本机重启并核对系统图标，浅色、深色及窄屏验收和 `make check` 均通过。[图标和页面截图](versions/v0.1.0.md#应用图标和标题标志)

## v0.1.1

### 本版目标
- 安装包托管到 npm
- 增加 GitHub action
  - 最简化的完成 CI 和 release，当前只考虑 macOS
  - 以版本号命名发布，完成 npm 发布
- 补齐前一版本的缺失的升级功能
  - 手动检查更新，自动更新选项
  - 从 npm 下载更新包，完成更新自动重启
  - 更新日志链接

### AI 执行记录 · [本版详情](versions/v0.1.1.md)

- 工作区和模型接入已改为本仓独立实现，完成 macOS arm64 安装包、按标签发布的 GitHub Actions 和 About 更新功能。独立构建、双模型对话、离线安装、忙碌回退及手动和自动更新重启均通过。[验证记录与发布状态](versions/v0.1.1.md)
- 已发布 [GitHub v0.1.1](https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v0.1.1) 和 [npm 0.1.1](https://www.npmjs.com/package/@zhuyan-tech/declaude-science/v/0.1.1)。公网安装、签名、应用内检查和发布包比对通过，已延长后续发布的公网验证等待时间。[验收记录](versions/v0.1.1.md#正式发布与公网回验)
