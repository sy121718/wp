# 通宵无人值守执行进度（T48–T57）

- 执行环境：分支 `fix/t41-gates`，Go 1.27.4，本地 PG 127.0.0.1:5432 可连
- 既有未提交改动保护名单：`/tmp/overnight-preexisting.txt`（64 项，全程未触碰）
- T46 / T47 已在此前提交（T46 补修 `cdc887a5e`，T47 `bc6c1c3b8` 等）

| 阶段 | 状态 | Commit | 验收与备注 |
|---|---|---|---|
| T53-C | DONE | 见本次提交 | 只读诊断页 `/admin/system/diagnostics`：`internal/module/sysconfig` 增 `DiagnosticsPage`（`pageview.RenderPage` → `admin/system/diagnostics.html`，无表单、无写操作），指标来源走 `outbound/runstat`（DB 池、Cache、Queue、Task Runner；未接线一律 `not_enabled`，不报 500），组合根 `install_foundation.go` 只接 `database.GetDB` 与 `queue.Stats`，进程内 LocalCache/共享 Runner 暂无全局实例故保持降级。权限登记：`sys_permission` `system:diagnostics` + `sys_casbin_rule` role=1 `GET /admin/system/diagnostics`；i18n 5 条 key seed 进 `public/lang/{zh-CN,en-US}/sysconfig.json`。TraceID：SQL 慢查询改用 `logger.SceneCtx`（带 request_id），`task.Runner` 新增「异步链路保留 request_id」测试（`WithoutCancel` 保值），httpclient 出站透传沿用 T51-A。测试：`runstat` 4 用例（全未接线降级、Cache/Runner 接线、Queue 未初始化不调用 Stats、DB 取错误降级）、诊断页渲染 2 用例（分组/徽标/未启用/空态）、feature `TestDiagnosticsPageAuthz`（匿名 401、无策略普通管理员 403 且不渲染页面、超管 200 且含 Runtime/Database/Cache 分组与「未启用」）、`pkg/task` request_id 用例；`go build ./...`、`go vet ./...`、`public/test/architecture/...`（58.5s）绿。**环境事实**：`bash scripts/check-permission-gaps.sh` 在本地 `wp` 库红（`relation "sys_i18n_seed_state" does not exist`，该库 175 张表为旧迁移链产物、未按 `public/schema` 重建），与本批改动无关，未擅自迁移用户开发库。 |
| T53-B | DONE | 见本次提交 | `go test -race -count=1 ./cmd/wp/` 绿（13 用例：工具命令参数原样委托（`go run ./cmd/<tool>`）、serve 透传 `-config`、`build:contracts` 两步顺序执行且首步失败即停、未知命令退出码 2 且不执行子进程、帮助列出全部命令、`make:job` 生成 `TaskXxx`/Payload/handler/Register 骨架并拒绝覆盖、`make:event` 生成事件类型 + OnSync/OnDurable 接线、未知模块拒绝、模块名与导出名校验、snake/kebab 转换、doctor 全绿分支、端口占用 warn、redis 关闭降级 not_enabled、缺配置回落默认探测、go 指令解析）；`go run ./cmd/wp doctor` 实跑通过（8 项全绿：runtime/config/postgres 可达/redis 可达/schema 摘要+198 表文件/lang 摘要+37 分组/storage 可写/port 空闲）。`cmd/wp` 只做委托与本地命令（doctor、make:job、make:event），**未改动**任何既有 `cmd/*` 与 `scripts/check-*.sh`。 |
| T53-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/testkit/` 绿（5 用例：两 Harness 缓存/队列/时钟/存储互不可见、200 轮并发压测计数不翻倍、HTTP 断言链（查询参数/请求头/JSON 解码/状态码/正文包含）、未挂 handler 不启服务、`synctest` 虚拟时钟 1h 睡眠瞬间完成 + `Eventually`）；`go test -count=1 ./public/test/testkit/feature/` 绿（2 用例：`NewTestkitHarness` 的当前库为 `t_` 前缀一次性克隆、模板库名（`wp_test_tpl_<digest>_<lang>`）存在且可查、模板库已载入本仓 schema、两个并行夹具互相看不到对方的行）；`go build ./...`、`go vet ./...`、`public/test/architecture/...`（58.5s）绿。新增 `pkg/testkit`（harness/http/synctest）：实例级 `clock.Fake` + `queueprovider.MemoryProvider` + `cache.LocalCache` + `storage.NewMemory()`，**未使用**包级 `cache.UseMemory`；门禁 `testkit_boundary_test.go` 双向守死（生产代码禁 import、testkit 禁反向依赖 internal/public/test）；`allowedPkgDirs` 登记 `testkit`。 |
| T48-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/queue/... ./public/schema/...` 绿；`go build ./...`、`go vet ./...`、`public/test/architecture/...` 绿。新增 `sys_jobs` 表（空库 `schema.Apply` 已由测试库验证）；**已有库需跑 `bash scripts/schema-adopt.sh --db <库>` 核验后 `--apply` 登记水位**。首期只提供 `Stats(ctx)` 与 `RetryDiscarded(ctx,id)`，不做大盘 UI。 |
| T48-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/schedule/...` 绿（Cron 纯单测 8 项 + 调度器 11 项：假时钟多轮、时区边界、SkipMisfire 不补跑、RunOnceIfMissed 只补一次、panic 恢复、跨实例 advisory lock 拦截、Stop 等待在途、PruneRuns、运行记录字段、失败不阻断）。新增 `sys_schedule_runs` 表；`presentation_owner_test.go` 的 `allowedPkgDirs` 登记 `schedule`（任务书点名的新 pkg 基础设施）。**已有库同样需 `schema-adopt.sh --apply`**。 |
| T52-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/storage/` 绿（7 组契约：memory/local 双驱动跑同一契约（Put/Get/Exists/Stat/Delete/覆盖写/幂等删除/非法 key/大小不符）、符号链接指向根外读/写/删拒绝且外部目录无残留、路径穿越与绝对路径拒绝、能力声明（local 签名 URL `ErrUnsupported`、memory 可开关）、ValidateKey 规范化与 `..` 显式拒绝、多磁盘管理器、并发无竞态）。local 用 `os.OpenRoot`（内核级根约束）+ 落盘前 `EvalSymlinks` 复核双保险；**未复用 pkg/safepath**（按任务书纠正），现有 upload 驱动为 local/qiniu，未虚构 S3/OSS。 |
| T52-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/feature/ ./public/schema/` 绿（8 用例：project_user=false 覆盖 project/global=true 且不影响他人、跨工程隔离、0%/100%/无记录边界、同身份跨 Manager 实例分桶稳定（等价进程重启）、MemoryManager 同语义、载荷读写、非法作用域/百分比拒绝、并发无竞态）。表 `public/schema/tables/sys_features.sql`，唯一键 `(name,scope_type,project_id,user_id)`，check 约束作用域与 0..100。缓存用 `cache.LocalCache[string,Record]`（TTL+Stale 各 30s，Set 后 Clear）。 |
| T51-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/workflow/ ./public/schema/` 绿（10 用例：completed 步骤重放不重复执行、**崩溃窗口注入**（crashHook panic 于副作用成功/记录未落库之间）重放拿到同一 IdempotencyKey 且副作用仅 1 次、Signal 先到直接消费、重复 dedupe_key 只生效一次、Signal 与超时竞争仅一方胜出（双向验证）、并发领取仅一方执行、旧 epoch 写回被拒（`ErrLeaseLost`）、失败步骤记 attempts+last_error 并置 failed、Sleep 重启不顺延 wake_at 且 Tick 到期完成、未注册定义拒绝、Tick 判超时）。表：`sys_workflows` / `sys_workflow_steps`（uq workflow_id+step_key，FK CASCADE）/ `sys_workflow_signals`（uq workflow_id+dedupe_key）。`scripts/schema-adopt.sh --db wp_test` 核验结论：**wp_test 混入其他项目 8 张表，不是本仓结构产物库，不能接入**（测试走独立模板库，schema.Digest 变化后自动重建，已绿）。 |
| T51-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/httpclient/` 绿（14 用例：环回/私网/云元数据拦截、DNS 重绑定（替换 `ssrf.LookupIP` 返回私网）直拨拒绝、重定向逐跳校验与跳数上限、响应体超限 `ErrBodyTooLarge`、429 遵守 `Retry-After`、5xx 指数退避、非幂等 POST 默认不重试、`WithRetryable` 后可重试、熔断 open/half-open/恢复、Fake 桩路由与请求记录、`X-Request-ID` 透传、并发无竞态）。`Proxy: nil`、`DialContext` 先解析后直拨已校验 IP。 |
| T50 | DONE | 见本次提交 | `go test -race -count=1 ./pkg/realtime/...` 绿（22 用例：跨工程隔离、HTML 片段帧、缓冲溢出 resync/断连、KickUser 与 RevokeChannel 精确踢线、鉴权闸门与私密频道默认拒绝、Presence 成员去重、MemoryBroker 与 **miniredis 真实 Pub/Sub** 防回环互通、Close 无 goroutine 残留、非法身份/频道拒绝、SSE 头/heartbeat/断连退订/401/403、WS 订阅推送/跨源握手拒绝/白名单放行/kick 断连/订阅上限/退订/401）。新增依赖 `github.com/coder/websocket v1.8.15`（任务书按需许可，go.mod 其余零变动）。**浏览器实测（HTMX 4 SSE）留到晨间手动确认**：Go 层已用真实 HTTP/WS 客户端验证帧格式。 |
| T49-B | DONE | 见本次提交 | `go test -race -count=1 ./pkg/notify/` 绿（12 用例：邮件成功+webhook 失败精确记账、RetryFailed 只重发失败通道且沿用同一 NotificationID、确定性通知号、邮件桥接 pkg/mailer 并带 `X-Notification-Id` 头、缺收件人只影响邮件通道、webhook HMAC 签名与非 2xx 失败、站内信按 ID 幂等、通道 panic 隔离、无通道安全、并发发送无竞态、注入时钟）。`Notify` 只定义 `InboxStore` 接口，不建后台页面。 |
| T49-A | DONE | 见本次提交 | `go test -race -count=1 ./pkg/event/` 绿（10 用例：同步失败回滚业务写入、回滚时 async/durable 均不执行不落表、async 失败与 panic 不改写业务结果、持久事件「提交后未消费即重启」由新 worker 消费且落 completed、无事务持久档报 `ErrDurableOutsideTx`、并发注册派发、FakeBus 记录、默认任务名派生）。新增 `queue.UseProvider` 显式注入；`DispatchTx` 复用 `tx.Statement.Context` 以保住 COMMIT 挂点（直接调 `Dispatch` 传裸 ctx 会让档 2 退化为立即异步）。 |

## 追加任务（用户 m00458，放在全部 T48–T57 之后再执行）
按 `docs/frontend-modernization-taskbook.md` 完成前端现代化 M1–M10（批 1 M1–M4 → 批 2 M5–M7 → 批 3 M8–M10），批内不询问、全部改完统一验收：`go run ./cmd/assetbuild && go run ./cmd/assetbuild -check`、`go build ./... && go vet ./...`、定向测试（builder/view/pipeline/workbench/media）、`bash scripts/check-all.sh`、浏览器实测（IME 组字回车、Skip Link 与 dialog/右键菜单焦点流、prefers-reduced-motion、animation-timeline 不支持时的降级）。红线：不替换 select.ts 为 appearance: base-select、不删 dialog 遮罩关闭兜底、不无降级使用 sibling-index()/CSS Anchor Positioning。任务书可按重构后的现状适当调整。
| T52-C | DONE | 43f45244a | `pkg/openapi` 契约生成器；7 用例 / build / vet / architecture 绿 |

| T54-A1 | DONE | `b46af55f4` | 内化 Jet v6.3.3 至 pkg/view/engine（20 核心 .go + 测试 + testData + jettest/utils/loaders），全仓 75 处 import 换成本仓包，go.mod 移除外部依赖；上游测试/pkg/view/internal/templates/viewtest/architecture 全绿 |
| T54-A2 | DONE | `200221101` | 引擎现代演化：ExecuteContext/RequestContext、结构化 TemplateError、iter.Seq 支持、dump 仅开发模式、LocalCache 适配、Diagnose/SourceSnippet、ioutil 与 interface{} 清理；渲染缓冲池化（2929→2766 ns/op，22→19 allocs） |
| T54-A3 | PARTIAL | `6b4f0d9b8` | 块直出 ExecuteBlockContext/ExecuteBlocksContext、once/push/stack/attrs、cmd/jetcheck（语法+引用+短标签）；未实施 `??`/`?.` 与 DTO 字段对齐；jetcheck 报出 7 处既有 statusLabel 未注册缺陷 |
| T57-A | DONE | `4ccfa95f2` | 倒排无锁快照 + Translator 值对象（8.8 ns/op, 0 alloc）+ 确定性回退链 + 单趟占位符（防二次替换）+ Plural |
| T57-B | DONE | `1fc9c4347` `6c5502fe3` | ctx 直通（WithTranslator + Render 走 ExecuteContext）+ jetcheck 词条缺词/占位符对账 + 内容译文读缓存（正缓存 5min / 缺失标记 60s，写路径经 `task.AfterCommit` 精确失效）。**待实施**：批量翻译工作台切 `data-write-rows`（该技术在仓内不存在，属 T54-B 未落地）、AI 批量补齐走 PG 队列 + SSE（l10n 模块无队列接线，属新功能）；`PurgeEntity`/`PurgeSlotPrefix` 不做精确失效（TTL 收敛） |
| T54-B | PARTIAL | `bf973305d` `de6cf6a41` `43c4db716` `e7917366c` | 已落地：声明式微控件 4 个（toggle-target / check-count / copy / dirty-guard）、插槽部件 3 个（cardShell / tabsShell / modalShell，均 import+yield 成对块）、SSE 实时区控件 sse-zone（文本/HTML 写入、进度帧、可见性生命周期）、9 组 JS 行为用例（check-js-controls 49 文件 / 285 用例全绿）。未落地：wp-htmx 协议层收口（write-base 与 htmx-bridge 合并、导航边界统一）与 /admin/dev/ui-kit 陈列页——两者分别需要重写 1000+ 行基座与新增受权路由，风险与预算不适合无人值守时做 |
| T55-A/B/C | NOT_STARTED | — | 组件瘦身、构建器并行缓存与画布热更新未实施 |
| T56-S0 | DONE | `a99732503` | `pkg/web` 标准库底座：段级路由（`{name}` 捕获）+ Group 前缀与中间件继承 + 404/405（含 Allow 头）+ path.Clean 保留尾斜杠；Protocol 四档（注册处声明）；Result/View/Block/OK/Created/NoContent/WriteStream/Err；Err 按协议分流且 HTML 协议只给 `data-error` 局部片段；statusWriter 的 Unwrap 让 ResponseController 的 Flush 穿透；binding 三入口（Form 拒非表单编码、JSON 拒空体、Query 只读查询串）。11 用例 -race 全绿；新增门禁 pkg/web 禁 gin 与禁 internal。 |
| T56-S1..S3 | NOT_STARTED | — | 原子切换全仓路由（pkg/binding、pkg/view、middleware、routers、cmd、public/test 共数百文件）与移除 Gin 依赖未实施：这是单个提交内无法分段验证的原子改造，无人值守夜间不宜启动 |

## 晨间收尾（用户拍板项处理）

| 事项 | 处理 | 结果 |
|---|---|---|
| 两条既有红同步 | `d7c13d44f` 词条门禁用例改走 public/lang 词库；工作台画布元数据断言补 `metaWant["lang"]=工程默认语种` | 均转绿 |
| wp_test 混入 8 张外部表 | 决定不清理：本仓测试已全部走独立模板库（`wp_test_tpl_<schema 摘要>`），清理会破坏其它项目的表 | 记录在案 |
| wp 开发库迁移 | 核验结论：`wp` 是旧迁移链产物且混入 `sys_translation`（数据已备份 `/tmp/wp-sys_translation-backup.sql`），`schema-adopt` 判定不可接入；改为新建 `wp_dev`（`GOWP_DATABASE_DBNAME=wp_dev go run ./cmd -migrate-only`），`check-permission-gaps.sh` 指向它后 901 路由/367 受保护/449 策略全绿 | `wp` 保留只读，本地开发用 `wp_dev` |
| 外部 58 个文件（gofmt 遗留） | `3bedbfbcd` 提交，无行为变化 | 工作区回到保护名单状态 |
| T54-B / T55 / T56 | 按用户指示排期放最后 | 未执行 |

终态：`bash scripts/check-all.sh` 41/41 全绿；`go build ./...`、`go test ./public/test/architecture/...` 绿。

## 第二轮补充（用户 m02208 要求继续推进）

| 阶段 | 状态 | Commit | 说明 |
|---|---|---|---|
| T54-B 第 1 步 | DONE | `bf973305d` | 四个声明式微控件 + globals.d.ts 类型面 + ui_scripts 登记 + TestUIMicroControlsLoaded |
| T54-B 第 2 步 | DONE | `de6cf6a41` | cardShell / tabsShell / modalShell 一体化插槽部件 + shell_parts_test.go |
| T54-B 补强 | DONE | `43c4db716` | 微控件行为测试 8 用例（vm 沙箱跑真实产物） |
| T54-B 第 3 步 | DONE | `e7917366c` | sse-zone 实时区控件 + 6 用例；与 pkg/realtime 的 SSE 帧契约对齐 |
| T56-S0 | DONE | `a99732503` | pkg/web 底座 + 11 用例 + 禁 gin 架构门禁 |

| T54-B 收尾修复 | DONE | `f033910c4` | check-all 第二轮红的两项：TS 严格类型（WBUI union 收窄、init 形参 ParentNode、beforeunload 去 returnValue、WBUIGlobalHost 补 confirm 声明）与 modal_shell 词条 key 改用已 seed 的 wbActionClose |

## 第三轮（T58：Jet 引擎补完与可重构存量复盘）

| 阶段 | 状态 | Commit | 说明 |
|---|---|---|---|
| T58-A | DONE | `2818d1098` | `?.` 覆盖其后下标：`ChainNode.SafeRoot` + `IndexExprNode.Safe`，`isSafeChainRoot` 把安全语义粘到后续下标与普通字段跳（覆盖 ChainNode / IndexExprNode / 括号 PipeNode）；`{{ .Order?.Items[0].Title }}` 在 nil 切片/空切片/Order 为 nil 时短路成空，普通下标（无 `?`）仍报错有断言兜住；`resolveIndex` 通用行为未改 |
| T58-C | DONE | `02f90375c` | `safeURL` 白名单：放行 http/https/mailto/tel + `/ ./ ../ + # + ?`，其余 scheme 降级 `#`；判断前剥离控制字符（防 `\tjavascript:`），`//evil.com` 按外站拦截；接入 queryURL / pageBase / createdLink / pagerBar / emptyState 五处 |
| T58-B | DONE | `944a0a792` | 走 A2（用户拍板）：go/types 从 5 类渲染调用点反推「模板 → DTO 类型」，实测 322 调用点 / 217 模板 / 1631 处顶层字段 / 46 未校验 / 告警 0。判据按 `view` tag 覆盖后的真实键名（不是字段名）；抓到并修掉真缺陷 `mail/preference_center.html:3` 写 `.Lang`（DTO 无此字段，注入键是小写 `lang`）导致访客偏好中心 `<html lang>` 永久 zh-CN。新增 `golang.org/x/tools v0.51.0`（不用 v0.53 是为避免 4 个依赖漂移） |
| T58-D | DONE | 见文档 | `docs/archive/tasks/T58-D-可重构存量清单.md`：6 条带证据的条目。**P0 一条**：`pkg/notify/channel.go:116` webhook 出站裸 `&http.Client{}`，`rg "ssrf\.|httpclient\." pkg/notify pkg/mailer pkg/upload` 零命中 → 内网/云元数据可达；P2 三条（mailer/qiniu 出站未统一、jetcheck range 字段 46 处未校验、casbin 裸 `Begin()`）；P3 两条（i18n 手写 ticker、testkit 零推广 vs 139 处存量夹具） |


