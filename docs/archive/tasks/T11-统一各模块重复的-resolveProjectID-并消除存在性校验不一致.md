# T11 · 统一各模块重复的 resolveProjectID，并消除存在性校验不一致

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：无
- **并行性**：可与 T10 并行；T12 基于本任务推进
- **决策状态**：✅ 已确认（显式传入 `projectID` 时统一校验工程存在，不存在一律返回 404）

## 背景与证据

6 个模块各自实现了 `resolveProjectID(ctx, explicit)`，逻辑几乎一样，但**行为不一致**：

| 模块 | 位置 | 显式给出 projectID 时 | 没给时 | 错误 key |
|---|---|---|---|---|
| purchase | `purchase/service/service.go:45` | 原样返回，**不校验存在** | 恰好 1 个工程才用，否则报错 | `ErrInvalidParam` |
| inventory | `inventory/service/inventory_service.go:66` | 同上 | 同上 | `ErrInvalidParam` |
| product | `product/service/product_shared.go:35` | 同上（连 trim 都没有） | 同上 | `ErrInvalidParam` |
| masterdata | `masterdata/service/masterdata_service.go:88` | trim 后原样返回，不校验 | 同上 | `ErrProjectRequired` |
| contenttemplate | `contenttemplate/service/contenttemplate_service.go:157` | **校验存在**（`Exists`），不存在报 `ErrProjectNotFound` | 同上 | `ErrProjectRequired` |
| presentation | `presentation/service/presentation_render.go:349` | **校验存在** | 同上 | `ErrProjectRequired` |

即：前四个模块接受一个不存在的 `projectID`（后续查询得到空结果或外键/RLS 错误），后两个明确报 404。

## 做什么

1. 在 `project/contract` 定义统一的窄接口与方法：
   `ResolveProjectID(ctx context.Context, explicit string) (string, error)` ——
   - 显式给出（trim 后非空）时：调用 `Exists` 校验存在；不存在返回 404 错误事实（`projectenums.ErrProjectNotFound`）。
   - 未给出（trim 后为空）时：仅当工程总数恰好为 1 时返回该工程 ID；为 0 或 >1 时返回 400/422 错误事实（`projectenums.ErrProjectRequired`）。
2. 在 `project/service` 实现该方法，补单元测试覆盖全部四种情况（显式存在、显式不存在、未给且恰好一个、未给且多个/零个）。
3. 6 个模块删除各自的 `resolveProjectID`，统一调用契约方法；若某个模块现有测试断言本模块特定错误 key，可用 `facing.StatusOf` 或 `errors.Is` 做受控映射，**不要**在调用点拼文案。
4. 先做 `purchase`、`inventory`、`masterdata`、`product` 四个，再做 `contenttemplate`、`presentation`。每个模块一个提交。

## 涉及文件

- `internal/module/project/contract/project_service.go`、`internal/module/project/service/*`、`internal/module/project/enums/*`
- 上表 6 个文件及各自模块的测试

## 验收（全部满足才算完成）

- `grep -rn "func (s \*Service) resolveProjectID" internal/module` 结果为空（0 处）。
- `go test ./internal/module/{purchase,inventory,masterdata,product,contenttemplate,presentation,project}/... ./public/test/{purchase,inventory,masterdata,product,contenttemplate,presentation}/...` 全部通过。
- 新增的 `ResolveProjectID` 四种情况单测通过。

## 注意

- 前四个模块收紧校验后，若旧测试里随手传了未入库的假 `projectID`（如 `"proj-1"`），需要在测试夹具里先创建真实工程或 stub `Exists` 返回 `true`，不要回退生产校验。

---
通用要求见 [README.md](README.md)。
