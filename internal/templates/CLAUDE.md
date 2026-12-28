# 应用模板工作索引

分层见[全仓通则](../../AGENTS.md#前端层与入口)。开发步骤见[后台 Jet 与原生交互技能](../../.agents/skills/admin-ui-jet-native/SKILL.md)，用例见[部件手册](../../docs/ui-components.md)。

## 按用途找文件

| 要改的内容 | 从这里开始 |
|---|---|
| 后台页面 | [admin](admin/) 下按页面找整页，先核对路由归属。例如 [user](admin/user/) 的客户页面由 [customer](../module/customer/README.md) 挂载。对应的抽屉在 `drawers/`，局部内容在 `components/` |
| 应用共享界面 | [admin/partials](admin/partials/) 放跨模块的应用部件，如 SEO 和 AI 助手。通用控件见 [公共 UI](../../pkg/view/ui/templates/admin/partials/) |
| 画布与工作台 | [workbench](workbench/) 放宿主、面板和主题字段。后台主题页也复用这里的主题字段 |
| 访客接口响应 | [site](site/) 放购物车、支付、邮件偏好等动态响应和纯文本消息。普通已发布页面走静态发布链路 |
| 构建器节点外壳和占位 | [components](components/) 的 Jet 文件由 [components_embed.go](components_embed.go) 加载 |
| 独立渲染的字符串或文档 | [fragments](fragments/) 由 [fragment_render.go](fragment_render.go) 加载，包含邮件正文、导航和导出说明等。HTTP 局部响应跟随所属页面 |
| 应用脚本与资产 | [src/js](src/js/) 是 TypeScript 源码，[static](static/) 收纳静态资源、构建产物和浏览器测试。资源合并见 [static_embed.go](static_embed.go)，清单由构建生成 |

[jet_adapter.go](jet_adapter.go) 选择开发或发布模板源，[ui_mount.go](ui_mount.go) 合并公共 UI、编辑器与应用模板并检查冲突。[document_body.go](document_body.go) 用于定位 HTML 文档的正文结束位置。

## 源码与生成物

- `admin/<mod>/` 顶层整页继承 `../layout.html`，独立抽屉片段不套布局。子目录引用应用公共部件用 `../../partials/…`。路由绑定和共享错误出口见[请求指南](../../docs/guide/http-and-writes.md)。
- 公共控件源码在 [UI](../../pkg/view/ui/src/)，画布通用能力在[编辑器](../../pkg/builder/editor/src/)，应用交互在 [src/js](src/js/)。三层合成同一个 `/static`，逻辑路径重名会报错。改源后运行 `go run ./cmd/assetbuild`，不直接修改生成物。
- Go 契约生成、TS 未知输入校验、按需加载和浏览器请求验收见[前端契约](../../docs/frontend-typescript.md)。修改 Jet 指令或组件声明后运行 `go run ./cmd/jet-html-data`，同步[编辑器提示](../../docs/html-custom-data.json)，再用 `bash scripts/check-jetcheck.sh` 验证。

## 从页面定位源码

- 从 [admin](admin/) 的页面、抽屉或局部模板追到 [公共部件](../../pkg/view/ui/templates/admin/partials/) 和 [Jet 接线](../../pkg/view/jet/)。排查缺键时对照正常、空结果和失败三种数据，区分可选键、空值和零值。取词查全局 `t` 与 [默认词库](../../public/lang/)。
- 表单与局部响应沿 [请求指南](../../docs/guide/http-and-writes.md)、[视图绑定](../../pkg/web/view_binding.go)、[共享交互](../../pkg/view/ui/src/js/ui/) 和 [应用脚本](src/js/) 定位。侧栏和操作入口对照 [资源与授权](../../docs/guide/auth-and-site-face.md)。
- 画布宿主从 [editor-app](src/js/editor-app/) 查到 [编辑器](../../pkg/builder/editor/)。选图看 [openMediaPicker](src/js/editor-app/methods/media.ts)，富文本附件查 [bindRichAttachmentPicker](../../pkg/builder/editor/src/js/editor/methods/controls/text.ts)。上传入口和边界见 [媒体模块](../module/media/) 与 [媒体门禁](../../public/test/architecture/media_single_source_gate_test.go)。
- 视觉令牌与交互状态查 [ui.css](../../pkg/view/ui/assets/css/ui.css) 和 [theme.css](../../pkg/view/ui/assets/css/theme.css)。排查布局可比较 1440、768、375 像素视口，分别试鼠标、滚轮、触摸与键盘，留意焦点、弹层、滚动和窄屏可达性。
- 资产合成见 [static_embed.go](static_embed.go)，真实交互用例见 [浏览器测试](static/js/ui/)。按需加载和 `interactionDebug` 调试步骤见上方技能。

## 测试位置

- 嵌入、挂载和渲染适配的单元测试留在本目录。[testdata](testdata/) 放测试样例。Jet 语法、函数与作用域测试见 [pkg/view/jet](../../pkg/view/jet/)。
- 业务页面、片段和交互集成测试见 [viewtest/templates](../../public/test/viewtest/templates/)，模板与资产源码门禁见 [architecture/templates](../../public/test/architecture/templates/)。测试命令见[验收指南](../../docs/guide/testing-and-gates.md)。