本轮验收：`go test -race ./pkg/web/`（11）、`go test ./pkg/testkit/`、`go test ./internal/templates/`、`node --test`（14 新用例）、`check-assets-fresh`（295 资产一致）、`check-htmx-api`（485 模板 / 96 JS）、`check-js-controls`（49 文件 / 285 用例）、`check-write-attributes`（485 模板）、`check-empty-state-table-head`（296 模板）、`go build ./...`、`go vet ./...`、`architecture`（61.3s）全绿。

## 第三轮终态（第二轮全部提交后）

`bash scripts/check-all.sh` → **✓ 全部门禁通过（plain，共 41 个脚本）**；
`go build ./...`、`go test -count=1 ./public/test/architecture/...`（59.7s）绿；
`git status --porcelain` 64 项 = 开跑前保护名单，无新增未提交改动。

剩余未执行：T55-A/B/C（组件瘦身与画布热更新，全部未开始）、T56-S1..S3（原子切换全仓路由 + 移除 Gin，需单次提交内完成数百文件改造，不适合无人值守夜间启动）、T54-B 的 wp-htmx 协议层合并与 dev ui-kit 陈列页、T57-B 的内容译文缓存与批量翻译工作台（依赖 T54-B 协议层与 T55）。以上留给晨间决策。

