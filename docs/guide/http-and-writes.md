# 请求绑定、控制器出口与响应协议

请求协议与控制器签名见[绑定与写操作技能](../../.agents/skills/binding-and-write-actions/SKILL.md)。排查时分别核对输入来源与响应协议。

## 沿请求查输入

从目标模块的路由注册找到实际处理器，再查 [统一绑定入口](../../pkg/binding/binding.go) 与 [底层字段解析](../../pkg/web/binding.go)。查询条件看 URL、query/form tag 和列表条件回填。表单看编码、实际提交的 name 和 body，特别注意 disabled、未勾选、重复字段和空集合。结构化数据核对 JSON 原文及 DTO tag。

文件上传另看 [严格 multipart 入口](../../pkg/web/form.go) 的 `c.FormMultipart(&req)`。核对路由请求体上限、解析错误和必需文件是否到达。普通文本字段与真实文件部分分别测试。

`Form[T]`、`Query[T]`、`JSON[T]` 都返回 `(*T, error)`，可用 `errors.Is` 或 `errors.As` 从错误链识别原始原因。`Form` 在字段解析前检查 `ValidatePresence`。JSON 和查询不执行该检查。表单与 JSON 设置 `no-store`，查询绑定不主动设置。

### 字段声明示例

| 声明 | 绑定行为 |
|---|---|
| `query:"project,single"` | 拒绝重复参数。查询只沿用同名 form 字段名，不继承表单选项。 |
| `form:"ids"` 配合切片 | 保留同名字段的全部值和输入顺序。 |
| `form:"items,json"` | 解析单个字段中的 JSON，非法内容定位到该字段。 |
| `form:"enabled,checkbox"` | 忽略大小写和首尾空白，`1`、`true`、`yes`、`on` 为真。 |
| `form:"enabled,checkbox=1"` | 只在提交值恰好为 `1` 时勾选。 |
| `form:"days,digits=7"` | 仅接受无符号十进制数字，非法、溢出或未提交时采用指定默认值。 |
| `form:"price,trim"` | 转换前去掉首尾空白。 |
| `form:"pageSize,default=20"` | 缺失、空白或转换失败时回到声明的默认值。需要拒绝非法输入的字段用普通绑定。 |
| `form:"price,omitblank"` 配合指针 | 空白值不赋值，`0` 仍为显式零值。 |
| `form:"-" formBlank:"price"` 配合布尔字段 | 标记该输入是否已提交且为空白，用于区分缺失与清空。 |
| `form:"-" formPrefix:"attr:"` 配合 `map[string][]string` | 只收集指定前缀且后缀非空的键，去掉前缀并保留重复值。 |

## 库存原因的读取与写入

[库存路由](../../internal/module/inventory/inbound/http/inventory_router.go)把读取抽屉、提交表单和数据查询分开。抽屉和提交共用写权限，查询使用读权限，见[鉴权指南](auth-and-site-face.md)。

| 请求 | 输入与处理器 | 成功出口 |
|---|---|---|
| GET `/admin/inventory/reasons/new` | [InventoryReasonNewPage](../../internal/module/inventory/inbound/http/inventory_reason_handle.go) 读取表单初值 | [抽屉 HTML](../../internal/templates/admin/inventory/drawers/inventory_reason_new.html) |
| POST `/admin/inventory/reason/create` | 同文件 InventoryReasonCreate 绑定 `Form[ReasonFormReq]`，用 CreateReq 转交服务 | 返回 error，路由自动选择 Action |
| GET `/api/inventory/reason/list` | [ListReasons](../../internal/module/inventory/inbound/http/inventory_handle.go) 绑定 `Query[ListReasonReq]` | 按筛选条件返回 JSON 数据 |

需要公共 HTML 成功提示时另有 `.SuccessFragment()`，见[订单路由](../../internal/module/order/inbound/http/order_router.go)的备注操作。它只接收返回 error 的处理器，不能把普通 `.Fragment()` 当成同一个入口。

## 只需要操作消息

