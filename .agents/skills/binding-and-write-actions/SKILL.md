---
name: binding-and-write-actions
description: 编写 go_wp 后端读写端点：pkg/binding 协议入口、(web.Result, error) 出口、DTO 校验、流式导出与 write-contracts 对账。
---

# 绑定与写动作

## 先读

- [AGENTS.md](../../../AGENTS.md)「响应协议」「基础设施（pkg/binding）」。
- [docs/guide/http-and-writes.md](../../../docs/guide/http-and-writes.md)。
- `pkg/binding/binding.go`、`pkg/web/result.go`、`pkg/view/failure.go`。

## 核心规则

1. **按路由协议选唯一绑定入口（不按 Content-Type 猜、不直调 `ShouldBind*`）**：

   | 场景 | 入口 |
   |---|---|
   | 查询串 | `binding.Query[T](c)` / `binding.ParseQuery[T](c)` |
   | 表单（urlencoded/multipart） | `binding.Form[T](c)` / `binding.ParseForm[T](c)` |
   | JSON | `binding.JSON[T](c)` / `binding.ParseJSON[T](c)` |
   | 文件上传 | `builtin.AllowUploadBody` + `c.ShouldBindWith(&req, ginbinding.FormMultipart)` |

   六个 `binding.*` 入口均自动设置 `no-store` 并依次执行 `ValidatePresence` 与 `Validate`。
2. **控制器统一出口与协议链**：
   - 同一模块统一主 Handle，写动作返回 `(web.Result, error)`；路由链用 `g.Scene("<mod>")` 接 `.Page()` / `.Fragment()` / `.JSON()` / `.Stream()`。
   - DTO 只做基础校验（优先 `pkg/validate.Check` 返回 `enums.Err(...)`）；业务规则、归属、事务与锁归 service。操作人与授权范围由服务端注入，不开放客户端绑定。
3. **标准出口**：
   - 页面：`c.View(tpl, data)` / `c.ViewStatus(...)`；
   - 片段：`c.Fragment(tpl, data)` / `c.Block(tpl, name, data)`（自动经 `PrepareFragment` 注入 `canAccess`/CSRF/nonce/资产版本）；
   - 写成功：`web.Success()` / `web.SuccessMessage(key, fallback, args...)`（导航/刷新/关闭由模板 `data-write-*` 声明，后端不发跳转头）；
   - 失败：`return nil, err`（由 `FailScene` 出真实状态码 + Jet 错误模板，不泄漏内部原文）；
   - JSON：`web.OK(data)` 或 `pkg/response`；
   - 流式导出：复用 `pkg/utils/export`（XLSX/CSV/JSON），拆独立 `<subresource>_export_handle.go` 挂 `.Stream()`，写完返回 `nil, response.ErrHandled`。
4. **写契约同步**：改动写表单字段或接口后运行 `go run ./cmd/write-contracts`。

## 验收

```bash
go build ./internal/module/<mod>/...
go test ./internal/module/<mod>/inbound/http/...
go run ./cmd/write-contracts -check
bash scripts/check-write-attributes.sh && bash scripts/check-write-fields.sh <模块>
bash scripts/check-no-internal-error-leak.sh
```