## 第四轮（用户第 1 批指令：收口 T54-B 剩余两块）

| 阶段 | 状态 | Commit | 说明 |
|---|---|---|---|
| T54-B 第 1 步（微控件） | DONE | `bf973305d` | toggle-target / check-count / copy / dirty-guard 四个声明式控件 + 登记 + `TestUIMicroControlsLoaded` |
| T54-B 第 2 步（插槽部件） | DONE | `de6cf6a41` | card_shell / tabs_shell / modal_shell 三套 yield 成对块（结构 + 文案由模板持有，Go 只委托） |
| T54-B 补强（行为测试） | DONE | `43c4db716` | `ui_micro_controls.test.cjs` 8 个用例；`check-js-controls` 279 用例 |
| T54-B 第 4 步（协议层合并） | DONE | `98e1ced50` | write-base + htmx-bridge 合并为 `ui/wp-htmx`；7 个守卫同步改名 |
| T54-B 第 5 步（tabs 控件） | DONE | `a90c3173c` | `ui/tabs.ts`（键盘/roving tabindex）、sse_zone 标签回退、wp-htmx 传输层桥补齐 |
| T54-B 第 6 步（组件陈列页） | DONE | `aa72ca0f9` | `/admin/dev/ui-kit` + SSE 演示端点（非 Release 挂载，权限码 `dev:uikit`） |

