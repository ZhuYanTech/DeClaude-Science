# 隐私与安全

**[私密报告漏洞或数据泄露](https://github.com/ZhuYanTech/DeClaude-Science/security/advisories/new)**。登录 GitHub 后在仓库 Security 中选择 Report a vulnerability。提供受影响的版本、安装方式、最少复现步骤、可能影响和已脱敏的证据。无需提交真实数据或密钥。不要在公开问题、合并请求或截图里披露漏洞细节。若凭据已经泄露，先在服务商侧撤销并轮换。

## 一次使用中数据去了哪里

| 环节 | 本机 | 可能离开本机的数据和接收方 |
| --- | --- | --- |
| [启动](main.go) | [工作区](internal/workspace/workspace.go)运行独立服务，监听 127.0.0.1，以私有套接字连接应用。项目、历史和附件保存在[实际数据目录](docs/install.md#定位与备份)。启动错误可能留下 `.startup-*.log`。 | 本机内核和缓存都不可用时，[下载器](internal/shell/source.go)向 registry.npmjs.org 请求两个指定版本的 cs-runtime 分卷。npm 可见请求来源和包名。自动更新和模型检测另见下文。 |
| [模型检测](internal/models/discovery.go) | 启动便会查找 Magpie 服务和本机 Codex，不要求先发送对话。目录检测结果短暂缓存在内存。 | [网关检查](internal/models/provider.go)向本机 Magpie 请求根路径和 /v1/models，自动检测不带网关密钥。[Codex](internal/models/subscription.go)使用已有登录查询账号、模型及限额，可能联系 OpenAI。手动获取自定义目录会向所填基础地址的 /models 发送配置的认证信息，无需对话正文。 |
| [发送对话](internal/models/messages.go) | [适配层](internal/shell/adapter.cjs)按会话选择模型。路由名称、地址、模型 ID、认证方式和首选顺序保存在本机。 | 自定义服务或网关收到请求，可能包括系统指令、对话历史、工具说明、调用参数、返回内容和认证头。网关可转发给其上游。本机 Codex 的 ChatGPT 模式把对话交给 OpenAI。区分请求的路由与实际响应模型。 |
| [读取附件](internal/models/messages.go) | 文件可以留在项目中，授权的本机工具能提取文本。订阅路径会将图片、回复等写入临时目录，正常结束时[清理](internal/models/subscription.go)。 | 进入模型上下文的文件名、路径、提取内容、工具输出或图片、PDF 原始数据均可能发给所选服务。工具获准联网时还可能联系目标站点。即使文件在本机解析，提供给模型的结果也可能外发。 |
| [检查更新](internal/update/service.go) | 自动更新默认关闭。偏好保存在 `declaude-updates.json`。 | 手动点击或开启自动更新后，[更新器](internal/update/npm.go)向 registry.npmjs.org 查询本包 latest，安装时下载 tgz，核对完整性并[检查签名](internal/update/bundle.go)。这些请求不附项目内容或模型密钥。打开发布说明会访问 GitHub。 |

工作区启动设置了关闭遥测和非必要流量的环境变量。此表按本仓代码和实测会话整理，未对上游内核、第三方插件和网关做全流量审计。服务商的留存、训练和跨境策略待验证，请按所选服务条款和机构规定确认。处理敏感数据前先用公开材料检查接收方、联网权限及工具调用范围。提示词里的“不联网”无法阻止模型接口通信。

## 管理密钥

[模型库](internal/models/library.go)将自定义 API 或网关密钥放在进程内存。配置文件 `declaude-models.json` 记录是否需要密钥，不写入密钥值。[生命周期测试](internal/models/service_test.go)检查权限为 0600、重新打开需再输入。请勿把密钥填入名称、模型 ID、地址或提示词。

- 在“设置 → 功能 → 模型 → 编辑”点“清除密钥”并保存，或移除该配置。完全退出应用也会结束本次内存中的密钥使用。操作不会撤回已发送的数据。
- 以上仅针对模型库。Codex 使用自己的 [登录目录](internal/models/subscription.go)，Magpie 和其他连接器也有各自的凭据。需要退出或撤销时，到各自客户端或提供方处理。不要误删数据库配套的加密密钥。

## 提交日志前

在本机新建一段纯文本摘要，只保留出错阶段、状态码、版本、协议及必要错误信息。以下为虚构示意，方括号内容代表已删去的值。

```text
DeClaude Science v0.1.4 | macOS 27.3.1 arm64 | 自定义接口
POST https://[服务地址]/v1/chat/completions → HTTP 400
Authorization: Bearer [已移除]
x-api-key: [已移除]
文件 /Users/[用户]/[项目]/[文件名]    消息正文 [已移除]
```

同时清理邮箱、账户标识、内网地址、查询参数、Cookie、启动链接及会话标识。检查截图的标题栏、侧栏和通知。不要上传整个日志、模型配置、数据目录或备份。
