# 许可与分发范围

DeClaude Science 是 ZhuYanTech 的独立项目，与 [Anthropic 的 Claude Science](https://www.anthropic.com/news/claude-science-ai-workbench) 没有官方隶属或背书关系。安装本项目不会授予上游产品、商标或任何模型服务的使用权。以下按文件和发布物说明，适用于本仓当前版本。

| 材料 | 核对依据 | 分发时如何处理 |
| --- | --- | --- |
| Luke Jiang 授权的自有启动器、适配层、脚本、测试和原创文档文字 | [LICENSE](../LICENSE)、[npm 字段](../npm/package.json)、[MIT 原文](https://opensource.org/license/mit) | MIT。可以使用、修改、再分发和商用，副本或实质性部分需保留版权与许可声明。下列外部内容和品牌素材另计。 |
| Go 与依赖 | [go.mod](../go.mod)、[go.sum](../go.sum)、[声明全文](../THIRD_PARTY_NOTICES.txt) | mygo v0.10.0、parse/v2 v2.25.0 为 MIT。Go、x/sys v0.48.0、x/text v0.43.0、x/net v0.59.0 为 BSD 三条款，保留声明、条件和免责声明，不以作者名义背书。purego v0.11.1 为 [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0)，保留许可及适用声明，修改其文件须标明。清单包含间接依赖，实际链接以构建结果为准。 |
| DMG 工具和拖放背景 | [固定版本](../scripts/dmg-requirements.txt)、[builtin-arrow 用法](../scripts/dmg.py)、[声明全文](../THIRD_PARTY_NOTICES.txt) | dmgbuild 1.6.7、ds_store 1.3.4、mac_alias 2.2.4 的发行包元数据均为 MIT。保留声明。构建工具用于生成磁盘映像。 |
| 官方运行组件与页面资源 | [来源和校验](../internal/shell/source.go)、[独立副本](../internal/shell/runtime.go)、[打包清单](../scripts/package.mjs) | DMG、ZIP、tgz 不捆绑官方程序。启动读取匹配的本机文件、缓存或另行下载两个 npm 分卷。在独立目录适配副本。使用条件由上游决定，设置中的许可用途选择不会改变授权。 |
| 图标、商标、界面截图与[分享图](versions/v0.1.4/social.png) | [母图](../assets/DeClaude.icon/Assets/DeClaude.png)、[生成来源及参考](versions/v0.1.0.md#应用图标和标题标志)、[图标脚本](../scripts/icons.swift) | 双螺旋 D 由 ImageGen 生成，参考过上游风格。图标、品牌标识和截图中的上游界面不在自有代码 MIT 授权内。独立分发前核实权利或替换相关素材。 |
| 论文与第三方模型 | [示例原文链接](example.md)、[模型调用](../internal/models/provider.go) | 只提供原文链接、分析和核对位置，不分发论文全文。使用者应核查论文使用许可、机构政策及模型服务条款。 |

## 复核办法

在本仓运行下列命令。模块目录中的 LICENSE 或 LICENSE.md 及 Python 发行包的 dist-info/licenses 是第三方声明来源。[主程序](../main.go)内嵌两份许可文本，[打包验收](../scripts/package.mjs)对照仓库文件。DMG 用户也可将最后一行路径换为安装目录。

```sh
go list -deps -f '{{if .Module}}{{.Module.Dir}}{{end}}' . | sort -u
go version -m "dist/DeClaude Science.app/Contents/MacOS/DeClaude Science"
"dist/DeClaude Science.app/Contents/MacOS/DeClaude Science" --licenses
```

[分卷 1](https://www.npmjs.com/package/@zhuyan-tech/cs-runtime/v/0.1.76-darwin-arm64.1) 和 [分卷 2](https://www.npmjs.com/package/@zhuyan-tech/cs-runtime/v/0.1.76-darwin-arm64.2) 的 npm 许可均指向包内 README。两个归档的 `package/README.md` 都声明版权归 Anthropic、原软件获准再分发、使用受原发布者条款约束且未额外授予权利。可用 `npm pack --ignore-scripts @zhuyan-tech/cs-runtime@0.1.76-darwin-arm64.1` 和 `tar -xOf <归档> package/README.md` 核对，对 .2 重复。未见能独立证明本项目获授权范围的文件。

## 公开推广前的待办

- [ ] 待验证：向权利人取得书面依据，逐项确认两个分卷的托管、自动下载、适配副本和商业使用条件。核对分卷声明是否覆盖本项目及目标用户，不以下载成功推断权利。
- [ ] 待验证：由维护者核查图标生成时的服务条款、参考图相似性、名称和界面截图的宣传使用范围。保留可公开的授权记录或更换素材。
- [ ] 待验证：扩大分发前，按拟使用的具体模型、服务商及地区审查数据处理和服务使用条款，记录适用版本与限制。