T54-B 至此**全部完成**（六步全 DONE）。

### 真实浏览器验收（ego，wp_dev 库）

- 页面结构：3 张 `card`、2 组 `role=tab` + 2 个 `tabpanel`、1 个 `dialog[data-modal]`、1 个 `data-sse-zone`，侧边栏/顶栏/主题/语言切换齐全。
- 交互：tabs 点击后 `aria-selected` 与面板 `hidden` 正确互换；modal 打开/关闭（`open=true` → `false`）；toggle-target `hidden true→false` 且 `aria-expanded=true`；check-count `已选 0 项 → 1 项 → 2 项` 且 `hide-zero` 正确显隐；dirty-guard 记 `data-dirty="1"`；`WBUI.dirty.any` 可用。
- SSE：`data-sse-state=live`，进度 `aria-valuenow` 与 `width` 到 `100%`，标签 `frame 5/5`；流结束后按设计进入 `retry`（EventSource 语义）。
- copy：脚本无手势点击时按设计降级为「复制失败，请手动选择文本复制」提示；`data-copy-done` 文案就位。
- 环境限制：`Page.captureScreenshot` 在本机 ego 会话持续超时（无头不出帧），故本轮视觉验收以 DOM 事实为准，未取截图。

### 本轮门禁

`assetbuild -check`（295 资产一致）、`check-htmx-api`（486 模板 / 96 JS）、`check-controls-no-htmx`、`check-write-attributes`（486 模板）、`check-js-controls`（49 文件 / 287 用例）、`check-i18n-keys-seeded`（0 缺词）、`internal/templates`、`public/schema`、`architecture`（63.0s）、`go build ./...`、`go vet` 全绿。

