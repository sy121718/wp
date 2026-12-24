# 请求绑定、控制器出口与响应协议

写法以 [AGENTS.md](../../AGENTS.md) 的「响应协议」「写操作」「分层判据」为准。排查一条请求时，把发起方实际提交的内容和接收方期待的响应分别记下来。

## 沿请求查输入

从目标模块的路由注册找到实际处理器，再查 [统一绑定入口](../../pkg/binding/binding.go) 与 [底层字段解析](../../pkg/web/binding.go)。查询条件看 URL、query/form tag 和列表条件回填。表单看编码、实际提交的 name 和 body，特别注意 disabled、未勾选、重复字段和空集合。结构化数据核对 JSON 原文及 DTO tag。

文件上传另看 [严格 multipart 入口](../../pkg/web/form.go) 的 `c.FormMultipart(&req)`。核对路由请求体上限、解析错误和必需文件是否到达。普通文本字段与真实文件部分分别测试。

`Form[T]`、`Query[T]`、`JSON[T]` 与对应的 `Parse*` 都返回 `(*T, error)`。主入口包装绑定错误，`Parse*` 返回原始错误。`Form` 在字段解析前检查 `ValidatePresence`，`ParseForm` 在字段和自定义绑定后检查。JSON 和查询不执行该检查。表单与 JSON 设置 `no-store`，查询绑定不主动设置。

## 沿响应查消费者

[路由声明](../../pkg/web/router.go) 决定中间件提前拒绝时使用的协议。[请求上下文](../../pkg/web/context.go) 构造页面、片段或区块结果，[结果实现](../../pkg/web/result.go) 负责分发。以现有请求 DTO 和服务为例，下面只展示绑定和出口之间的关系，标识符按实际模块替换。

```go
func (h *Handle) Update(c *web.Ctx) (web.Result, error) {
    req, err := binding.Form[dto.UpdateReq](c)
    if err != nil {
        return nil, err
    }
    return web.Done(h.svc.Update(c.Request().Context(), req))
}
```

此例只需反馈成功或失败，可在受保护的路由组注册 `g.Action().POST("/update", h.Update)`，沿用该操作的鉴权和 CSRF。服务只返回错误时用 `web.Done(err)`，已处理错误分支时可写 `return web.Success(), nil`。参考 [脚手架](../../cmd/make-module/main.go) 与[统一消息解析](../../pkg/response/action.go)。

例如收到 HTTP 422、`X-UI-Action: 1` 与 JSON 响应时，可按下面的结构检查字段与明细。

```json
{"code":422,"message":"请检查输入","data":{"fields":{"title":"请输入标题"},"items":[{"id":"42","name":"示例","message":"状态已改变"}]}}
```

`code` 与 HTTP 状态一致。没有字段和明细时可省略 `data`。用错误状态、无标记的数据 JSON、状态不一致和迟到响应分别验证成功动作不会误触发。反馈样式见[原生表单](../ui-components.md#34-写成功--写失败反馈)。

## 需要界面结构时

页面和片段可由控制器显式返回 `c.View`、`c.Fragment` 或 `c.Block`。固定视图也可通过[路由绑定](../../pkg/web/view_binding.go) 或模板头 `@route` 指定，再由 `return c.Respond(h.svc.List(ctx, req))` 转交服务结果。要更新业务区域，看实际 Jet 模板是否与整页共用同一结构。即便编辑器提交 JSON，对应结果也可能是 HTML。确认真正由程序消费的数据时，再查 JSON 响应与错误消息。

- 错误页与片段使用[公共模板](../../pkg/view/ui/templates/admin/errors/)。排查模板本身失败时对照[内置应急模板](../../pkg/view/ui/fallback.tmpl)和[真实 HTTP 测试](../../pkg/view/failure_template_test.go)，检查原状态、语言、请求 ID 与转义。
- 共享视图接线看 [InstallOnRouter](../../pkg/view/admin_page.go)、[应用注入端口](../../internal/routers/view_ports.go) 和 [失败出口](../../pkg/view/failure.go)。独立文档或字节流检查何时已开始写入。
- 浏览器侧从 [共享请求](../../pkg/view/ui/src/js/ui/request.ts) 与 [原生表单](../../pkg/view/ui/src/js/ui/native-form.ts) 核对发起者、目标、错误区和成功动作。分别验证首次成功、拒绝后保留输入和修正重试。
- 字段对账以方法和路径找到真实处理器。运行 `go run ./cmd/write-contracts -check` 检查漂移，确认输入契约有意变化才重新生成。按目标模块运行 `bash scripts/check-write-fields.sh 模块名`，查看条件控件和未检查分支。
