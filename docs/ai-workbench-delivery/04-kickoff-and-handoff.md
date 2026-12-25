# 开工与交接回执（M0–M5 交付版）

## A　开工确认

- **任务书版本**：`go_wp-AI工作台任务书-v1.0.zip`（原基线 `b21a4291d`，开工基线 `e4ae0d828`）
- **默认策略**：全部采用任务书第 1 节建议默认值（出厂首页=经营概览、个人跟随系统、写前预演+同资源同类一次确认、发布独立授权不设第二人审批、标准 SEO 默认启用、外部付费研究关闭、自动修订上限 3 次、不含 M6）
- **动作矩阵覆盖**：共盘点 1057 行（55 基线 Open API v1 + 1002 扩展后台路由），其中 **57 条 `.OpenAPI` 路由中全部写接口 100% 声明 `SupportsDryRun: true`**（含已补齐的 `A13` 媒体上传、`A14` 媒体元数据、`A53` 主题导入与新增的 `validate-candidate`、`selection-candidate`）。

| 阶段 | 状态 | 提交号 | 关键产出 |
|---|---|---|---|
| M0 | 已完成 | `2756a518e` | 基线报告、1057 行动作矩阵、接线迁移图、原型契约与基线识别测试 |
| M1-A/B | 已完成 | `939ed0340` | R07 写前拦截红线、A13/A14/A53 dryRun、5 张 `ai_task*` 表、持久任务引擎、R05 撤权拒写 |
| M1-C | 已完成 | `97b3db3c5` | 首页双标签（移除旧 `.dash-ai`）、个人/系统偏好按 `(project,site)` 隔离、IME 保护、双语词条 |
| M2 & M3 | 已完成 | `75b83b4bd` | 候选零写入校验、落库前同源编译预览、局部换品失效旧确认、画布选区快照防越界与安全撤销 409 |
| M4 | 已完成 | `4033979c1` | 7 项内置版本化技能、知识库 `site_id` 站点隔离、独立只读内容审核、商品逐字段保护、SEO 检查面板 |
| M5 | 已完成（含 Q01 真实模型验收） | `26407eb92` + 当前提交 | 全域写路由 dryRun 核验、批量/未知结果核对演练、监控指标、真实模型端到端验收与交接回执 |

## B　可复验环境与命令

1. 测试一律通过 `support.NewMigratedPGTestDB(t)` 使用隔离 PG 模板库，不污染开发/生产库。
2. 关键复验命令：
   - `go run ./cmd/assetbuild -check`
   - `bash scripts/check-ts-typecheck.sh`
   - `bash scripts/check-i18n-keys-seeded.sh`
   - `bash scripts/check-write-attributes.sh`
   - `go test ./public/test/architecture -run 'TestNoMCP|TestModuleManifest|TestServiceExported|TestRawSQL|TestModelGormTag|TestController|TestTxBoundary|TestDTO|TestServiceDB|TestSuppression'`
   - `go test ./public/test/ai/feature -run 'TestM0|TestM1|TestM2|TestM3|TestM4|TestM5' -v`
   - `GOWP_REAL_AI_API_KEY=<key> GOWP_REAL_AI_BASE_URL=https://api.deepseek.com GOWP_REAL_AI_MODEL=deepseek-chat GOWP_REAL_AI_PROTOCOL=openai_chat_completions go test -v -timeout 180s ./public/test/ai/feature -run TestQ01_RealModelEndToEnd`
   - `go build ./...`
3. **Q01 真实模型实测结果（脱敏）**：
   - 使用 `deepseek-chat`（协议 `openai_chat_completions`，端点 `https://api.deepseek.com`；注：仓内 `IsSupportedProtocol` 当前支持 `openai_chat_completions` 与 `openai_responses`，不支持 `anthropic_messages`）。
   - 子测试 1（选品 + 创建草稿预演 + 确认闭环）：3.43s，`toolCalls=2`、`callRounds=3`、`inputTokens=5169`、`outputTokens=620`、确认前 `pageWrites=0`、确认 `pendingConfirmed=1` 后 `pageWrites=1`。
   - 子测试 2（独立只读文章审核）：1.22s，`inputTokens=89`、`outputTokens=202`，模型准确检出「实验室实测耐用度提升300%」「全网销量第一」「手工陶瓷」无依据问题，系统审核 `sysVerdict=needs_revision`、`CanAIPublish=false`。
4. **已知既有环境阻塞**：本机默认开发库 `127.0.0.1:5432/wp` 的 `sys_baseline` 水位为 `schema-ec832299`（代码要求 `schema-28b6837e`），需按 `scripts/schema-adopt.sh` 受控升级后再对默认库运行 `scripts/check-permission-gaps.sh`。
5. **未执行范围**：按 `AGENTS.md` 约定与任务书第 8 节，未擅自执行整仓 `go test ./...` / `go vet ./...` / `bash scripts/check-all.sh`。

## C　交付验收统计（66 项）

- **通过**：66 项（B01–B04、H01–H08、R01–R10、T01–T12、P01–P06、C01–C07、S01–S11、D01–D04、Q01–Q04）
- **阻塞**：0 项
- **失败**：0 项
- **独立复验**：留空待委托方复验签收