### 环境改动（记入晨报）

- 新建开发库 `wp_dev` 并重建一次（加权限行后 schema 摘要 `bf031bfe → 369db249`，`schema-adopt` 因缺新权限/词条拒接入，改为 DROP/CREATE + `-migrate-only` 全量重载）。
- `wp_dev` 的 admin 密码临时改为 `Feature@123456` 以便浏览器登录；登录验证码旁路（`GOWP_DEV_SKIP_CAPTCHA`）只用于本地实测，**已用 `git checkout` 完全还原**，工作区无残留。

## 第四轮补充（T54-A3 的 jetcheck 缺陷清理）

| 项目 | 状态 | Commit | 说明 |
|---|---|---|---|
| jetcheck 误报修复 | DONE | `b24a92f3a` | 识别 `{{ x := … }}` let 绑定名，5 处 `statusLabel(sv)` 不再被当作未注册模板函数 |
| order 完结抽屉真缺陷 | DONE | `b24a92f3a` | `OrderFulfilDrawerResp` 补 `OrderStatusLabel`，模板 `{{statusLabel := .OrderStatusLabel}}`；原先该抽屉调用了一个 data 里不存在的函数 |
| jetcheck 夹具排除 | DONE | `b24a92f3a` | `-dir` 扫描跳过 `testdata/`（渲染夹具不是生产页面），噪声从 31 → 16 |

剩余 16 条 jetcheck 告警全部是**模板兜底与词条占位符漂移**（seoClean / cmtDoneApprove / cmtDoneReject / prRuleUnknown / prRoundUnknown / pdCurTplDefault），集中在 `internal/templates/admin/{analytics,comment,product}` —— 这些文件在开跑前的用户未提交保护名单内，故未改动，留待晨间决策。

## 第四轮收尾（协议层漏改修复 + 终态复验）

| 项目 | 状态 | Commit | 说明 |
|---|---|---|---|
| 访客资产清单漏改 | DONE | `e3922104c` | `pkg/builder/ui_script.go` 的 `uiBlocks` 仍列 `write-base.js` / `htmx-bridge.js`，合并为一条 `wp-htmx.js`（attrs 取并集）；`ui_css_split` 说明表与 4 个 builder 测试同步。漏改会让访客页按不存在的文件名取源，`check-viewtest.sh` 报「控件资源缺失: write-base.js」 |

终态复验：`bash scripts/check-all.sh` → **✓ 41/41 全绿**；`go build ./...`、`pkg/builder` 定向用例、`check-viewtest.sh`、`check-write-fields.sh`（415 提交入口 / 466 契约）均绿。

两条**既有红**（非本批引入，均在开跑前保护名单内，未改动）：
- `pkg/builder/TestComponentTokenFallbackConsistency`：`pricingtoggle.css` / `table.css` / `timeline.css` 令牌兜底不一致（前两者在保护名单），`video.css` 有未登记令牌；
- `pkg/builder/TestCheckoutFormCompilesEverySelectableFieldName`：结算表单多出 `cancelUrl/paymentMethod/paymentSession/paymentToken` 四个字段（payment 模块在保护名单）。

## 第 2 批 · T55-A（确定性缓存与并行编译）

| 项目 | 状态 | Commit | 说明 |
|---|---|---|---|
| T55-A | DONE | `23821ec69` | `core.CSSMark`/`RulesSince`/`AddRule` 与 `FeatureSet` 顺序日志实现完整副作用封存；`CachePolicy`/`Cacheable` 显式声明（heading/text/divider/spacer/badge）；`nodecache.go` 节点级产物缓存 + 五种 usage 事实转发；`batch.go` 并行编译（`task.Map`，保序、单页失败不中断、进度可选）；五态字节级等价测试（关/冷/热/并发1/并发8）+ 键隔离 + 批量等价 |
| T55-A 基准 | DONE | 同上 | 单页四组件 200x：`2.373ms/1.323MB/15944 allocs` → 热缓存 `2.324ms/1.316MB/15888 allocs`（-2.1%）。CPU profile 显示热点在 CSS 解析/校验链而非模板执行，收益有限，按「先正确性后速度」只记录真实基线 |

## 第 2 批 · T55-B（组件原生瘦身 + jetcheck 接入）

