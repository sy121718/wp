# AI 工作台交接验收与个性化快捷提示回交报告

- **基线提交**：`main` `955e5f1e0`（在原工作区继续开发，未重复应用 `ai-workbench.patch`，未推送远端）
- **验证日期**：2026-12-26
- **验证环境**：隔离 PG 测试库（`support.NewMigratedPGTestDB`）与本机隔离开发库（`http://127.0.0.1:8080`，模型 `deepseek-flash`）；未触碰正式业务库，未发布任何测试草稿页
- **脱敏声明**：本文不含密钥、令牌、私人记忆正文（仅含本次合成验收样本）或真实客户信息

---

## 一、本次改动清单

### 1.1 工作台 UI 修复
- `internal/templates/admin/dashboard.html`：将 `.ai-wb-chips` 移到 `.ai-wb-composer` 紧上方（对话态仍自动隐藏）；移除 `select[data-wb-assist]` 的 `data-wb-native`，加上 `data-wb-search="false"` 改走后台统一 `WBUI.select`。
- `pkg/view/ui/src/js/ui/home-workbench.ts`：在 `showWorkflow()` 与 `setStreaming()` 中同步 `WBUI.select.sync(assist)`（使用 `'sync' in selApi` 做类型收窄）。
- `pkg/view/ui/assets/css/theme.css`：将 `.ai-wb-assist button` 与 `span:not(:empty)` 收窄为直接子元素选择器；合并重复 `padding` 声明；新增 `.wbs` 紧凑无边框外观（保留原 `.form-select` 作无 JS/首绘兜底）。

### 1.2 动态个性化快捷问题（纯本地、零额外模型费用）
- `internal/module/ai/dto/ai_workbench_resp.go`：`WorkbenchBootstrapResp` 新增 `SuggestedPrompts []string`（`json:"suggestedPrompts,omitempty"`）。
- `internal/module/ai/model/ai_task_model.go`：新增 `RecentGoalsByScope`，严格按 `owner_id + project_id + site_id` 等值匹配，过滤 `home_workbench`/`workbench` 来源且排除 `failed`/`cancelled`。
- `internal/module/ai/service/ai_workbench_modes.go`：新增包内只读辅助 `listScopeMemories`。
- `internal/module/ai/service/ai_suggestions.go`（新增）：实现 `TaskService.SuggestPrompts`，按「高频历史提问（频次 ≥ 2，最多 2 条）→ `preference`/`experience` 记忆（最多 2 条）→ 近期单次历史 → 其余记忆」排序去重；过滤敏感信息、超短/超长、URL、UUID/长 hex 及命令词；无数据时返回空切片，由 Jet 模板默认多语言胶囊补齐。
- `internal/module/ai/inbound/http/ai_workbench_handle.go`：`Bootstrap` 读取 `uid` 与 `siteId`，填充 `SuggestedPrompts`。
- `pkg/view/ui/src/js/ui/home-workbench.ts`：缓存默认多语言胶囊，收到 `suggestedPrompts` 后合并去重取前 4 条安全渲染，点击仅填充输入框不自动发送；切换/移除工程或新建会话时重新拉取。
- `internal/module/ai/service/ai_suggestions_test.go`（新增）：单测覆盖空/非法作用域、优先级、过滤、去重、跨账号/工程/站点隔离与删除记忆后不召回。

### 1.3 `pricingtoggle` 周期后缀重复修复（交接项 ② 实测发现）
- `pkg/builder/components/pricingtoggle/jet.go`：新增 `trimDuplicatePeriod`，在 `BuildView` 中剥离价格字段末尾与 `monthlyPeriodText` / `yearlyPeriodText` 重复的后缀（大小写不敏感）。
- `internal/templates/src/js/editor-app/page-writer.ts`：在 `case 'pricingtoggle'` 清洗 `monthlyPrice`/`yearlyPrice` 末尾自带的 `/月`、`/年`、`/mo`、`/yr`、`/month`、`/year`。

