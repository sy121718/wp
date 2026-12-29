# M0 基线报告（B01）

- **任务书版本**：`go_wp-AI工作台任务书-v1.0.zip`（原基线 `b21a4291d`）
- **开工源码提交**：`e4ae0d828ed627ca59d01b8a5894bdb4fdf87209`（`main`）
- **工作区既有未提交文件（严禁改动或误暂存）**：
  - `.agents/skills/code-review/SKILL.md`
  - `.agents/skills/testing-and-arch-gates/SKILL.md`
  - `AGENTS.md`
  - `go.mod`
  - `internal/templates/src/js/rich-editor/table.ts`
  - `pkg/task/task_test.go`
  - `public/test/architecture/templates/media_admin_js_base_test.go`
  - `public/test/architecture/internal/`（未跟踪）
  - `public/test/architecture/suppression_test.go`（未跟踪）

## 1. 环境与工具链

| 工具 | 版本 | 备注 |
|---|---|---|
| Go | `go1.27.5 linux/amd64` | `go build ./...` 通过 |
| PostgreSQL | `18.6 (Homebrew)` | `/tmp:5432` 就绪；测试一律使用 `support.NewMigratedPGTestDB` 隔离模板库 |
| Node.js / npm | `v24.19.0` / `11.17.0` | 前端构建与 `tsgo` 类型检查可用 |
| Google Chrome | `158.0.8127.88` | `/usr/bin/google-chrome` 就绪，可做无头浏览器验收 |

## 2. 基线构建与检查结果

| 检查项 | 命令 | 结果 | 说明 |
|---|---|---|---|
| 全仓编译 | `go build ./...` | 通过 (`GO_BUILD=OK`) | 无编译错误 |
| AI OpenAPI 工具单测 | `go test ./internal/module/ai/service -run TestOpenAPI -v` | 通过 (0.429s) | 暴露 R07 基线缺陷：`noDryPayloadWriteCount == 1`（误标 `SupportsDryRun: true` 但未返回 `dryRun=true` 时仍调用了处理器） |
| i18n 词条种子检查 | `bash scripts/check-i18n-keys-seeded.sh` | 通过 | 未 seed key = 0；78 个语言文件通过 |
| 写请求属性检查 | `bash scripts/check-write-attributes.sh` | 通过 | 扫描 601 模板通过 |
| 权限缺口检查 | `bash scripts/check-permission-gaps.sh` | **既有环境阻塞** | 本机默认开发库 `127.0.0.1:5432/wp` 的 `sys_baseline` 水位为 `schema-ec832299`，当前代码要求 `schema-28b637e`；测试与验收须走隔离 PG 模板库或受控升级 |

## 3. 关键源码基线事实（复核结果）

1. **Open API v1 端点**：共 **55 条** `.OpenAPI(...)` 注册（与附件 03 `A01–A55` 一一对应），其中：
   - 3 个写接口缺少 `SupportsDryRun: true`：`A13` (`POST /api/v1/media/upload`)、`A14` (`PATCH /api/v1/media/{id}`)、`A53` (`POST /api/v1/themes/import`)；
   - `internal/module/ai/service/ai_openapi_tools.go` 尚未持有已注册 `[]web.APIRoute` 清单，写前拦截只做了路径黑名单，**缺少在 `dispatchInProcess` 前基于 `web.APIRoute.Meta.SupportsDryRun` 的硬拦截**。
2. **首页与悬浮球**：`internal/templates/admin/dashboard.html` 仍内嵌 `.dash-ai` 大问答卡，无「AI 工作台 / 经营概览」双标签与系统/个人默认落点偏好。
3. **持久任务与调度**：`ai` 模块目前只有 `ai_session` / `ai_event` / `ai_pending_action` / `ai_tool_call_log`，尚无统一任务主表、步骤租约、候选版本、单调事件流与未知结果核对台账；`seo` 存在 `seo_jobs` 独立执行器。
4. **知识库隔离**：`internal/module/knowledge/contract/knowledge_service.go` 中 `SearchReq` 仅含 `ProjectID`，缺少 `SiteID` 站点隔离。
5. **候选页面预览**：`internal/module/page/service/page_node_ops.go` 节点预演仅返回 `/workbench?projectId=...&pageId=...`，尚无落库前真实编译预览端点。
6. **核心测试目录**：`public/test/ai/feature/` 已有 12 个 feature 测试文件；全仓 HTTP 路由注册共 1107 行（去重后动作矩阵见 [01-action-matrix.csv](01-action-matrix.csv)，含 55 条基线 + 1002 条扩展后台动作）。