| 项目 | 状态 | Commit | 说明 |
|---|---|---|---|
| 弹窗改原生 dialog | DONE | `4b69a63ba` | `details/summary` + 自绘遮罩 span + 手写 Esc + z-index 79/80 → `<dialog>` + `showModal()`；触发按钮外移（关闭态 dialog display:none）；遮罩改 `::backdrop`；居中交 `margin:auto`+`inset`；关闭走 `close()`，Esc 由原生 `cancel` 接管并回焦 |
| 底部弹出改原生 dialog | DONE | `cb0c6afb3` | 同构改造，面板 `margin: auto auto 0` 贴底，滑入动效从 sheet 移到 `dialog[open]` |
| 弹窗浏览器闭环 | DONE | `050b74007` | dialog/bottomsheet 各一套 puppeteer 测试（缺 node/chrome/puppeteer 则 skip，`GOWP_EDITOR_BROWSER=1` 时失败）；修出一处真实缺陷：`[data-modal-open]` 原来只按 id 查找，外部按钮写的是 `data-modal-id`，两者不一定相等 → 加兜底匹配 |
| 原生形态基线 | DONE | `07799f2e1` | 四条判据固化：accordion `<details name>` 互斥、`container-type: inline-size` + `@container`、`view()` 滚动驱动、弹窗模板无 details/手写遮罩 |
| jetcheck 接入门禁 | DONE | 第 1 批 | `scripts/check-jetcheck.sh` 已进 `check-all.sh`；组件目录 0 问题，`internal/templates` 16 条占位符漂移走台账（只减不增） |

T55-B 验收：`go build ./...`、`architecture` 64.4s、`check-jetcheck`/`check-assets-fresh`(295)/`check-htmx-api`(486)/`check-write-attributes`(486)/`check-component-colors`(83 CSS)/`check-empty-state-table-head`/`check-js-controls`(49 文件 287 用例) 全绿。

两项既有红（非本批引入，均在保护名单内）：`TestComponentTokenFallbackConsistency`、`TestCheckoutFormCompilesEverySelectableFieldName`。

| T55-C | PARTIAL | `e467372e8` | 画布节点级热更新：服务端按根节点切分 NodeStyles 并输出 `data-node-style` 块，客户端 patchCanvas 加单调 revision 丢弃迟到响应、样式随节点同步/删除，桥接层补 dispose/ready 生命周期与子树重扫；canvas 容器加 container-type。行为用例 canvas_node_patch.test.cjs（真实 Chromium）。补修 `1fd565d62`：生命周期事件改冒泡（页面级监听原先收不到）+ 真实 Chromium 行为用例（选中态/滚动保留、样式同步、删除分支）。revision 由客户端按节点维护（不是服务端回传）：同一节点的请求序号单调即可判定迟到，跨标签页场景由各自画布独立维护更简单。 |

| T56-S1 | PARTIAL | `31733f05a` `235633460` `f29ce891a` `dd54f92d2` | 去 Gin 底座备齐：pkg/web 补静态挂载（尾段通配 `{path...}`）、NoRoute/NoMethod/Any、请求访问器、Redirect/Data/File/Download/SSE；补 gin 风格写出方法（JSON/HTML/String/Bytes/WriteHeader）与 `H()` 适配器（存量处理器不必重写出口），绑定方法改名 BindJSON/BindQuery；新增 `pkg/web/webtest` 测试夹具与 `cmd/t56-codemod` 改写工具（644/650 文件可自动改写，人工项 1292 处按次数排序）+ 迁移映射表；台账门禁 `TestNoNewGinDependency`（基线 650 文件，双向登记）。**未完成**：S1/S2 的实际签名切换 —— pkg/view、pkg/response、pkg/reqparams、internal/middleware 被 283 个处理器共享、internal/routers 是单一 Engine，没有"按模块分批且每批编译绿"的切分点，必须原子窗口执行 |

## 第五轮（T56 收官 → T59-3，2026-12-05）

| 项 | 状态 | 提交 | 说明 |
|---|---|---|---|
| T54-B 陈列页 | DONE | 早于本轮 | `/admin/dev/ui-kit` 已落地：`sysconfig_ui_kit_handle.go` 的 `UIKitPage`（模板 `admin/system/ui_kit`）+ `UIKitStream`（5 帧 SSE 演示 sse-zone），路由在 `sysconfig_router.go:66-67` 且带 `PageAuthz`。上文的「未落地」是过期描述。 |
| T54-B 协议层收口 | DONE | 早于本轮 | `pkg/view/ui/src/js/ui/wp-htmx.ts`（414 行）文件头已写明「T54-B 收口」：htmx-bridge 与 write-base 合并成一个文件，`WBUI.writeBase` 的 htmx 扩展名保持不变（协议标识不是文件名）。 |
| T56-S1..S3 | DONE | `31733f05a`…`4c12703af` | 全仓原子切换完成并验收。`4c12703af` 修的是用户验收时拦下的两处真 bug：`pkg/web/router.go` 的 `register` 没继承路由组协议（后台 GET 页面未登录时吐裸 JSON 而不是 HTML 错误页）、`pkg/web/binding.go` 的 `fillStruct` 不支持内嵌结构体（mail 批量删/打标签恒 400）。Gin 全仓仅剩门禁自检 1 处。 |
| T57-B 尾项 | DONE | `6c5502fe3` | 内容译文读缓存（正 5min / 缺失标记 60s）+ `task.AfterCommit` 精确失效。 |
| T58-A | DONE | `2818d1098` | `?.` 覆盖其后下标访问；`ChainNode.SafeRoot` 与 `IndexExprNode.Safe` 分离，不影响 `String()` 与错误文案。 |
| T58-B | DONE | `944a0a792` | jetcheck 页面字段 × 控制器 DTO 对账（x/tools v0.51.0；322 调用点 / 217 模板映射）。首跑抓出 `internal/templates/mail/preference_center.html:3` 的 `.Lang`（注入键是小写 `lang`）并修复。 |
| T58-C | DONE | `02f90375c` `72ed61798` | `safeURL` 白名单 + 6 处接入（queryURL / pageBase / createdLink / pagerBar / emptyState / 全局函数）；`72ed61798` 补反斜杠归一，堵住 `/\evil.com` 这类外跳。 |
| T58-D | DONE | `281d2b82a` | `docs/archive/tasks/T58-D-可重构存量清单.md`：7 条带证据条目 + 明确不做清单。 |
| T59-1 | DONE | `e671799d6` | webhook 出站接安全拨号（P0）；`ErrWebhookBlocked` 哨兵 + 三例（默认拒私网 / 公网投递 / 重定向跳内网被拒）。 |
| T59-2 | DONE | `288702bbd` | SES / SNS 两处 / 七牛默认客户端接 `NewSafeTransport`；casbin `SavePolicy` 改 `database.WithTx`。SES 与七牛 endpoint 运营可配，内网端点场景登记为 58D 条目 7。 |
| T59-3 | DONE | `ca18c6497` | jetcheck 覆盖 range 块内部：字段校验 1631→2847，未校验 46→5（剩 5 处是 `admin/ai/mcp.html` 的 `Tools []any` / `ScopeOptions []any`，动态数据正确降级）。 |
| T55-A/B | NOT_STARTED | — | 组件瘦身与构建器并行缓存仍未开始（T55-C 画布热更新已完成）。 |

