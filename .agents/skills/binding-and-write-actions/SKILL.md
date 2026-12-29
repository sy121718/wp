---
name: binding-and-write-actions
description: 设计或调整 go_wp HTTP 请求绑定、DTO 字段语义、写动作、文件上传和响应出口。
---

# 绑定与写动作

## 先选响应，再独立选输入编码

相同接收者、输入、返回签名和处理逻辑的入口共用方法，各路由分别声明视图、守卫和协议。单条和批量操作先核对字段、事务和失败语义。JSON、Form 或返回数据有差异时保留真实绑定与出口，共用业务服务。见[处理器门禁](../../../public/test/architecture/controller_duplication_test.go)。

从真实消费方查 [路由绑定](../../../pkg/web/view_binding.go)，注册时按 `func(c *web.Ctx)` 的返回签名确定出口。协议在鉴权、CSRF、限流和请求体拒绝前可识别，不猜路径前缀或请求头，不复制双端点。

| 返回签名 | 注册与转交 |
|---|---|
| `error` | 仅需消息时用 `g.POST(path, guard, h.Update)` 自动选择 Action，不挂在 Fragment、JSON 或 Stream 组。绑定失败 `return err`，成功直返服务调用 |
| `(any, error)` | 固定视图绑定模板，数据消费者标明 `.JSON()` 并返回 `{code,message,data}`。失败 `return nil, err`。可直返服务的具体类型结果，注册的处理器仍须符合签名 |
| `(web.Result, error)` | 按请求选 `c.View`、`c.Fragment`、`c.Block` 或定制响应。消息回执显式 `.Action()`。预览、下载、图片、SSE、采集 204 各守自身协议，已写 body 后用 `response.ErrHandled` 防止二次写出 |

需要公共 HTML 提示片段时，[路由](../../../pkg/web/router.go) 用 `g.SuccessFragment().POST(...)`，只接受返回 `error` 的处理器。普通 `.Fragment()` 不能替代它。按消费者区分 HTML 与 Action，核对[协议冲突用例](../../../pkg/web/direct_handler_test.go)。

固定 HTML 在路由末尾用 `.Page("路径.html")`、`.Fragment("路径.html")`，或模板头写 `{* @route GET /admin/demo *}`。模板头默认整页，可加 `block=块名` 或 `bare`，二者互斥且均为局部。`bare` 跳过后台导航与权限公共数据注入，保留路由鉴权和请求语言。单路由无参 `.Page()`、`.Fragment()` 没有模板声明时去掉模式首斜杠补 `.html`。组协议不启用默认路径，动态模式显式绑定。

组合根通过 `pkg/view.SetAdminPort` 提供 CSRF、授权菜单、资源与权限事实，`InstallOnRouter` 装配公共数据和成功失败出口。挂完路由调用 `router.BindViews()`，拒绝冲突、缺少绑定、无效目标与未注册声明。独立测试按范围接线，模块不另设出口。

## 用真实请求验证绑定

- [统一绑定](../../../pkg/binding/binding.go)的 `Query[T]`、`Form[T]`、`JSON[T]` 返回 `(*T, error)`。Query 只读查询串，按 `listquery` 白名单回填 `ListQuery`。Form 只读 body，接受 urlencoded 和 multipart，仅它在字段解析前执行 `ValidatePresence`。复杂输入用 JSON。后两种设置 `Cache-Control: no-store`。对照 [请求指南](../../../docs/guide/http-and-writes.md) 核验错误链、非表单编码等参数错误 400 和请求体超限 413。查询绑定不主动设置 no-store。
- 上传唯一例外用 [c.FormMultipart(&req)](../../../pkg/web/form.go)，只接收 multipart，显式检查绑定失败和必需文件，按参数错处理，保留超限状态。
- DTO 仅校验必填、类型、格式、长度、范围和数组元素，不复用展示对象。操作人和授权范围由服务端提供。原生 name 对齐请求 tag，ID 保持字符串。分别试未勾选、显式否、空数字、0、缺失、清空集合、完整替换与 PATCH。禁止依赖任意嵌套表单下标、通用 presence Schema、万能 binder 和模块内同义包装。
- 核对[结构化消费者](../../../internal/tools/writecontracts/browser.go)，用 `go run ./cmd/write-contracts` 同步声明，按模块运行 `bash scripts/check-write-fields.sh <模块>`。用缺字段、空值、类型错误和状态不符验证实际解码。

## 核对界面提交与失败恢复

`<form x-write>` 和 `<form x-drawer>` 固定 POST。`<form x-action method="post">` 显式给出方法，用 `target`、`swap` 和 `feedback` 声明交互。后台原生 `<form data-write>` 给出 `method="post"` 和 `action`，表单内提供 `data-write-result` 及可见宿主的失败区。Jet 补齐默认目标与交换方式。自定义目标、指定 `formaction` 的提交按钮和独立发布的访客表单显式写出 `data-write-target` 和 `data-write-swap`。确认用 `data-confirm`，访客加 `data-write-session="visitor"`。复杂编辑器的 `data-write-builder` 交真实对象，普通表单不逐页拼 JSON 或藏序列化对象。

沿[表单采集](../../../pkg/view/ui/src/js/ui/native-form.ts)和[共享请求](../../../pkg/view/ui/src/js/ui/request.ts)核对提交按钮、form、formaction、跨表单字段、禁用行、CSRF 轮换与重试。普通提交防重复，可替换面板按目标取消。分别触发成功、绑定失败、业务拒绝和守卫提前拒绝。

- [Action 回执](../../../pkg/response/action.go)要求 `X-UI-Action: 1`、与真实状态相等的 code 和已取词的 message。可带字段消息映射 `data.fields`、明细 `data.items`（每项 message，可带字符串 id、name）。只按文本展示，不交换 HTML，不带业务对象、HTML、选择器或跳转指令。`data-write-feedback` 可选 toast、inline、silent，静默只影响成功提示。
- 列表、新行、预览、编辑表单和多区域替换复用 Jet 片段，全部校验后再交换。整页和片段失败用[公共错误模板](../../../pkg/view/ui/templates/admin/errors/)，模板出错用[最小模板](../../../pkg/view/ui/fallback.tmpl)保留状态、请求语言、可用请求 ID 和安全明细，避免递归。局部只更新宿主错误区，定位字段，保留输入、文件、富文本与未保存行。
- 仅有效 HTML 成功或 Action 成功可执行发起模板声明的刷新、关闭、跳转。普通数据 JSON、错误类型、重定向、网络失败和迟到响应不能触发。禁止响应头控制导航、JSON 转 DOM 解释器及 HTMX 运行时、请求属性和事件。
