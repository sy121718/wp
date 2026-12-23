---
name: binding-and-write-actions
description: 写 go_wp 后端写端点时使用：pkg/binding 三对入口、控制器 (web.Result, error) 出口、DTO 校验、成功/失败出口与 write-contracts 对账。
---

# 绑定与写动作

## 何时触发

- 新增/修改表单提交、JSON 写接口、文件上传或写端点的校验。
- 需要统一失败区、状态码或成功提示。
- `check-write-fields` / `write-contracts` 报字段不一致。

## 先读

- [AGENTS.md](../../../AGENTS.md)「响应协议」「写操作」。
- [docs/guide/http-and-writes.md](../../../docs/guide/http-and-writes.md)。
- `pkg/binding/binding.go`、`pkg/web/result.go`、`pkg/web/context.go`、`pkg/view/admin_page.go`、`pkg/view/failure.go`。

## 操作清单

1. 选择协议入口，绝不按 Content-Type 猜：

   | 场景 | 入口 |
   |---|---|
   | 查询串 | `binding.Query[T](c)`（需要显式错误处理时 `ParseQuery[T]`） |
   | 普通表单 | `binding.Form[T](c)` 或 `binding.ParseForm[T](c)` |
   | JSON | `binding.JSON[T](c)` 或 `binding.ParseJSON[T](c)` |
   | 文件上传 | `builtin.AllowUploadBody` + `c.ShouldBindWith(&req, ginbinding.FormMultipart)`（仅 multipart） |

2. 控制器统一出口形状（同一模块一个主 Handle，不再按页面/JSON 拆）：
   ```go
   func (h *Handle) UpdateReason(c *web.Ctx) (web.Result, error) {
       form, err := binding.Form[inventorydto.ReasonFormReq](c)
       if err != nil {
           return nil, err // 已是 400 参数事实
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
3. 路由注册处声明协议：`g.Scene("<模块>")` 后接 `.Page()` / `.Fragment()` / `.JSON()` / `.Stream()`；鉴权、CSRF、限流中间件照旧挂在注册链上。
4. DTO 只做基础校验（必填/类型/格式/长度/范围），优先用 `pkg/validate.Check` + 字段指针规则（`RequireString`/`MaxRunes`/`Between`/`OneOf`/`Each`）返回模块 `enums.Err(...)`；业务规则、归属、事务与锁归 service。
5. `ValidatePresence` 在绑定前检查「出现/清空」；`Validate` 在绑定后执行。六个绑定入口都自动执行两者，直调 `ShouldBind*` 才需要自己调（且不该直调）。
6. 出口：
   - 页面：`c.View(tpl, data)` / `c.ViewStatus(status, tpl, data)`；
   - 片段：`c.Fragment(tpl, data)` / `c.FragmentStatus(...)` / `c.Block(tpl, name, data)`（经 `PrepareFragment` 自动注入 `canAccess`、CSRF、CSP nonce 与资产版本，供抽屉片段与 `<x-widget>` 按需加载复用）；
   - 成功：`web.Success()` / `web.SuccessMessage(key, fallback, args...)`（交换目标由模板声明）；
   - 失败：`return nil, err`（装配期注入的 `FailScene` 出真实状态码 + Jet 错误模板）；
   - JSON 消费者：`web.OK(data)` 或 `pkg/response`；
   - 流式导出：列表导出统一复用 `pkg/utils/export`（支持 XLSX / CSV / JSON）并拆独立 `<subresource>_export_handle.go`，路由以 `.Stream()` 声明，写完流返回 `nil, response.ErrHandled`。
7. 成功导航/刷新/关闭只由发起模板声明（`data-write-next` / `data-write-reload` / `data-write-close`）；后端不发导航头。取消链接与写动作端点用模板 `route("<路由名>", …)` 生成，Go 不拼界面 URL。
8. 改完写端点后刷新静态契约：
   ```bash
   go run ./cmd/write-contracts
   ```

## 边界红线

- 不直接调 `ShouldBind*`；不新增按请求头猜协议的万能 binder。
- 不恢复 `pkg/view.OnScene` / `SceneAction` / `view.HTMLPage` / `view.HTMLFragment` / `mw.RouteGroup`——`public/test/architecture/write_surface_legacy_test.go` 会判红。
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
go test ./public/test/architecture -run 'TestLegacyWriteSurfaceGone|TestControllerPageHandleMerged|TestControllerNoInterfaceURL'
```