### 1.4 交接回归补测
- `public/test/ai/feature/handoff_write_safety_test.go`（新增）
- `public/test/ai/feature/handoff_modes_audit_test.go`（新增）
- `pkg/builder/handoff_page_quality_test.go`（新增，含 `pricingtoggle` 周期后缀去重回归断言）

---

## 二、工作台 UI 与个性化快捷提示验证

- **浏览器复验（`1183×935`）**：
  - `.ai-wb-chips` 位于 `.ai-wb-composer` 上方（`y = 458.13` vs `498.87`）。
  - 「工作方式」由 `.wbs > button.wbs-trigger` 渲染，显示 `日常助手 ⌄` 单枚描边箭头，无多余黑三角 `▼`；菜单 `#wbs-menu-2`（11 项）展开无裁切或遮挡。
- **个性化快捷提示实测（Check A）**：
  - 初始 4 条胶囊已按当前账号历史高频任务动态排序，不再写死默认 4 条。
  - 切到「保存记忆」发送 `验收偏好 = 先列订单与销售额` → 收到「已保存个人记忆。」→ 刷新页面后第 3 位出现 `验收偏好：先列订单与销售额`。
  - 点击该胶囊仅回填输入框，未自动发送。
  - 切到「删除记忆」发送 `验收偏好` → 收到「已删除个人记忆。」→ 刷新后该胶囊消失并恢复原列表。

---

## 三、交接项 ①：写操作安全（隔离 PG 库量化证据）

测试：`TestHandoffWriteSafety`（`public/test/ai/feature/handoff_write_safety_test.go`）、`TestPriceBySKUAtomic` / `TestImportDraftsAtomic`（`internal/module/product/service`）。

| 场景 | 实测结果 | 结论 |
| --- | --- | --- |
| 预演后账号停用/撤权再确认 | 返回 HTTP `403`，业务写入 `0` | 通过 |
| 跨角色确认他人待确认动作 | 返回 HTTP `403`，业务写入 `0` | 通过 |
| 任务绑定 `projA/site-a1`，尝试建 `projB` 或 `site-a2` 待确认动作 | 均返回 HTTP `403` | 通过 |
| 同一 `actionUID` 4 路并发 + 1 次串行重放 `Confirm` | `ok=1 conflict=3 writes=1`（串行重放 `409`） | 通过 |
| 1 行 CSV 导入（`0.01` 元） | `preview_writes=0 created=1 readback_matched=1/1` | 通过 |
| 16 行 CSV 导入（`11.58`/`12.00`/`9999.99`） | `preview_writes=0 created=16 readback_matched=16/16` | 通过 |
| 100 行 CSV 导入（`100.00`/`16.58`/`24.99`） | `preview_writes=0 created=100 readback_matched=100/100` | 通过 |
| 3 位小数（`12.345`）与混入重复 SKU 整批提交 | 全部拒绝，库内行数为原值（无部分写入） | 通过 |
| 16 行同旧价双 goroutine 并发调价 | `wins=1 conflicts=1 consistent=16/16 projB_rows=0` | 通过 |
| 101 行 CSV 经 `import_product_drafts` 工具提交 | `status=args_error api_hits=0` | 通过 |

全部逐行回读验证 `name / sku_code / slug / status='draft' / default_price / variant.sku_code / variant.price` 一致。

---

## 四、交接项 ②：内容可信度与页面质量

### 4.1 自动化编译校验
- `TestHandoffPageQuality`（`pkg/builder/handoff_page_quality_test.go`）：验证长文案、非人民币币种（`$`、`€`、`JPY`）、不误补 `¥`、单一 `<h1>`、SEO 标题/焦点词保留、预览与发布关键结构一致，以及 `pricingtoggle` 自带 `/月`、`/年` 价格后缀去重。

### 4.2 真实模型重测（`deepseek-flash`，三页均仅存草稿未发布）

