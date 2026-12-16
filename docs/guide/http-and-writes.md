# 请求绑定、控制器出口与响应协议

判据见 [AGENTS.md](../../AGENTS.md)「响应协议」「写操作」「分层判据」。真实实现：
[pkg/binding](../../pkg/binding/binding.go)、[pkg/web](../../pkg/web/result.go)、[pkg/view](../../pkg/view/admin_page.go)。

## 控制器只有一个出口形状

```go
func (h *Handle) UpdateReason(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.ReasonFormReq](c)
	if err != nil {
		return nil, err // 绑定错已是 400 参数事实
	}
	res, err := h.svc.UpdateReason(c.Request().Context(), req.ToReq())
	if err != nil {
		return nil, err // facing.WithStatus 保留状态码
	}
	return c.Fragment(ReasonFormTemplate, res), nil
}
```

- 成功：`return web.Success(), nil`（等价于旧 `pageview.Success`）、`return c.View(tpl, data), nil`、`return c.Fragment(tpl, data), nil`、`return web.OK(data), nil`（JSON）。
- 失败：`return nil, err`。状态码与对外文案由错误事实决定，控制器不拼文案、不写状态码分支。
- 页面失败由装配期注入的 `FailScene` 渲染 Jet 错误模板；片段失败只进发起宿主声明的错误区；JSON 失败走 `response` 的 `{code,message,data}`。
- 路由注册处在**鉴权/CSRF/限流之前**声明协议：`.Page()` / `.Fragment()` / `.JSON()` / `.Stream()`，按 `Scene("<模块>")` 归组。不按 `HX-Request`、`Accept` 猜协议。

## 绑定只有三对入口

| 入口 | 协议 | 备注 |
|---|---|---|
| `binding.Query[T](c)` / `ParseQuery[T](c)` | 只读查询串 | 按 `listquery` tag 回填 `ListQuery` |
| `binding.Form[T](c)` / `ParseForm[T](c)` | 只读 body；urlencoded / multipart | 非表单编码直接报错；不合并 query |
| `binding.JSON[T](c)` / `ParseJSON[T](c)` | 只读 body；JSON | 空体/表单体统一报错 |
| `ginbinding.FormMultipart(...)` | 只接受 multipart | 文件上传唯一例外；需显式检查错误 |

- 大写入口（`Form`/`JSON`/`Query`）返回 `(*T, error)`，绑定失败已是 `facing.WithStatus(ErrInvalidParams, 400)`，直接 `return nil, err`。
- 小写入口（`Parse*`）同一套规则，供无法返回 `web.Result` 的调用点使用。
- 六个入口统一：设 `Cache-Control: no-store` → 执行 `ValidatePresence`（若实现）→ 绑定 → 执行 `Validate()`。Gin 不会自动调用任意 `Validate()`，这里替它做了。
- 不直接调 `ShouldBind*`：`ShouldBind` 按 Content-Type 自适应并把 query 并进表单；`ShouldBindJSON` 对空体静默得零值。
- 可选 map/查询串参数用字符串承接并在页面回落到默认分页，不因一个坏参数拒绝整页。

## DTO 校验

```go
type ReasonFormReq struct {
	ProjectID string `form:"projectId" binding:"required"`
	Code      string `form:"code" binding:"required"`
}

func (r *ReasonFormReq) Validate() error {
	return validate.Check(
		validate.RequireString(&r.ProjectID, inventoryenums.Err(inventoryenums.ErrProjectRequired)),
		validate.RequireString(&r.Code, inventoryenums.Err(inventoryenums.ErrReasonCodeInvalid)),
		validate.MaxRunes(&r.Code, 64, inventoryenums.Err(inventoryenums.ErrReasonCodeInvalid)),
	)
}
```

- 优先用 `pkg/validate.Check` + 字段指针组合子（`RequireString` / `MaxRunes` / `MinRunes` / `Between` / `Positive` / `OneOf` / `Each` / `When`）：字段改名编译期即报错、零反射、不造通用表单 Schema，且直接返回本模块 `facing` 错误事实。
- 必填、类型、格式、长度、范围放 dto；归属、状态、事务与锁归 service。
- 请求 DTO 不复用展示响应对象；操作人与授权范围由服务端提供，不开放客户端绑定。
- 同名 hidden + checkbox 受 Gin 首值绑定影响，未经验证不要用；明确 checkbox 未选、空数字与 0、缺失与清空的语义。

## 响应协议

| 场景 | 出口 |
|---|---|
| 后台整页 | `c.View(Tpl, data)` 或 `c.ViewStatus(status, Tpl, data)` |
| 局部/抽屉片段 | `c.Fragment(Tpl, data)` / `c.FragmentStatus(status, Tpl, data)` |
| 模板区块 | `c.Block(Tpl, "blockName", data)` |
| HTML 写成功 | `web.Success()` / `web.SuccessMessage(key, fallback, args...)` |
| HTML 写失败 | `return nil, err`（装配期注入 `FailScene`） |
| 数据消费者（外部 API / AI） | `web.OK(data)` / `response.Success*`，`{code,message,data}` + 真实状态码 |
| 独立文档/字节流 | `web.WriteStream(fn)` / `web.Bytes(contentType, body)`；已写 body 用 `response.ErrHandled` |

- 成功导航只由发起模板声明（`data-write-next` / `data-write-reload` / `data-write-close`）；后端不发 302 / `HX-Redirect` / `HX-Location` / `HX-Refresh`。取消链接与写动作端点由模板的 `route("<路由名>", …)` 生成，Go 不拼界面 URL。
- 失败 HTML 只进入声明的错误区，不替换已编辑表单，不丢文件、富文本、焦点与未保存行。
- 错误模板不携带登录页或整页壳；模板二次失败不递归、不泄漏内部原文。

## 页面装配期注入

`pkg/view` 的 `InstallOnRouter(router)` 一次性装配：`SetErrorHandler(FailScene)`、`SetSuccessHandler(...)`（成功提示组件 + no-store）、`SetViewPreparer(PrepareResult)`（语言、CSRF、授权菜单树）、`SetJSONResponder(...)`。模块不重复接线，控制器也不做取词。

## 写端点静态对账 `cmd/write-contracts`

```bash
go run ./cmd/write-contracts          # 生成 internal/templates/static/js/ui/write-contracts.json
go run ./cmd/write-contracts -check   # 只校验生成物与源码一致
bash scripts/check-write-fields.sh <模块>
```

- 生成物记录每个写端点的 DTO、handler、协议与真实编码（urlencoded / multipart / JSON）。
- 识别 `binding.Form/JSON/Query`、`ParseForm/ParseJSON/ParseQuery` 与 `web.Result` 出口的 handler。
- 字段门禁按真实 handler、显式 binder 与 `METHOD+PATH` 对账表单字段；未知协议、动态路径会明确报「未检查」，不保留豁免。

## 最小写端点模板

```go
const ReasonFormTemplate = "admin/inventory/components/reason_form.html"

func (h *Handle) UpdateReason(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.ReasonFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.UpdateReq()
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateReason(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(inventoryenums.MsgUpdateSuccess, "已保存"), nil
}
```

## 验收

```bash
go build ./...
go test ./internal/module/<mod>/inbound/http -run <Case>
go run ./cmd/write-contracts -check
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
go test ./public/test/architecture -run TestInternalErrorLeakGate
go test ./public/test/architecture -run 'TestLegacyWriteSurfaceGone|TestControllerPageHandleMerged|TestControllerNoInterfaceURL'
```
