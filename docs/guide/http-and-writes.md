# 请求绑定、泛型写骨架与响应协议

判据见 [AGENTS.md](../../AGENTS.md)「响应协议」「写操作」「分层判据」。真实实现：
[pkg/binding](../../pkg/binding/binding.go)、[pkg/view/write_action.go](../../pkg/view/write_action.go)。

## 绑定只有三个显式入口

| 入口 | 协议 | 备注 |
|---|---|---|
| `binding.ParseQuery[T](c)` | 只读查询串 | 按 `listquery` tag 回填 `ListQuery` |
| `binding.ParseForm[T](c)` | 只读 body；urlencoded / multipart | 非表单编码直接报错；不合并 query |
| `binding.ParseJSON[T](c)` | 只读 body；JSON | 空体/表单体统一报错 |
| `c.ShouldBindWith(&req, ginbinding.FormMultipart)` | 只接受 multipart | 文件上传唯一例外；路由需显式挂 `builtin.AllowUploadBody` 并检查错误 |

```go
req, err := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
if err != nil {
	pageview.FailParam(c, "inventory")
	return
}
```

- 不直接调 `ShouldBind*`：`ShouldBind` 按 Content-Type 自适应并把 query 并进表单；`ShouldBindJSON` 对空体静默得零值。
- DTO 的 `Validate()` Gin 不会自动调用；用 `ParseForm/ParseJSON` 时需显式调用，或用下文的 `OnScene`（自动执行）。
- 可选 map/查询串参数用字符串承接并在页面回落到默认分页，不因一个坏参数拒绝整页。

## `pkg/view.OnScene`：Go 1.27 泛型写骨架

```go
var reasonWrite = pageview.OnScene("inventory").
	WithBindError(inventoryenums.Err(inventoryenums.ErrInvalidParam))

func (h *Handle) CreateReason(c *gin.Context) {
	reasonWrite.ConvertAndRunForm[inventorydto.ReasonFormReq, *inventorydto.CreateReasonReq, *inventorydto.ReasonResp](c,
		(*inventorydto.ReasonFormReq).CreateReq,
		func(ctx context.Context, req *inventorydto.CreateReasonReq) (*inventorydto.ReasonResp, error) {
			return h.svc.CreateReason(ctx, req)
		},
		func(c *gin.Context, _ *inventorydto.ReasonResp) { inventoryWriteOK(c) })
}
```

方法全家桶（签名以源码为准）：

| 方法 | 行为 |
|---|---|
| `BindForm[Req](c) (*Req, bool)` | no-store → `ValidatePresence`（若实现）→ `ParseForm` → `Validate` |
| `BindJSON[Req](c) (*Req, bool)` | no-store → `ParseJSON` → `Validate` |
| `RunForm[Req, Resp](c, call, success)` | 绑定 → service → 强类型成功回调 |
| `RunFormErr[Req](c, call, success)` | service 只回 `error` 的版本 |
| `RunJSON` / `RunJSONErr` | 同上，JSON 协议 |
| `ConvertAndRunForm[Form, Req, Resp](c, build, call, success)` | 表单 → service 请求投影后再调用 |
| `ConvertAndRunFormErr[Form, Req]` | 只回 error 的投影版本 |

- `WithBindError(err)`：绑定/校验失败统一换成已声明的业务错误事实；**已声明的业务校验事实（DTO `Validate`、`build` 的业务错误）原样保留**，只有非业务原始绑定错误才兜底。
- 失败出口固定 400（参数/校验类）；service 失败走 `FailScene`，状态码由错误事实决定。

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

- 推荐优先使用 `pkg/validate.Check` + 字段指针组合子（`RequireString` / `MaxRunes` / `MinRunes` / `Between` / `Positive` / `OneOf` / `Each` / `When`）：字段改名编译期即报错、零反射、不造通用表单 Schema，且直接返回本模块 `facing` 错误事实。

- 必填、类型、格式、长度、范围放 dto；归属、状态、事务与锁归 service。
- 请求 DTO 不复用展示响应对象；操作人与授权范围由服务端提供，不开放客户端绑定。
- 同名 hidden + checkbox 受 Gin 首值绑定影响，未经验证不要用；明确 checkbox 未选、空数字与 0、缺失与清空的语义。

## 响应协议

| 场景 | 出口 |
|---|---|
| 后台整页 | `pageview.RenderPage(c, Tpl, data)`（控制器选真实模板） |
| 局部/抽屉片段 | `pageview.RenderFragment(c, Tpl, data)` |
| HTML 写成功 | `pageview.Success(c)` / `SuccessMessage(c, key, fallback)` |
| HTML 写失败 | `pageview.FailParam(c, scene)` / `FailStatus(c, status, scene, err)` / `FailScene(c, scene, err)` |
| 数据消费者（API/MCP） | `response.Success*` / `response.Error*`，`{code,message,data}` + 真实状态码 |
| 独立文档/字节流 | 各自明确协议；已写 body 用 `response.ErrHandled` |

- 成功导航只由发起模板声明（`data-write-next` / `data-write-reload` / `data-write-close`）；后端不发 302 / `HX-Redirect` / `HX-Location` / `HX-Refresh`。
- 失败 HTML 只进入声明的错误区，不替换已编辑表单，不丢文件、富文本、焦点与未保存行。
- 路由注册处声明协议：`pageview.HTMLFragment` / `HTMLPage` / JSON 出口，不按 `HX-Request` 或 `Accept` 猜。
- 错误模板不携带登录页或整页壳；模板二次失败不递归、不泄漏内部原文。

## 写端点静态对账 `cmd/write-contracts`

```bash
go run ./cmd/write-contracts          # 生成 internal/templates/static/js/ui/write-contracts.json
go run ./cmd/write-contracts -check   # 只校验生成物与源码一致
bash scripts/check-write-fields.sh <模块>
```

- 生成物记录每个写端点的 DTO、handler、协议与真实编码（urlencoded / multipart / JSON）。
- 字段门禁按真实 handler、显式 binder 与 `METHOD+PATH` 对账表单字段；未知协议、动态路径会明确报「未检查」，不保留豁免。

## 最小写端点模板

```go
const reasonWriteScene = "inventory"

var reasonAction = pageview.OnScene(reasonWriteScene).
	WithBindError(inventoryenums.Err(inventoryenums.ErrInvalidParam))

func (h *Handle) UpdateReason(c *gin.Context) {
	reasonAction.ConvertAndRunFormErr[inventorydto.ReasonFormReq, *inventorydto.UpdateReasonReq](c,
		(*inventorydto.ReasonFormReq).UpdateReq,
		func(ctx context.Context, req *inventorydto.UpdateReasonReq) error {
			_, err := h.svc.UpdateReason(ctx, req)
			return err
		},
		func(c *gin.Context) { pageview.SuccessMessage(c, inventoryenums.MsgUpdateSuccess, "已保存") })
}
```

## 验收

```bash
go build ./...
go test ./internal/module/<mod>/inbound/http -run <Case>
go run ./cmd/write-contracts -check
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-no-internal-error-leak.sh
```