| 草稿路径 | 预览 URL | SEO 焦点词 / 标题 | 事实核查 | H1 / 交互 / 键盘 | 375×812 窄屏 |
| --- | --- | --- | --- | --- | --- |
| `/ai-handoff-coffee` | `/workbench/preview?id=bfa14f8a-a30d-4fe4-aa45-96546cc5de44&lang=zh-CN` | `咖啡菜单` / `咖啡菜单草稿：四款饮品与价格一览` | **通过（0 编造）**：仅含美式 `$4.5`、拿铁 `$5.5`、燕麦拿铁 `$6.0`、冷萃 `$5.0`，未编造清洗步骤/烘焙产地/营业时间，未误加 `¥` | `<h1>`×1；Undo/Redo 正常；4 项 FAQ 可展开；Tab 焦点环清晰 | `360.57px`，0 溢出 |
| `/ai-handoff-pump` | `/workbench/preview?id=bbb635b0-84d3-4326-97ba-119956f5a82a&lang=zh-CN` | `工业循环泵选型` / `工业循环泵选型草稿：P20 与 P40 参数对照` | **通过（0 编造）**：仅含 P20/P40 三项参数及管径/介质温度提醒，未编造保修/认证/交期/价格 | `<h1>`×1；Undo/Redo 正常；Tab 跳过链接焦点环清晰 | `360.57px`；4 列表格在滚动容器内，整页无溢出 |
| `/ai-handoff-saas` | `/workbench/preview?id=000d74cd-7fcb-46bb-a40e-20502496dac4&lang=zh-CN` | `软件定价` / `软件定价：基础版、专业版、企业版月付与年付价格` | **通过（0 事实编造）**：`$19/$190`、`$49/$490`、`$129/$1290` 及各自 2 项权益准确，无免费试用/共有权益/SLA/折扣百分比 | `<h1>`×1；Undo/Redo 正常；月/年切换与 4 项 FAQ 正常；Tab 焦点环清晰 | `360.57px`；3 列表格在滚动容器内，整页无溢出 |

### 4.3 初测缺陷与处理状态
- **发现缺陷（UI 格式）**：`/ai-handoff-saas` 初次渲染出现 `$19/月 /月`、`$49/月 /月`、`$129/月 /月` 周期后缀重复（截图 `final_step_109.png`）。根因是 AI 返回的 `monthlyPrice`/`yearlyPrice` 含 `/月`、`/年`，同时 `pricingtoggle` 组件模板又追加周期文案。
- **修复与复验**：已在 `pkg/builder/components/pricingtoggle/jet.go` 与 `internal/templates/src/js/editor-app/page-writer.ts` 双层去重，并补齐 `TestHandoffPageQuality` 回归断言；未重新消耗模型额度覆盖已存草稿（刷新预览时服务端 `BuildView` 已自动去重渲染）。
- **观察项**：当前 `/workbench/preview` 页面默认浅色模式，预览页未提供主题切换开关（`themeToggleCount: 0`），因此深色主题仅在后台工作台界面实测确认（`final_step_65.png`），独立预览深色外观暂未实测。

---

## 五、交接项 ③：缓存与成本实测

固定配置：模型 `deepseek-flash`、执行模式 `仅查询`（`readonly`）、同一会话连续 4 轮（未填充无效内容）：

| 轮次 | 用户输入 | 轮/步 | 输出速率 | 累计 Token | 缓存命中率 | 上下文占比 |
| --- | --- | --- | --- | --- | --- | --- |
| Turn 1（冷启动） | `今天有多少订单？只查不改。` | `1 轮 1 步` | `130.1 tok/s` | `6K tok` | `91%` | `0.4%` |
| Turn 2 | `再看一下这周流量怎么样？` | `2 轮 2 步` | `144.2 tok/s` | `13.1K tok` | `90%` | `0.4%` |
| Turn 3 | `有哪些评论在等审核？` | `3 轮 6 步` | `125.7 tok/s` | `35.7K tok` | `81%` | `1.0%` |
| Turn 4 | `把前三轮查到的数字合并成一个简短清单。` | `4 轮 6 步` | `131.9 tok/s` | `45.4K tok` | `84%` | `1.1%` |

