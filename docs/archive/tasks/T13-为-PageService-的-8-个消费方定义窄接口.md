# T13 · 为 PageService 的 8 个消费方定义窄接口

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：无
- **并行性**：可按消费方并行

## 背景与证据

`page.PageService` 有 48 个方法，直接调用它的有 8 个模块，每个只用了其中 1–7 个（精确统计）：

| 消费方 | 用到的方法 |
|---|---|
| project | `AttachThemeToUnassigned`、`MarkStaleForI18n`、`MarkStaleForTheme`、`RebuildStale`、`RefreshStructureForTheme`、`RefreshThemeForTheme`、`ReskinProjectForTheme`（7） |
| content | `Create`、`ListArticleCopies`、`ListStalePages`（3） |
| workbench | `CompilePreview`、`Detail`、`ProjectOfPage`（3） |
| block | `CountBlockReference`、`ListBlockSourceRefs`、`ListStalePages`（3） |
| navigation | `Detail`、`ListPageTitles`（2） |
| contenttemplate | `FindPagesByDependency`、`ListDrafts`（2） |
| product | `ListDrafts`（1） |
| build | `RunPageBuildJob`（1） |

它们都拿着完整的 `PageService`，所以 page 的每个新方法都会让 8 个消费方的 mock/fake 一起变。

## 做什么

1. 对每个消费方，在**消费方自己的 contract 或 port 文件**里声明只含所需方法的窄接口（例如 product：`type DraftPageLister interface{ ListDrafts(...) }`），`page` service 隐式满足。
2. 把消费方 service 的字段/构造参数类型改成窄接口；`routes.go` 传参处不用改（`pageSvc` 仍然满足）。
3. 消费方的单测里 fake 只需实现窄接口，顺手删掉不再需要的 fake 方法。
4. 先做只用 1–3 个方法的（product、build、navigation、contenttemplate、workbench、block、content），最后做 project（7 个，评估是否值得拆成两个接口：主题刷新、i18n 标记）。

## 涉及文件

- 各消费方 `contract/*.go` 或 `service/*.go` 的端口声明；对应测试

## 验收（全部满足才算完成）

- 重跑 `tools/audit-ifaceusage`：`page.PageService` 的直接消费方降为 **0–1**（只允许 `workbench` 这类确实需要大部分能力的聚合方保留，需写理由）。
- `go build ./... && go test ./internal/module/{project,content,workbench,block,navigation,contenttemplate,product,build}/...` 通过。

---
通用要求见 [README.md](README.md)。
