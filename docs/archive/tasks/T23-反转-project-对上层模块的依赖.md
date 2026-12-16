# T23 · 反转 project 对上层模块的依赖

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批3
- **前置依赖**：T12（让 project 的消费方先变窄）
- **并行性**：否

## 背景与证据

`project` 是被依赖最多的基础模块（20 个消费方），但它自己依赖上层模块：
```go
// internal/module/project/service/project.go
type ProjectLinkDeps struct {
    StructureTemplates projectcontract.StructureTemplateOptionsPort            // 由 contenttemplate 提供
    TemplateExistence  contenttemplatecontract.TemplateExistenceTxReader
    LocaleRetire       projectcontract.LocaleRetirePort                         // 由 page 提供
}
```
实测 service 层 `project → contenttemplate`，且 `contenttemplate → project` 也成立（直接双向依赖）；`project` 还直接调用 `page` 的 7 个方法（`MarkStaleForTheme`、`RebuildStale`、`RefreshThemeForTheme`、`ReskinProjectForTheme` 等）。
基础模块依赖上层，是 service 层 13 个模块环的主要成因之一。

## 做什么

1. 盘点 `project` 对 `contenttemplate`、`page` 的全部调用（`tools/audit-ifaceusage` 的输出里 `page.PageService ← project` 与 `contenttemplate` 相关行）。
2. 方向反转：`project` 只定义**回调端口/注册表**（例如 `RegisterThemeChangedHandler`、`RegisterDeleteGuard`），`page` 与 `contenttemplate` 在**自己的构造/Link 里向 project 注册**（它们本来就依赖 project，方向顺理成章）。
3. `project` 的 service 不再 import `page`/`contenttemplate` 的 contract。
4. 注册发生在 `Link` 阶段，不引入全局状态/`init()`。

## 涉及文件

- `internal/module/project/service/*`、`project/contract/*`、`page/service/*`、`contenttemplate/service/*`、`internal/routers/routes.go`

## 验收（全部满足才算完成）

- 审计脚本里 `project` 在 service 层的 `fan_out` 降为 0（`edges_by_source_layer`/`mutual_pairs.service` 不再含 `contenttemplate↔project`）。
- `go test ./internal/module/{project,page,contenttemplate}/... ./public/test/{project,page,contenttemplate}/...` 通过；主题切换/工程删除行为不变。

## 注意

- 工程删除、主题切换会触发全站重建，务必有回归测试覆盖「切换主题后页面被标记待重建」。

---
通用要求见 [README.md](README.md)。