说明：上述为单次开发库样本（Turn 4 页面遥测显示「4 轮 6 步 · 131.9 tok/s / 45.4K tok · 缓存命中 84%」；Turn 3 因工具步数增加至 6 步、工具结果引入新输入导致命中率从 90% 阶段性回落至 81%，Turn 4 回升至 84%）。**尚未证明稳定 99% 命中率**，也不外推为生产承诺。

---

## 六、交接项 ④：记忆、临时对话、团队、定时任务与能力边界

测试：`TestHandoffModesAudit`、`TestNativeWorkbenchModes`（隔离 PG 库，均通过）。

- **记忆**：严格按 `owner_id + project_id + site_id` 隔离；跨用户/跨工程/跨站点在 `memories` 与 `SuggestPrompts` 均不可见；删除后 `recall` 报错且不再进入快捷推荐。
- **临时对话（`temporary`）**：实测零 `ai_task`、零 `ai_session` 行写入。
- **团队协作（`team`）**：默认关闭；`standard` 模式普通查询不触发额外顾问或页面建议调用。
- **定时任务（`daily`）**：账号停用但保留权限时拒绝执行（`last_state = 'denied'`，`last_task = nil`）；账号启用但撤除 `ai:chat` 权限时拒绝执行；3 路并发领取仅推进一次到次日，防重复领取。
- **明确覆盖边界**：
  - **CSV 批量导入**：仅支持 4 列 UTF-8（商品名称、SKU、网址别名、售价（元））、≤ 64 KiB、1–100 行；超过 100 行、缺列/多列、重复 SKU/别名、非法金额整批拒绝。
  - **附件类型**：图片最多 4 张 + 单份 UTF-8 `.txt`/`.md`/`.csv`/`.json`（≤ 64 KiB）；不支持 `.pdf`/`.xlsx`/`.docx`。
  - **公开资料检索（`research`）**：固定仅查询中文维基百科，且本机环境受保留网段 SSRF 保护检查拦截，尚无联网成功联调证据。

---

## 七、验证命令与结果汇总

| 命令 | 结果 |
| --- | --- |
| `go run ./cmd/assetbuild` | 退出码 `0` |
| `go run ./cmd/jetcheck -file internal/templates/admin/dashboard.html` | 退出码 `0` |
| `bash scripts/check-ts-typecheck.sh` | 退出码 `0` |
| `bash scripts/check-assets-fresh.sh` | 退出码 `0`（376 个产物一致） |
| `go test -count=1 ./internal/module/ai/... ./internal/module/product/... ./internal/module/workbench/... ./pkg/httpclient/reference/... ./pkg/middleware/... ./public/test/ai/feature ./public/test/architecture/...` | 退出码 `0`（全部通过） |
| `go test -count=1 ./pkg/builder/...` | 退出码 `0`（全部通过） |
| `go test -v -count=1 ./pkg/builder/components/pricingtoggle ./pkg/builder -run 'Test.*'` | 退出码 `0`（含 `pricingtoggle` 后缀去重回归） |
| `go build ./...` | 退出码 `0` |

**未覆盖项 / 留待后续**：
- 未执行全仓 `go test -race ./...`、跨日定时任务真实等待运行、生产数据库升级迁移。
- 公开资料检索（中文维基百科）仍受本机保留网段拦截，无成功联调样本。
- `/workbench/preview` 无深色主题切换开关，未单独验证独立预览深色渲染。
- 未用浏览器再次对已保存的 `/ai-handoff-saas` 草稿重跑一次 AI 生成以确认 `page-writer.ts` 前端清洗；后端 `BuildView` 去重已由单测覆盖。

---

## 八、关键截图证据路径

- 工作台浅色修复后（快捷提示上移 + 单箭头）：`browser_evidence/4c602b13-8b7e-4801-a1ca-466a226aa2c4/final_step_36.png`
- 4 轮只读缓存实测与深色工作台界面：`browser_evidence/4c602b13-8b7e-4801-a1ca-466a226aa2c4/final_step_65.png`
- SaaS 定价预览初测（记录 `$19/月 /月` 缺陷原貌）：`browser_evidence/4c602b13-8b7e-4801-a1ca-466a226aa2c4/final_step_109.png`
