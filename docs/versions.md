# 开发进度

你写每版要做什么。AI 保留目标原文，每次只在该版本下追加一条概要：实际做了什么、结果如何。值得保留的做法、问题和验证证据追加到 `versions/v版本号.md`，同一版本只用一个文件。项目背景见 [Background](background.md)。

## v0.1.0

### 本版要做什么

- 第一个初始版，实现能打开，界面和Claude Science一样
  - 应用名显示为DeClaude Science 带版本标签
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