假设后台路由组 `g` 已有会话、工程范围和 CSRF 中间件。该操作按自身路径和方法授权，使用 [mw.RouteAuthz()](auth-and-site-face.md#对照真实路由)。服务返回 `error` 时，控制器可以直接交回错误或 `nil`。

```go
func (h *Handle) Update(c *web.Ctx) error {
    req, err := binding.Form[dto.UpdateReq](c)
    if err != nil {
        return err
    }
    return h.svc.Update(c.Request().Context(), req)
}

// 在模块注册函数中
g.POST("/update", mw.RouteAuthz(), h.Update)
```

[路由注册](../../pkg/web/router.go) 根据这个处理器签名确定 Action 协议。成功、绑定失败、服务报错和守卫提前拒绝都可用同一个客户端入口验证。若旧路由组固定为 `.Fragment()`、`.JSON()` 或 `.Stream()`，注册前先核对其消费者，避免把返回 `error` 的处理器挂到冲突的协议下。对照[统一消息解析](../../pkg/response/action.go)检查消息和状态，示例中的 DTO 和服务替换成实际模块的实现。

例如收到 HTTP 422、`X-UI-Action: 1` 与 JSON 响应时，可按下面的结构检查字段与明细。

```json
{"code":422,"message":"请检查输入","data":{"fields":{"title":"请输入标题"},"items":[{"id":"42","name":"示例","message":"状态已改变"}]}}
```

`code` 与 HTTP 状态一致。没有字段和明细时可省略 `data`。用错误状态、无标记的数据 JSON、状态不一致和迟到响应分别验证成功动作不会误触发。反馈样式见[原生表单](../ui-components.md#34-写成功--写失败反馈)。

## 同一份服务结果用于整页、片段或 JSON

```go
func (h *Handle) List(c *web.Ctx) (any, error) {
    req, err := binding.Query[dto.ListReq](c)
    if err != nil {
        return nil, err
    }
    return h.svc.List(c.Request().Context(), req)
}

// pages 的组前缀为 /admin/demo，api 的组前缀为 /api/demo
pages.GET("/list", readGuard, h.List)
pages.GET("/rows", readGuard, h.List)
api.JSON().GET("/list", apiGuard, h.List)
```

服务可以返回具体的 `(*dto.ListResp, error)`。Go 在上面的 `return` 处把第一个结果赋给 `any`。路由登记的是 `func(*web.Ctx) (any, error)` 这个签名，不能把 `func(*web.Ctx) (*dto.ListResp, error)` 直接当成它注册。

下面的模板假设服务结果有 `Rows` 字段，每一项有 `Title`。两个声明写在同一文件头，整页包含列表，局部请求只渲染 `rows`。

```html
{* @route GET /admin/demo/list *}
{* @route GET /admin/demo/rows block=rows *}
<main>
    {{block rows()}}<ul>{{range row := .Rows}}<li>{{row.Title}}</li>{{end}}</ul>{{end}}
</main>
```

若模板地址由 Go 指定，可在单条路由后写 `pages.GET("/list", readGuard, h.List).Page("admin/demo/list.html")` 或 `.Fragment("admin/demo/components/rows.html")`。单路由无参 `.Page()`、`.Fragment()` 先查模板声明，无声明时将静态路由模式去掉首斜杠并补 `.html`。动态路由显式绑定。仅在组上声明协议不会自动绑定同名文件。所有模块挂载后由组合根调用 [BindViews](../../pkg/web/view_binding.go)。

需要根据请求选择不同模板时，使用 `(web.Result, error)`，例如 `return c.View(templateName, data), nil`。局部可用 `c.Fragment` 或 `c.Block`。用[真实 HTTP 用例](../../pkg/view/jet/view_routes_test.go)对照 HTML、JSON 和 Action 出口，特别检查守卫拒绝时未调用服务。

- 错误页与片段使用[公共模板](../../pkg/view/ui/templates/admin/errors/)。排查模板本身失败时对照[内置应急模板](../../pkg/view/ui/fallback.tmpl)和[真实 HTTP 测试](../../pkg/view/failure_template_test.go)，检查原状态、语言、请求 ID 与转义。
- 共享视图接线看 [InstallOnRouter](../../pkg/view/admin_page.go)、[应用注入端口](../../internal/routers/view_ports.go) 和 [失败出口](../../pkg/view/failure.go)。独立文档或字节流检查何时已开始写入。
- 浏览器侧从 [共享请求](../../pkg/view/ui/src/js/ui/request.ts) 与 [原生表单](../../pkg/view/ui/src/js/ui/native-form.ts) 核对发起者、目标、错误区和成功动作。分别验证首次成功、拒绝后保留输入和修正重试。
- 字段对账以方法和路径找到真实处理器。运行 `go run ./cmd/write-contracts -check` 检查漂移，确认输入契约有意变化才重新生成。按模板路径筛选，例如运行 `bash scripts/check-write-fields.sh admin/inventory`，查看条件控件和未检查分支。