## 第六轮（T55 复核，2026-12-05）

用户指示继续做 T55-A/B。实测三个阶段都已落地，进度表里的 NOT_STARTED 再次过期（复核依据全部是代码实物）：

| 项 | 状态 | 证据 |
|---|---|---|
| T55-A 构建器缓存与并行 | DONE | `pkg/builder/nodecache.go`：`CompiledNodeArtifact` 把 HTML / CSS / Features / Usage 四类副作用一并封存，`NodeUsageFact` 区分 menu / navigation / block / i18n / l10n / action；`nodecache_equivalence_test.go:62 TestNodeCacheFiveStateEquivalence` 覆盖五态逐字节等价；`nodecache_key_test.go` 5 条防串（nodeID / projectID / lang / theme / 未声明 Cacheable）；`batch.go:55` 用 `task.Map` 并行，`batch_test.go:10 TestCompileBatchMatchesSerial` 证明并行与串行等价、`:64` 覆盖页面失败上报。接入点在 `builder.go:646`，只在 `CompileModePublish` 下启用。 |
| T55-B 组件现代瘦身 | DONE | `accordion.jet` 已用原生 `<details name="sky-acc-{NodeID}">` + `<summary>`；`dialog/dialog.jet` + `enhance.ts` 用原生 `<dialog>`（配 `dialog_browser_test.cjs`）；`@container` 落在 `card.css` / `timeline.css` / `gallery.css`（各有 `*_css_test.go`）；scroll-driven 落在 `counter.css` / `timeline.css`；`cmd/jetcheck/main.go:135` 已对 `/builder/components` 特判，组件模板进门禁。 |
| T55-C 画布节点级热更新 | DONE | 见上文 `e467372e8` `1fd565d62`（NodeStyles 按根节点切分、客户端 revision 单调丢弃迟到响应、生命周期 dispose/ready）。 |

复核实跑的验收：`go test ./pkg/builder/ -run 'TestNodeCache|TestCompileBatch'` 绿；`check-component-colors.sh` 通过（83 个 CSS 文件 / 584 处令牌兜底）；`check-multidevice-css.sh` 在 warn 模式下仅 1 条 `video` 提示（有按压反馈等价形态，不计违规）。

## 第七轮（T60-1 / T60-2，2026-12-05）

全量回归清点出 24 红包后，用户批准 T60 三批顺序：T60-1（P0 安全 + 底座统一止血）→ T60-2（消除靠未跟踪文件才能编译）→ T60-3（零散包逐条定性清零）。任务书见 `docs/archive/tasks/T60-全量回归遗留清零.md`。

| 项 | 状态 | 提交 | 说明 |
|---|---|---|---|
| T60-1 兜底链与静态服务 | DONE | `237584b2c` | `NoRoute`/`NoMethod` 与默认 404/405 全部经 `chainHandler` 走全局中间件链（`/about/guard.json` 曾 200 泄漏守卫元数据，现 403，AccessGuard 8 例转绿）；`StaticFS` 剥「组前缀 + 挂载前缀」（`Group("/storage").StaticFS("/")` 此前算出空前缀，真实文件全落到 `<root>/storage/...` 上 404）；显式注册的 HEAD 优先于 GET 复用；`statusWriter` 补 `io.ReaderFrom` 并沿 `Unwrap` 链找传输层（缺它时 `http.FileServer` 一律退化成 32KB 拷贝）；storage 中间件改无条件包装并在 `WriteHeader` 前补写 `Cache-Control`（Go ≥1.23 的 `serveError` 会先 `Del` 再 `WriteHeader`）；`bindJSON` 统一走 `validateJSONTarget`，五个 JSON 入口首次真正执行 `Validate`。 |
| T60-1 RLS 覆盖 | DONE | `8648edd6c` | `AuditRLSCoverage` 报出的 11 张表全部补策略、无一进白名单：严格 `project_isolation` 6 张、NULL 逃生 4 张、`''` 哨兵 1 张。采购单夹具同时补齐 `AllocMethodSnapshot`/`PaymentStatus`/`Currency` 三条 DEFAULT 漂移（GORM 零值覆盖 DEFAULT）。 |
| T60-1 模块清单 | DONE | `5cb21860d` | l10n 已在 `install_wiring.go` 接线且有 `inbound/http/manifest.go`，只是漏登记 `ModuleManifests()`。 |
| T60-2 未跟踪代码入库 | DONE | `30624aeae` | `template_list.go` / `theme_form.go` / `workbench_settings.go`（522 行，导出 7 个函数）入库；内容未改，只去掉「HEAD 调用方依赖未跟踪文件」这个状态。 |

