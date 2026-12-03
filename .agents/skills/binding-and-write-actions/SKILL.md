---
name: binding-and-write-actions
description: 写 go_wp 后端写端点时使用：pkg/binding 三入口、pkg/view.OnScene 泛型写骨架、DTO 校验、成功/失败出口与 write-contracts 对账。
---

# 绑定与写动作

## 何时触发

- 新增/修改表单提交、JSON 写接口、文件上传或写端点的校验。
- 需要统一失败区、状态码或成功提示。
- `check-write-fields` / `write-contracts` 报字段不一致。

## 先读

- [AGENTS.md](../../../AGENTS.md)「响应协议」「写操作」。
- [docs/guide/http-and-writes.md](../../../docs/guide/http-and-writes.md)。
- `pkg/binding/binding.go`、`pkg/view/write_action.go`、`pkg/view/success.go`、`pkg/view/failure.go`。

## 操作清单

1. 选择协议入口，绝不按 Content-Type 猜：

   | 场景 | 入口 |
   |---|---|
   | 查询串 | `binding.ParseQuery[T](c)` |
   | 普通表单 | `pkg/view.OnScene(scene).BindForm[T]` 或 `binding.ParseForm[T]` |
   | JSON | `OnScene(scene).BindJSON[T]` 或 `binding.ParseJSON[T]` |
   | 文件上传 | `builtin.AllowUploadBody` + `c.ShouldBindWith(&req, ginbinding.FormMultipart)`（仅 multipart） |

2. 写端点优先用 `OnScene` 泛型骨架：
   ```go
   var action = pageview.OnScene("inventory").
       WithBindError(inventoryenums.Err(inventoryenums.ErrInvalidParam))

   action.ConvertAndRunFormErr[inventorydto.ReasonFormReq, *inventorydto.UpdateReasonReq](c,
       (*inventorydto.ReasonFormReq).UpdateReq,
       func(ctx context.Context, req *inventorydto.UpdateReasonReq) error {
           _, err := h.svc.UpdateReason(ctx, req)
           return err
       },
       func(c *gin.Context) { pageview.SuccessMessage(c, inventoryenums.MsgUpdateSuccess, "已保存") })
   ```
3. DTO 只做基础校验（必填/类型/格式/长度/范围），优先用 `pkg/validate.Check` + 字段指针规则（`RequireString`/`MaxRunes`/`Between`/`OneOf`/`Each`）返回模块 `enums.Err(...)`；业务规则、归属、事务与锁归 service。
4. `ValidatePresence` 在绑定前检查「出现/清空」；`Validate` 在绑定后执行。直调 `ParseForm/ParseJSON` 时必须显式调用 `Validate`。
5. 失败保持业务事实：`failBinding` 只把**非业务原始错误**换成 `WithBindError` 事实；DTO 自己的业务错误原样保留。
6. 出口：
   - 页面：`pageview.RenderPage` / `RenderFragment`；
   - 成功：`Success` / `SuccessMessage`（响应 HTML 片段，交换目标由模板声明）；
   - 失败：`FailParam` / `FailStatus` / `FailScene`（真实状态码 + Jet 错误模板）；
   - JSON 消费者：`pkg/response`。
7. 成功导航/刷新/关闭只由发起模板声明（`data-write-next` / `data-write-reload` / `data-write-close`）；后端不发导航头。
8. 改完写端点后刷新静态契约：
   ```bash
   go run ./cmd/write-contracts
   ```

## 边界红线

- 不直接调 `ShouldBind*`；不新增按请求头猜协议的万能 binder。
- 操作人与授权范围由服务端提供，不开放客户端绑定；ID 保持字符串。
- 错误不泄漏内部原文；模板二次失败不递归、不改写已写出的流。

## 验收

```bash
go build ./...
go test ./internal/module/<mod>/inbound/http -run <Case>
go run ./cmd/write-contracts -check
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-write-fields.sh <模块>
bash scripts/check-no-internal-error-leak.sh
```