T60-1/T60-2 后的转绿实测：`block` / `page` / `product` / `contenttemplate` 四个 `inbound/http` 包 ok、`public/test/partition/unit` ok、`public/test/admin/unit` ok、`internal/routers` ok、`internal/middleware/builtin`（25 例）ok、`pkg/web` ok、`pkg/binding` ok。

worktree 硬验证：从 `30624aeae` 新建 worktree，不复制任何未跟踪代码文件，只补 assets 生成物（`assetbuild` 产物，非代码依赖），`go build ./...` 零 `undefined` 符号错误 —— HEAD 已自洽。

仍红（归 T60-3）：`content` / `order` / `user` / `workbench` 四个 `inbound/http`（模板资产）、`public/test/rls` 11 例（model 把 Go nil 写成 NULL 撞 `conditions`/`attachment_ids` 的 `NOT NULL DEFAULT`）、`pkg/builder` 与 3 个组件包、`contenttemplate` 2 包、`page/unit`、`media/feature`、`pipeline/unit`。

## 第八轮（T60-3 清零，2026-12-05）

用户批准的第三批：零散包逐条定性清零。24 红包处理后全部转绿，另挖出 6 个此前被前两批掩盖的包。

| 根因组 | 数量 | 定性 | 处置 |
|---|---|---|---|
| 渲染夹具缺装配 | 20 例（order/content 两包） | 测试过期（T56 去 Gin 的连带） | `c.SetRenderer(cap)` + `text.AttachScope` + `isDev=true` 真模板根；整页与片段共用一个 capture 时只对分页片段做 data 形状转换（否则 `layout.html` 报 `can't use lang as field name`） |
| 词条扫描目录 | order/user enums 2 例 | 测试过期 | 词条默认源已迁到 `public/lang/*`，测试还在读废弃的 `schema/tables/sys_i18n` |
| 组件文案更精确 | divider/heading/image 4 例 | 测试过期 | 实现统一成「图标不存在」「值 X 不在选项内（有效值: …）」「超出上限 N: 值」 |
| timeline 视图契约 | 2 例（连带 `timeline` 组件包） | **产品缺陷** | View/ItemView 缺 15 个模板已在用的字段，模板把 AccentColor 误写 ActiveColor；补齐后 jetcheck 组件字段契约 0 告警 |
| a11y 可访问名 | 3 组件 | **产品缺陷** | 评论框 textarea、画廊缩略图 tab 按钮补 aria-label（新增词条 `eccomment`）；审计判据同时接受 aria-label/aria-labelledby（HTML-AAM 认可的可访问名来源） |
| 硬编码颜色 | 6 处 | **产品缺陷** | 改 `var(--sky-*, fallback)`；`componentTokenFallbacks` 登记 7 个通用令牌，同一令牌全仓统一兜底 |
| 落库默认值 | contenttemplate 5 + inventory 2 例 | **产品缺陷** | schema 声明 `NOT NULL DEFAULT`，Go 零值 nil 被 GORM 写成 NULL；三个 content_templates 写入口补 `{}`、`CreateMovementsTx` 补 `[]` |
| navigation legacy 校验 | 2 例 | **产品缺陷** | `DecodeLegacy` 手工 json.Unmarshal 不经 tag 校验，required 的 id 在解码处拦下 |
| page/unit 主题合并 | 4 例 | 测试夹具过期 | 产品对结构模板引用 fail-closed，夹具用不存在的模板 id；改接真实 contenttemplate 服务 |
| 结算表单目录 | 1 例 | 测试过期 | 模板固定渲染 5 个支付系统隐藏字段，目录期望补齐 |
| contenttemplate/feature | 3 例 | 清单过期 | 当前 HEAD 定向与整包均绿，未改动 |

提交：`0527bae65`（产品修复）、`b16c075b9`（测试修正）。

终态验收（全部原文 `ok`）：`internal/` 18 包（middleware/builtin、block/page/product/contenttemplate/content/order/user/workbench 八个 inbound/http、navigation/dto、order+user enums、routers、pkg/builder、builder/components/timeline、pkg/web、pkg/binding、cmd/jetcheck）、`public/` 10 包（admin/unit 39s、builder/unit、contenttemplate/feature+unit、media/feature、page/unit 49s、pipeline/unit、partition/unit、rls 79s、rls/nonsuperuser），另加受影响 feature 包 contenttemplate/navigation/order/inventory 四包全绿。


## T58 Jet 主线收口（2026-12-05）

本批完成安全链下标语义、页面字段阻断、动态 URL 全值规则与五根存量接入；不据此合并判定 T46–T58 全部业务联动完成。实现、层归属、自审修复、覆盖边界与命令证据见 [T58-Jet收口验收记录](../T58-Jet收口验收记录.md)。

- 安全链仅 nil 短路，非 nil 空切片、越界与下标类型错误仍报错；字段问题与类型加载失败进入硬门禁。
- 220 个模板文件、585 个 URL 值完成迁移；URL 与字段独立阻断，既有 16 条词条漂移台账保持不变。
- 当前工作树构建通过，相关 101 个包回归通过；页面渲染、分层定向用例、Jet、写属性及 HTMX 门禁通过，图谱已同步。
- 字段静态覆盖为 323 调用点、218 映射模板、4133 处字段、5 处 any 未校验、0 告警；60 个调用点未归属及冲突/map 出口仍显式保留。
- 独立 review 工具报 `Error: subagents.list is not a function`，未形成独立评审结论；未跑全仓测试与全量 PG。并发 l10n 工作原样保留，本批未暂存、未提交。
