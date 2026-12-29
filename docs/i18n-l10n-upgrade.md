# 系统词库与内容本地化的升级、恢复与基线（v1）

本文件是「全系统原生多语言化」在**数据库与装载层**的权威操作说明：怎么升级已有库、怎么回滚、生效规则是什么、门禁基线怎么复现。
取词规则与验收见[取词与文案技能](../.agents/skills/i18n-and-copy/SKILL.md)。本文记录升级、首次分类和恢复操作。

## 1. 范围与层归属

| 能力 | 归属层 | 代码位置 |
|---|---|---|
| 系统词条默认源（1/2 层种子） | 资源包 + 基础设施 | `public/lang/{zh-CN,en-US}/<module>.json`、`public/lang`（`go:embed`）、`pkg/i18n` |
| 词条同步、保护、恢复默认、缓存 | 基础设施 | `pkg/i18n` |
| 词条运营写入页（`/admin/i18n`） | 模块（Controller） + 基础设施写口 | `internal/module/i18n`、`pkg/i18n` |
| 业务错误/状态枚举声明 | 业务模块 `enums`（只给 key + 状态码、`LabelKey`） | `internal/module/<mod>/enums` |
| 枚举的标签与徽标渲染 | 前端层（全局短标签 + Jet 片段） | `pkg/view/jet`（`enumBadge` / `enumTone`）、`pkg/view/ui/templates/admin/partials/enum_badge.html` |
| 逐 key 失效依赖 | 构建期依赖采集 | `page_dependencies` / `presentation_dependencies`（`dependency_kind='i18n'`） |
| 内容本地化（3 层） | 见任务书第 3 步 | `sys_localization`、`pkg/l10n`（尚未实现） |

## 2. 系统词条默认源契约

1. **唯一维护源**：`public/lang/{zh-CN,en-US}/<module>.json`，由 `public/lang` 包 `go:embed`，经 `pkg/i18n` 装载。`public/schema/tables/sys_i18n/*.sql` 与 `sys_i18n.sql` 的 `data` 段不再承载词条数据。
2. **装载不再属于 `schema.Apply`**：权限、菜单、字典、默认配置与工程默认模板仍走现有 `data` 段与 `defaults.sql`。词条改由 `i18n.SyncDefaults(ctx, db)` 装载。
3. **启动顺序固定**：结构升级与首次分类完成 → `i18n.SyncDefaults` 提交 → 缓存装载 → 对外就绪。词条同步失败时写服务不就绪，不静默降级为「部分词条可用」。
4. **顾问锁协议**：同步、首次分类与运营词条写入共用
   `pg_advisory_xact_lock(hashtextextended('sys_i18n:sync', 0))`，在同一事务内完成读取、比对与写入。
5. **列语义**（`sys_i18n`）：

| 列 | 语义 | 同步行为 |
|---|---|---|
| `item_value` | 当前生效文案 | `customized = false` 时被种子覆盖；`true` 时保留运营值 |
| `scope` | `response` / `enum` / `admin_ui` / `site_ui`，**仅用于后台筛选** | 始终随种子更新（代码元数据） |
| `http_code` | JSON 出口状态码 | 始终随种子更新 |
| `category` / `remark` | 分类与来源文件 | 始终随种子更新 |
| `status` | 运营启禁用 | 同步保留，不被种子改写 |
| `customized` | 运营改过 `item_value` | 人工编辑/导入置 `true`；恢复默认置 `false` |
| `seeded` | 该行曾由种子装载（种子管理清单） | 种子命中置 `true`；运营自建 key 保持 `false` |

6. **不存在的列**：不加 `default_value`。恢复默认直接回读当前二进制内嵌的 JSON 出厂值。
7. **废弃清理**：只删 `seeded = true AND customized = false` 且当前种子中已不存在的 `(item_key, lang)`。额外语言（种子无该语言）与运营自建 key（`seeded = false`）永不误删。
8. **恢复默认**：`i18n.RestoreDefault(ctx, key, lang)` 从内嵌 JSON 取出厂值写回 `item_value` 并置 `customized = false`。内嵌中不存在的运营自建词条不提供恢复默认，只支持编辑或删除。
9. **`scope` 不参与失效判定**：站点重建是否发生由构建期实际读取的 key 依赖决定，不按 `scope = 'site_ui'` 过滤。被静态站点复用的公共词条与状态枚举同样会触发重建。
10. **业务枚举只声明事实，不产展示档位**：模块 `enums` 给业务错误 key + 状态码、业务状态的 `Value` + `LabelKey`，不写颜色 / 档位字段，也不产 `facing.Msg` 成品句。
11. **档位与徽标归前端**：普通徽标使用 `<span class="badge badge-info">`，枚举徽标用 `enumBadge(kind, value, label)`。枚举配色由 [Jet 片段](../pkg/view/ui/templates/admin/partials/enum_badge_class.html) 统一选择，文案由调用点取词。
12. **逐 key 依赖采集**：Page 与 Presentation 构建期经 `pkg/builder/core.RenderContext.Text` 记录实际取过的 key，产物依赖按 `i18n:key:<key>` 逐条登记到 `page_dependencies` / `presentation_dependencies`。改、恢复默认或删除词条时按这些 key 精准标记受影响页面待重建；未被任何页面引用的后台文案 key 不触发重建。没有逐 key 事实的旧产物仍保留 `i18n:site` 粗粒度行，按保守口径整体失效，一次重建后自然转精准。
13. **后台对照视图**：`/admin/i18n` 按 `item_key` 聚合，一行展示各语言译文；支持按 scope、分类、关键词、仅看 `customized = true`、指定语言缺译筛选。行内保存单条译文（缺译走新建、已有走更新），`customized` 且存在出厂种子时提供一键恢复默认；失败统一进列表卡头部的唯一失败区。

### `scope` 归类规则（生成与升级共用同一份实现）

| 条件（按顺序命中） | `scope` |
|---|---|
| key 前缀 `Err` / `sysErr` / `Msg` / `Detail` | `response` |
| `category` ∈ `error` / `msg` / `text` | `response` |
| `category` = `enum` 或 `remark` 含 `enums` | `enum` |
| `category` = `site` 或 `remark` 前缀 ∈ `components` / `pkg/builder` / `site` | `site_ui` |
| 其余 | `admin_ui` |

### JSON 形态

```json
{
  "module": "i18n",
  "lang": "zh-CN",
  "entries": [
    {"key": "lngActionDelete", "value": "删除", "scope": "admin_ui", "httpCode": 200,
     "category": "admin", "remark": "admin/i18n.html"}
  ]
}
```

条目按 `key` 升序；字段顺序固定（`key` → `value` → `scope` → `httpCode` → `category` → `remark`）；`entries` 只含该语言**已有**的条目，缺失即表示该语言无出厂值，运行时按回退链取默认语言。JSON 是终态快照，不写时间戳、不写自增 id。

## 3. 种子 manifest 摘要协议

- `public/lang` 包按「路径 + 内容」计算 `Digest()`（与 `public/schema` 同构）。
- [词库状态](../public/schema/tables/sys_i18n_revision.sql)只允许写入 `id = 1`。运营修改递增 `revision` 并写 `update_time`，种子同步使用 `manifest_sha256`、首次分类完成时间 `classified_at` 和独立的 `seed_update_time`。摘要为 SQL NULL 表示尚未接受种子，不能用修订号推断分类已经完成。
- 从双表结构升级时，先备份并停写，在副本上按结构定义增加上述三个可空列。把原种子状态行的摘要、分类时间及更新时间逐列迁入，保留修订号和原修订时间。确认摘要与内嵌版本的关系、运营译文及额外语言均未改变，再移除原种子状态表，按[结构接入流程](../scripts/README.md)核验并刷新水位。仅归并表结构时无需执行 `--accept`。

- 实例启动时只同步摘要匹配的内嵌种子。摘要不匹配 → **停止同步并阻止写服务就绪**，日志给出两侧摘要与切换命令；禁止新旧种子轮流覆盖或清理。
- 用目标版本的 `go run ./cmd/lang-seed --verify` 只读对账。确认连接的库名及差异后，`go run ./cmd/lang-seed --accept --write` 先接受内嵌摘要，再立即同步默认词条。单独使用 `--accept` 会报错。两步分别执行，同步失败时需核查摘要与数据后再重试。

### 模块目录迁移后的词库核验

模块入口移到 `internal/module/<mod>/http/`、`tasks/` 后，出厂词条的 `remark` 同步更新了来源路径。这次目录迁移本身只改了 26 个分片的 251 条备注（中文 121 条，英文 130 条），没有改 key 或译文。**备注也参与摘要计算**。已有库即使文案与新版完全相同，仍可能因摘要不同而无法启动写服务。

已完成首次分类的库按以下步骤核验，无需为本次路径变更重放建表脚本或再次分类。

1. 从目标版本运行 `go run ./cmd/lang-seed --check` 校验内嵌词库，再运行 `go run ./cmd/lang-digest` 取得完整摘要。在目标库只读查询 `SELECT current_database(), manifest_sha256, classified_at FROM public.sys_i18n_revision WHERE id = 1`。核对库名、首次分类时间和两侧摘要。
2. 用目标版本运行 `go run ./cmd/lang-seed --config "$GOWP_CONFIG" --verify`，其中 `GOWP_CONFIG` 指向已核实的目标配置。命令只读比较词条，**有差异也可能返回成功状态**，需查看输出的类别、数量和样例。若从上一个版本直接升级且只有本次目录变化，预期仅出现 `remark` 差异。其他差异需单独检查，不能仅凭数量接受整套种子。
3. 若摘要不同，在隔离副本演练，备份并停止旧版本写入。核实目标库和全部差异后，按上文的切换流程执行 `go run ./cmd/lang-seed --config "$GOWP_CONFIG" --accept --write`。该操作会同步整套种子。再次只读查询水位、运行 `--verify`，对照备份核对运营译文、额外语言和自建词条。

## 4. 升级清单：空库 vs 已有库

### 4.1 空库

`schema.Apply` 一次事务建表并装载非词条系统数据 → `i18n.SyncDefaults` 全量插入种子（`customized=false`、`seeded=true`）→ 在 `sys_i18n_revision` 登记摘要和首次分类时间。首次分类对空库是空操作。

### 4.2 已有库（维护窗口）

已有独立种子状态的实例，先备份并停写，在同一事务内为 [sys_i18n_revision](../public/schema/tables/sys_i18n_revision.sql) 补齐下面列出的三个可空字段。按 `id = 1` 迁入原摘要、首次分类时间和种子更新时间，保留资源版本及其更新时间。没有种子状态时保持空值。逐项核对后移除旧表，按[结构接入流程](../scripts/README.md)校验基线，再运行 `lang-seed --verify`。已分类实例无需重做首次分类。

#### 旧版首次引入分类

前提：旧库的 `sys_baseline.manifest_sha256` = `a200a3d9cfbbcaa1ecab624fe223cd0b7316e433271ed069f5ba0c7e979726bc`（`schema-a200a3d9`，改动前的结构摘要）。

1. **备份**（不可跳过）：
   ```bash
   pg_dump -Fc -f backup-before-l10n.dump "$PGDATABASE"
   psql "$PGDATABASE" -c "\copy (SELECT * FROM sys_i18n ORDER BY item_key, lang) TO 'sys_i18n-before.csv' CSV HEADER"
   psql "$PGDATABASE" -c "\copy (SELECT * FROM sys_baseline ORDER BY id) TO 'sys_baseline-before.csv' CSV HEADER"
   ```
   同时导出旧默认词库作为对照基线（在**改动前**的 checkout 上跑，或用改动前编好的二进制）：
   ```bash
   go run ./cmd/lang-seed --from-schema --schema-dir <旧 checkout>/public/schema --out legacy-defaults
   ```
   产出 `legacy-defaults/{zh-CN,en-US}/<module>.json`，作为 `--classify --baseline legacy-defaults` 的对照。本仓完成一次性转换后该入口即关闭（分片目录已删，再跑会明确报错）。
2. **停写**：停止旧译文写入与 AI 回调；确认没有进行中的词条写入事务。
3. **结构升级**（`ALTER`，不重放 DDL）：
   ```sql
   ALTER TABLE public.sys_i18n_revision
       ADD COLUMN manifest_sha256 text,
       ADD COLUMN classified_at timestamp with time zone,
       ADD COLUMN seed_update_time timestamp with time zone;
   ALTER TABLE public.sys_i18n ADD COLUMN IF NOT EXISTS scope varchar(20);
   ALTER TABLE public.sys_i18n ADD COLUMN IF NOT EXISTS customized boolean NOT NULL DEFAULT false;
   ALTER TABLE public.sys_i18n ADD COLUMN IF NOT EXISTS seeded boolean NOT NULL DEFAULT false;
   -- 按 §2 归类规则回填 scope（go run ./cmd/lang-seed --backfill-scope --write，逐行 UPDATE，幂等）
   ALTER TABLE public.sys_i18n ALTER COLUMN scope SET NOT NULL;
   ALTER TABLE public.sys_i18n ADD CONSTRAINT ck_sys_i18n_scope
       CHECK (scope IN ('response','enum','admin_ui','site_ui'));
   CREATE INDEX IF NOT EXISTS idx_sys_i18n_scope ON public.sys_i18n (scope);
   ```
   结构文件同步更新（本仓唯一结构来源），再执行 `scripts/schema-adopt.sh --db <库> --refresh --apply` 写入新水位。**禁止只改水位跳过结构变更。**
4. **首次分类**：`go run ./cmd/lang-seed --classify --baseline legacy-defaults --write`（一次事务、持顾问锁）：
   - 种子中有 `(key, lang)` 且 `item_value` 与出厂值相同 → `customized=false`、`seeded=true`；
   - 种子中有该 `(key, lang)` 但值不同 → `customized=true`、`seeded=true`（保留运营值）；
   - 种子中无该 `(key, lang)` → `customized=true`、`seeded=false`（运营自建 key 或额外语言，保守保护）；
   - 所有行按种子回填 `scope` / `http_code` / `category` / `remark`（种子里没有的行保持原值）；保留 `status`；
   - 写 `classified_at`。重复执行检测到 `classified_at` 已存在即退出，不重新分类、不重置人工标记。
5. **启用同步**。停止旧版本写入，使用目标版本运行 `go run ./cmd/lang-seed --accept --write`。记录新增、更新、降级、清理数量及版本，确认同步成功后再启动服务。
6. **对账**。运行 `go run ./cmd/lang-seed --verify` 比较当前库与内嵌种子。另用升级前快照核对自定义文案、额外语言和运营自建词条。

### 4.3 恢复步骤

| 故障点 | 恢复动作 |
|---|---|
| 结构升级后、首次分类前失败 | `pg_restore` 备份；库结构与水位一起回到 `schema-a200a3d9` |
| 首次分类结果错误 | 恢复第 1 步的完整备份，核对资源版本与分类状态后重跑 |
| 摘要写错导致不同步 | 核实目标版本与数据库，先用 `--verify` 审查差异，再按上述流程接受摘要并同步。该操作可能改变默认词条。 |
| 同步误删运营词条 | 从 `sys_i18n-before.csv` 按 `(item_key, lang)` 回灌；`seeded=false` 的行本来不会被删，回灌只针对 `customized=true` 的行 |
| 全量回退 | `pg_restore --clean --if-exists -d "$PGDATABASE" backup-before-l10n.dump`，并把二进制回退到旧版本 |

## 5. 门禁基线（可复现）

| 门禁 | 命令 | 基线（2026-12-04 实测） |
|---|---|---|
| 词条 key 形态与种子覆盖 | `bash scripts/check-i18n-keys-seeded.sh` | 退出 0；缺词 0、缺基础语言 0、非法 key 0。动态事实的复核结果见下文 |
| 后台模板未 key 化中文行数 | `bash scripts/check-i18n-coverage.sh` | 退出 0；0 行（admin + fragments 合并），与 `scripts/i18n-coverage-baseline.txt` 一致 |
| 结构摘要（改动前） | `go run ./cmd/schema-digest` | `a200a3d9cfbbcaa1ecab624fe223cd0b7316e433271ed069f5ba0c7e979726bc` / `schema-a200a3d9` |
| 结构摘要（本批落地后） | `go run ./cmd/schema-digest` | `234d4d06d203f8a486a5d0d6b61755b894be5df25f14654a574b2b8e26611701` / `schema-234d4d06` |
| 词条规模 | `go run ./cmd/lang-seed --stats` | 以本次目标版本输出的模块、语言、词条数与摘要为准 |

种子摘要随词库内容变化（每次增删改 key 都会变），上表值只用于对照本次落地；**部署判定以实例内嵌二进制的 `--stats` 输出与 `sys_i18n_revision.manifest_sha256` 为准**，文档不复刻动态值。

**key 形态基线**：当前全部 key 满足 `^[A-Za-z][A-Za-z0-9]{0,14}$`，无点分、无超 15 字符。[种子加载](../pkg/i18n/seed.go)检查 key 形态和顺序，[词条扫描](../scripts/check-i18n-keys-seeded.sh)核对引用与基础语言覆盖。[门禁回归](../public/test/architecture/i18n_keys_seeded_gate_test.go)用夹具检查扫描器识别能力。

### 5.1 动态取词复核（2026-12-28）

以下 137 个调用点是当次审查快照，当前数量按目标版本重新扫描。相同表达式出现在不同位置时分别统计。重跑 `bash scripts/check-i18n-keys-seeded.sh` 后，默认在 `/tmp/i18n-keys-missing.txt.facts` 生成按来源、文件、行号、表达式排列的明细。无法识别的表达式写入同目录下的 `i18n-keys-missing.txt.unresolved` 并导致检查失败。

| 调用范围 | 处数 | 核对结果 |
|---|---:|---|
| 导航面板名 | 6 | 控制器使用导航模块的完整常量，为新建区块提供初始名称。按常量值核对两种语言。 |
| 画布设备与结账字段 | 4 | 两张设备键表、结账字段目录的已选和可选两处读取。核对词库及宿主 `editor_texts.html` 的下发列表。 |
| 工程设置、导航来源 | 4 | 删除未由真实请求提供的三个错误字段及模板插槽，失败在提交表单内显示。导航来源由类型选择静态译名，删除无消费的标题键传递。 |
| 领域标签、资源标题与消息字段 | 64 | 状态、动作、渠道配置、报表列、页面语言和后台资源等字段，按声明和默认数据核对。运营自定义资源标题仍由运行期提供。 |
| 具名文案、回执、客户徽标 | 41 | 35 处同对象的 Key 与 Fallback，4 处带统一失败或成功兜底的回执，2 处复用块标签入参。保留状态、提示与参数对应关系。 |
| 库存变动原因 | 7 | 核对内置原因的 SQL 种子与双语词库。自定义原因是工程内的运营内容，新建、改名与两种语言写入同事务，提交后刷新缓存。 |
| 翻译槽位 | 4 | 核对路径与类型映射，未登记时返回原始路径或类型。 |
| 其他业务目录与消息 | 7 | 两处邮件与 Webhook 历史消息、一处画布桥词表、一处暂停原因、一处抓取规则、一处支付驱动说明、一处单据更正字段。 |

其中 10 处可静态核验、4 处删除、123 处保留运行期取词。静态检查能验证源代码中的键和声明，无法枚举历史消息载荷、实际部署库中的自定义名称及额外语种。库存原因的双语写入、读取与回滚可运行 `go test ./public/test/inventory/feature -run TestReasonTranslationsRollbackTogether -count=1` 验证。

## 6. 未覆盖与待实施

- 3 层内容本地化的表结构与元数据契约见 §7；`page_routes` 发布激活见 §11；旧表与一次性转换工具已随第 5 步退场，见 §9.2 / §9.3。
- 逐 key 依赖采集已随第 2 步落地；尚未重建过的旧产物仍按 `i18n:site` 粗粒度行保守失效，属预期形态，不是待办。
- `multi-instance` 缓存一致性由「缓存值与 revision 原子替换 + 出库读 DB 校验」保证；跨实例推送在任务书范围外，靠既有自动刷新间隔收敛。

## 7. 3 层内容本地化（`sys_localization`）

### 7.1 表与作用域

一表一文件：`public/schema/tables/sys_localization.sql`。主键 `(project_id, entity_type, entity_id, slot_path, lang)`。

| 列组 | 列 | 说明 |
|---|---|---|
| 寻址 | `project_id` `entity_type` `entity_id` `slot_path` `lang` `field_kind` | `field_kind` 取 plain / text / html / media / url / slug |
| 已审侧 | `approved_text` `approved_source_hash` `approved_source_text` `approved_engine` `approved_at` | 正式构建**只读**这一侧 |
| 草稿侧 | `draft_text` `draft_source_hash` `draft_engine` `draft_job_id` `draft_updated_at` | 待审；永不进快照 |
| 并发 | `row_token` `version` `update_time` | 条件写用 `row_token + version` |

约束：两侧各自「整组全空或全有」；`approved_source_hash` 必须是 64 位小写 hex；`draft_engine='ai'` 必须带 `draft_job_id`，非 ai 不得带；`version > 0`；两侧不同时为空。

RLS：`FORCE ROW LEVEL SECURITY` + 策略 `project_isolation`（`project_id = NULLIF(current_setting('app.project_id', true), '')::uuid`），与 `page_routes.sql` 同形。HTTP、批量任务、AI Worker、构建读全部走 `rls.InProjectScope` / `rls.InProjectScopeTx`。

索引：`idx_sys_l10n_entity_lang (project_id, entity_type, entity_id, lang)`（按实体取全部槽位）、`idx_sys_l10n_tm (project_id, approved_source_hash, lang) WHERE approved_text IS NOT NULL`（翻译记忆）。

**不建 slug 唯一索引**：路径唯一性归 `page_routes(project_id, path)`，本表只存 `slug` 槽位的译文。

### 7.2 `l10n` Struct Tag（唯一元数据来源）

```go
type Props struct {
    Title string `json:"title" l10n:"plain,maxRunes=80"`
    Body  string `json:"body"  l10n:"html"`
    Link  string `json:"link"  l10n:"-"`   // 非文案，显式排除
}
```

- 语法：`<kind>[,maxBytes=N][,maxRunes=N]`，或 `-`（排除）。
- kind：`plain` `text` `html` `media` `url` `slug`。
- 所有 `string` 字段必须显式标注（`l10n:"-"` 也算标注），由 `public/test/architecture/l10n_tag_gate_test.go` 的 `TestComponentPropsDeclareL10n` 反射强制。
- Repeater 元素必须带稳定 `ID string`；槽位路径用它而不是序号。
- `AtomSpec.Translatable` 与 `pkg/builder/core/translatable_meta.go` 已删除；[`TranslatableOf(props)`](../pkg/builder/core/translatable.go) 由 tag 派生，旧 `Translatable()` 语义保留为派生结果。

### 7.3 Repeater 稳定 ID

| 函数 | 位置 | 时机 |
|---|---|---|
| `builder.EnsureRepeaterIDs(page)` | `pkg/builder/repeater_ids.go` | 保存草稿/块文档时补齐缺失 ID |
| `builder.ResetRepeaterIDs(page)` | 同上 | 克隆页面/块时全部换新，避免译文串行 |
| `builder.NormalizeRepeaterIDs(raw)` | 同上 | 呈现实例覆盖文档保存前归一 |

### 7.4 读写契约

- `pkg/l10n.Store`：`GetTx` / `ListTx` / `InsertApprovedTx`（首次写只插入，重复报 `ErrConflict`）/ `WriteApprovedTx` / `ApproveDraftTx` / `InsertDraftTx` / `WriteDraftTx` / `ClearTx` / `DeleteTx` / `TranslationMemoryTx`。全部要求调用方已在 RLS 事务内。
- `internal/module/l10n/service`：`SaveDraft`（写草稿，不失效产物）、`ApproveDraft`（校验 `expected_version` + `expected_draft_source_hash`，迁移草稿→已审并失效）、`RestoreDefault`（清两侧并失效）、`PurgeEntity` / `PurgeSlotPrefix`（删槽位并失效）。
- AI 迟到回调按 `(expected_version, expected_source_hash)` 丢弃：版本不符或原文哈希变了返回 `ErrConflict`，不覆盖人工译文，也不复活已删槽位。
- Provider 覆盖 page、block、product、article、navigation、presentation 等实体，各自提供 `EntityType()`、`VerifyOwner`（同事务校验实体归属该工程且未删）、`Slots`（返回 `Path/Text/Kind`）。[组合根](../internal/routers/providers_content.go)在工程服务就绪后创建 `l10n.Registry`，页面和展示服务就绪后登记相应提供方（AGENTS.md 不变量 9）。
- 冻结快照：`pkg/publish.L10nSnapshot`（只收 `approved_text`），由 `PublicationPlan.L10n` 携带；编译全过程只读快照，草稿不参与。
- `FieldBinding` 属性不进 `Slots`：绑定点的文案在构建期直接读被绑定实体的译文，不生成组件槽位。

### 7.5 门禁与测试

| 判据 | 命令 |
|---|---|
| tag 全覆盖与派生白名单 | `go test ./public/test/architecture -run 'TestComponentPropsDeclareL10n|TestTranslatableDerivedFromTags'` |
| 内核单测 | `go test ./pkg/l10n/` |
| 真库读写与 RLS | `go test ./public/test/l10n/feature`、`go test ./public/test/rls -run Localization` |
| Overlay / Repeater / Binding | `go test ./pkg/builder/ -run L10n` |

## 8. 译文生效的失效范围

- 依赖种类：`publish.DepKindL10n = "l10n"`，键 `l10n:<entityType>:<entityID>`（`publish.L10nKey`）。`page_dependencies` / `presentation_dependencies` 的 `dependency_kind` CHECK 已含 `'l10n'`。
- 构建期登记：`builder.WithL10nEntity` 声明主体实体，`RenderContext.RecordL10nEntity` 在读取槽位时登记；即使当前没有已审译文也登记，保证「首次审核」能精准失效。
- 失效触发：`ApproveDraft` / `RestoreDefault` / `PurgeEntity` / `PurgeSlotPrefix` 成功后调 `publish.L10nKey` 走 `MarkStaleByDependency`；`SaveDraft` 不触发（草稿不上线）。
- 站点重建不按 `scope='site_ui'` 过滤，按真实 `page_dependencies` / `presentation_dependencies` 行命中。
- stale 语义：`approved_source_hash != 当前原文哈希` 只表示「待复核」，正式构建**继续输出已审 `approved_text`**；只有无已审值（missing）才回退主语言。后台用它展示 Diff。

## 9. 运维工具

### 9.1 `cmd/l10n-audit`（只读巡检）

```bash
go run ./cmd/l10n-audit -dsn 'postgres://user:pass@host:5432/db?sslmode=disable'
go run ./cmd/l10n-audit -dsn ... -project <uuid> -json
```

巡检项：单侧残缺、`version<=0`、已审缺哈希、孤儿实体（page/block/product/article/navigation/presentation）、未知实体类型、超期草稿（`-draft-days`，默认 30）。跨工程读取用 `SET LOCAL row_security = off`，**必须用超级用户或 BYPASSRLS 角色**。`-config` 通路要求配置里的 `database` 段带 `dbname`。

### 9.2 一次性转换工具（已随旧表退场）

`cmd/l10n-migrate` 在第一版里承担 `sys_translation` → `sys_localization` 的幂等转换（dry run / `-apply` / 冲突整批回滚 / 无法映射导出 `unmapped_translations.json`）。旧表在第 5 步删除后，该工具与其唯一输入一同移除：仓内不再存在读取 `sys_translation` 的代码路径，也没有空转分支。

存量站点需要迁移时的做法：从升级前的库备份（`pg_dump -Fc`）恢复到临时库，按 `sys_translation` 的 `(context, lang, target_text)` 人工映射到 `sys_localization` 的 `(entity_type, entity_id, slot_path, lang, approved_text)`；无法定位实体的行按「组件内联文本」处理，转成对应实体槽位的自定义译文后单独审核。

### 9.3 旧通道清理（第 5 步已完成）

下列依赖在第 5 步一次性删除，不是「待实施」。清理前的依赖清单与删除前提保留在本小节末尾，供回溯；当前 `rg -l 'sys_translation' --glob '!*_test.go'` 结果为空。

- 旧 4 套翻译页与其模板、附属片段、JS、路由、Handler、过期测试：已删除，译文编辑统一走 `/admin/translations`（§12）。
- `sys_translation.sql`、`pkg/i18n` 的 content 通道（`content*.go`、`revision.go:ContentRevision`）、`cmd/i18n-orphan`、`cmd/l10n-migrate`、`pkg/publish` 的翻译缺失登记（`content_miss.go`、`ManifestTranslationMisses`）、`pkg/builder` 的旧内容翻译校验（`content_i18n.go`、`content_validate.go`）：已删除。
- 内容译文读取统一收敛到 `l10n.SourceTranslator`（`internal/module/l10n/service/source_translate.go`），按 `(project_id, lang, 槽位末段, 源文哈希)` 命中已审译文；写侧仍是 `sys_localization` 的双侧 + 乐观锁。
- 内容写锁 `rls.LockProjectContentWrite`（`pg_advisory_xact_lock(hashtextextended('content.write:<project>', 0))`）取代旧 `sys_translation` 通道的序列化点。
- 保留期目录 `pkg/database/retention/catalog.go` 的旧条目改为登记 `sys_localization`（`CleanupNone`，级联删除由 `l10n.PurgeEntity`/`PurgeSlotPrefix` 在同一事务完成，巡检走 `cmd/l10n-audit`）。
- schema 摘要：删表后 `go run ./cmd/schema-digest` → `schema-304d6a6a`。

以下为清理前的依赖清单，保留已删除文件名供追溯。当前内容译文读写、模块契约和测试见[本地化模块说明](../internal/module/l10n/README.md)。

| 依赖点 | 依赖内容 | 删除前提 |
|---|---|---|
| `internal/module/page/http/page_translations_handle.go`、`page/service/page_lang.go`、`page/service/page_service.go` | 页面译文页 + `i18n:content` 整站 revision 依赖 | 第 5 步译中台上线 |
| `internal/module/product/service/product_translations_page.go`、`product/service/product_service.go`、`admin/product/product_translations.html` | 商品译文页 | 同上 |
| `internal/module/content/http/article_translations_handle.go` | 文章译文页 | 同上 |
| `internal/module/navigation/service/navigation_translation_write.go`、`navigation/http/navigation_page_handle.go`、`internal/builder/publish/navigation_adapter.go` | 导航译文写入口 | 同上 |
| `internal/module/presentation/service/presentation_render.go`、`presentation_service.go`、`workbench/http/workbench_router.go` | 渲染期内容译文 overlay + 路由注册 | 同上 |
| `pkg/database/retention/catalog.go:113` | 保留期目录登记「i18n 孤儿清理命令」 | `cmd/i18n-orphan` 删除时同步删该条 |

- 迁移工具本身对 `sys_translation` 的读取（`cmd/l10n-migrate`）与巡检的 `legacy` 统计（`cmd/l10n-audit`）**不属遗留**：前者是一次性转换的唯一输入，后者是旧表存续期间的只读观测。旧表 drop 后同步移除这两处读取，不保留空转分支。

## 10. 未覆盖（第 3 步范围外）

- `page_routes` 发布激活、301 产物、`RouteMapSnapshot`：第 4 步。
- 统一翻译中心 UI 与四套旧页面合并：第 5 步已完成，见 §12。
- AI 预译任务编排与 `(version, source_hash)` 迟到丢弃的端到端演练：第 6 步。

## 11. 多语言完整路径、SEO 与 301 发布激活（第 4 步）

### 11.1 本地化 SEO 槽位

| 实体 | 槽位路径 | 来源 |
|---|---|---|
| page | `route/slug`、`settings/seo/title`、`settings/seo/description`、`settings/seo/ogImage` | 页面草稿路径 / SEO 设置 |
| product | `slug`、`name`、`subtitle`、`seo/title`、`seo/description`、`seo/ogImage` | 商品主数据 + 默认图 |
| article | `slug`、标题与 SEO（`articleSlotSpecs`） | contents 行 |
| category | `slug`、`name`、`description`、`seo/title`、`seo/description`、`seo/ogImage` | 商品分类行 |
| block / navigation / presentation | 内联文本 / 标题 / 展示实例文档 | 各自 Provider |

槽位集合只有一个来源：`l10n` Struct Tag 派生的 `l10n.SlotsOf`；新增字段忘记标注由 `TestComponentPropsDeclareL10n` 拦住。

### 11.2 slug 的编辑态校验（唯一性不在这里）

- `pkg/publish.SlugPolicy.Validate`：只做语法与保留字校验，返回值是**局部片段**（无首尾斜杠、多段用 `/` 分隔、≤6 段、每段 ≤80 字符）。
- 主语言 slug 拒写（`l10nservice.ErrSlugDefaultLang`）：主语言路径由页面 `draft_path` 决定，覆写它会让编辑态与路由事实分叉。
- 保留段（`/admin`、`/api`、`index` 等）与语言前缀（`zh`/`en`）判非法（`ErrInvalidSlug`）。
- **`sys_localization` 不建局部 slug 唯一索引**：跨实体、跨语种的完整路径唯一性统一由 `page_routes(project_id, path)` 承担，编辑态允许临时撞车，构建预检与激活事务兜底。

### 11.3 URLResolver 与 RouteMapSnapshot

- `publish.NewURLResolver(rule, defaultLang, slugs)`：`Resolve`/`Logical`/`Alternatives`，按 `SiteLangURLMode` 决定是否给默认语言加前缀；未覆写 slug 时回退主语言片段。
- `publish.RouteMapSnapshot`：`(entityType, entityID, lang) → canonical path`，`Path`/`ByPath`/`OfEntity`/`Paths`/`Hash`；冻结后只读。
- 冻结位置：`page/service/page_publish.go` 的 `publicationPlanFor` 写 `plan.Routes`；presentation 渲染用 `pkg/l10n` 的 `RouteReader.RoutesFor` 现取（未覆写时与规则拼接等价）。
- 缓存失效：`frozenPublicationPlan` 在草稿版本不变时复用计划，但 `frozenRoutesMatch` 会比对新旧路由表，slug 一经批准即重新冻结。

### 11.4 保存 / 构建 / 激活三态分离

| 阶段 | 做什么 | 绝不做什么 |
|---|---|---|
| 保存 slug 槽位 | 只写 `sys_localization` 草稿/已审值，触发依赖失效（`l10n:<type>:<id>`） | 不改 `page_routes`、不写 301 产物 |
| 构建 | 冻结 `Routes` 与 `Redirects`；预检同页多语种撞路径、跨实体占用、保留路径 | 不写控制面路由 |
| 激活 | 事务内 `DeactivateTx(old)` + `ActivateTx(new)`；成功后 `settleOldPathLocked` 写 `redirect` 行与 301 产物 | 失败时不得留下半套路径事实 |

- `RedirectPlan` 由构建期生成（旧发布路径 → 新冻结路径），激活期只读；`settleOldPathLocked` 的 `withRedirect` 由 `plannedRedirect(plan, oldPath, newPath)` 决定。
- 失败语义：`activated=false` → 事务回滚 + 回执 abort；`activated=true` 但写库失败 → 回执保持 `pending`，返回「发布已生效但数据库状态同步失败」，由收敛例程判定。
- 回滚：`applyRollbackTx` 解除当前路径、重新激活目标产物的 `CanonicalPath`，旧路径处置沿用同一套 `settleOldPathLocked`。

### 11.5 全站消费（只引用已激活路径）

| 消费面 | 落点 | 行为 |
|---|---|---|
| 语言切换器 + `hreflang` | `pipeline.LocaleView` + `siteRouteEntriesForEntity` | 冻结路由命中就用该语种路径，未命中回退规则 |
| `canonical` / `og:url` | `pipeline.CanonicalPath` / `CanonicalPathOf`（page 与 presentation 两处 `CurrentPath`） | 命中冻结路由就用，否则回退 |
| 站内链接（导航） | `pipeline.LocalizeMenuURLWithRoutes` + `RouteMapSnapshot.ByPath` | 旧路径能反查实体即换成本语种新路径 |
| `sitemap.xml` 的 `hreflang` | `publication/service/sitemapEntriesWithRoutes` | 按 `page_id`/`presentation_id` 分组，不再按路径前缀猜对应关系 |
| 未发布语言过滤 | `LocaleView` 的 `Published` 回调 | 只声明已发布或本批同批激活的语言 |

### 11.6 门禁与测试命令

```bash
go test ./pkg/publish/ -count=1
go test ./internal/builder/publish/ -count=1
go test ./internal/module/publication/service/ -count=1
go test ./public/test/page/feature -run 'TestLocalizedSlug' -count=1
```

### 11.7 未覆盖

- 分类与卡片的 slug 已进 Provider，列表卡片链接的本地化切换尚无端到端断言。
- 自环重定向天然不成立（301 只在旧路径 ≠ 新路径时生成）；跨批次链式环已由激活期 `precheckRedirectCycle` 拦截，但「A→B、B→A」这类跨两批才闭合的环只在第二批预检时暴露，不回溯第一批。

以下三条曾是本节未覆盖项，第 5 步已收口：

- presentation（商品）本地化 slug 覆写 + 发布 + hreflang：`public/test/presentation/feature/localized_slug_test.go` 覆盖，`publishFreeze` 冻结路由、`pathForLang` 按语种出路径。
- 导航/卡片读取的跨实体路径依赖：`pipeline.NavigationAdapter.OnRouteHit` 在命中路由时回调 `CompileUsage.UseL10nEntity`，页面 B 改 slug 会通过 `l10n:<type>:<id>` 依赖标脏引用 B 的页面 A。
- 跨批次链式重定向环：激活期 `precheckRedirectCycle` 与已存在重定向边合并后跑 `FindRedirectLoop`，命中返回 400。

## 12. 统一翻译中心与就地编辑（第 5 步）

### 12.1 能力边界

- 译文写入只有一条路径：`internal/module/l10n/service` 的 `SaveDraft` / `ApproveDraft` / `RestoreDefault` / `ApplyTranslationMemory`。翻译中心、CMS 编辑页、Workbench 检查器都是这条路径的消费者，不另起写逻辑。
- 实体目录（列表与完成度）由各模块提供的 `EntityLister` 组合：page / block / product / category / article / navigation 六个 `L10nDirectory` 在组合根注册进 `l10nservice.Directory`。
- 完成度是两个正交维度：同步度 `missing` / `stale` / `synced`，草稿 `draft_ready` / `draft_stale`。`stale` 比较 `approved_source_hash` 与当前源文哈希，**只用于后台展示**；前台构建期只判「有已审文本就输出」，不回退主语言。

### 12.2 路由与权限

| 路径 | 方法 | 权限码 | 协议 |
|---|---|---|---|
| `/admin/translations` | GET | `l10n:view` | HTML 整页 |
| `/admin/translations/edit` | GET | `l10n:view` | HTML 整页 |
| `/admin/translations/slots` | GET | `l10n:view` | HTML 片段 |
| `/api/translations/export` | GET | `l10n:view` | JSON / CSV 下载 |
| `/api/translations/save` | POST | `l10n:manage` | HTML 片段 |
| `/api/translations/import` | POST | `l10n:manage` | HTML 片段 |

菜单树：`sys_menus` 三行（310 `l10n:view` /admin/translations、311 `l10n:manage`、312 导出），`l10n:view` / `l10n:manage` 各有 `sys_permission` 与 `sys_casbin_rule` 行。

### 12.3 就地编辑

- Workbench：`internal/templates/workbench/layout.html` 顶栏读当前工程启用语种出 `#wb-lang`，切换即带 `lang` 重开编辑器；`canvas_handle` / `canvas_preview_handle` / `canvas_bridge_handle` 把 `langs` / `defaultLang` / `lang` 交给模板与预览请求，画布走 Overlay（`builder.WithL10nSnapshot`）。
- 检查器：`inspector_handle` 在非主语言下调用 `l10ncontract.SlotReader.EditorSlots`，返回的 `Rows` 直接 include `/admin/l10n/components/slot_list.html`，与翻译中心同一片段、同一写端点；主语言下仍渲染原面板。
- CMS 编辑页（product / article / navigation）：`EditReader.EditFacts` 给 `L10n{ProjectID,EntityType,EntityID,Langs,DefaultLang,Lang,Localized,Rows}`；模板在 `Localized` 时给主表单加 `inert`，只留语言链接与槽位区。

### 12.4 清理结果

见 §9.3。schema 摘要 `schema-304d6a6a`；`scripts/write-object-keys.js` 的 `navigation-translations` 对象提供器随路由删除，现为 14 个 provider。

### 12.5 门禁与测试命令

```bash
go test ./public/test/l10n/feature -count=1
go test ./internal/module/l10n/... -count=1
go test ./internal/templates ./public/test/viewtest/templates ./public/test/architecture/templates -count=1
bash scripts/check-i18n-keys-seeded.sh
bash scripts/check-write-fields.sh
bash scripts/check-permission-gaps.sh
bash scripts/check-htmx-api.sh
go test ./public/test/architecture/ -count=1
```

### 12.6 未覆盖

- 导入导出只有后端口径与单测；CSV 大文件（>1 万行）未做流式处理，当前整包读进内存。
- 翻译中心的批量审核与按语种一键套用 TM 只有单条入口，批量操作等真实需求出现再加。
- 富文本槽位在翻译中心是纯文本域（textarea），没有内嵌富文本编辑器；格式保留依赖 `FieldKind=html` 的原文结构。

## 13. AI 自动预译与审阅闭环（第 6 步）

### 13.1 表结构

`sys_l10n_job`（一槽位一次翻译尝试）：

| 列 | 语义 |
|---|---|
| id / project_id | 作业 uuid / 工程（RLS 作用域） |
| entity_type / entity_id / slot_path / lang | 目标槽位四元组 |
| field_kind | 派发时的字段类型；`media` 永不入队 |
| source_hash | 派发时的主语言源文哈希（幂等键与迟到校验） |
| mode | `auto`（事件驱动）/ `manual`（单条）/ `batch`（批量预译） |
| status | `pending` / `running` / `done` / `failed` / `skipped` / `canceled` |
| attempt / job_token | 领取次数 / 本轮令牌（防重复收尾） |
| provider_key / model / error_key / output_bytes | 供应商、模型、错误 key、输出字节 |
| create_by / create_time / update_time / started_at / finished_at | 审计与租约回收 |

- 幂等：部分唯一索引 `uq_sys_l10n_job_active(project_id, entity_type, entity_id, slot_path, lang, source_hash) WHERE status IN ('pending','running')`。同一槽位同源文只允许一条活动作业；入队用 `ON CONFLICT DO NOTHING`。
- 租约：`started_at` 超过 900 秒的 `running` 由领取阶段判为 `failed`（`error_key=l10nJobLease`），不无限占用活动唯一键。
- 取消：`CancelEntity` 把该实体所有 `pending`/`running` 作业置 `canceled`；已领取的作业在收尾前也会因令牌/状态不匹配而放弃。

`sys_l10n_setting`（一工程一行）：

| 列 | 语义 |
|---|---|
| project_id | 主键 |
| auto_translate | 事件驱动预译开关，默认 false |
| provider_key / model | 指定供应商与模型；留空时用首个可用供应商的默认模型 |
| max_concurrency | 单次领取的并发上限 1–8（默认 2） |
| batch_limit | 单批槽位上限 1–100（默认 20） |
| version | 乐观锁；通过 `expectedVersion` 校验后自增 |

### 13.2 端口与装配

- 基础层只声明端口：`pkg/l10n.SlotTranslator`（`TranslateSlot(ctx, TranslateInput) (TranslateOutput, error)`），`TranslateInput` 携带 `EntityType`、`FieldKind`、`MaxBytes`、`MaxRunes`、主语言 `SourceText`，stale 时另带 `PreviousSourceText` 与 `PreviousText` 供增量改写。
- 业务侧实现：`internal/module/ai/outbound/l10ntranslator`（消费 ai 模块的 `ListProviders`/`Chat`，按字段类型分别约束 html/slug/url，提示词保留占位符与长度上限）。
- [组合根](../internal/routers/providers_insight.go)在 `readyAi` 通过 `w.l10n.SetTranslator` 接入 AI 翻译和市场角色，l10n 不导入 ai（不变量 9）。
- 后台任务：`internal/module/l10n/tasks` 注册 `l10n.ai-translate`，由组合根统一启停；3 秒 tick 或入队唤醒。
- 事件来源：page / product / content / navigation 四个 service 各持 `l10ncontract.PreTranslateEnqueuer`，在保存与发布成功后调用 `EnqueueAuto`（异步、受工程开关约束、30 秒超时、不阻塞请求）。

### 13.3 写入与并发防覆盖

1. AI 结果只走草稿侧：`InsertDraftTx` / `WriteDraftTx`，落地 `draft_engine='ai'` 与 `draft_job_id`，`approved_*` 一个字节都不动；构建快照只读 `approved_text`，所以草稿永不上线。
2. 领取时记录 `job_token`，收尾用「id + token + status=running」条件更新，重复收尾不会二次生效。
3. 回调在 `rls.InProjectScopeTx` 内二次校验，任一条不满足即静默 `skipped`，不写行：
   - 槽位已从 Provider 的槽位表消失（删除/清空/换结构）→ `l10nJobSlotGone`，绝不复活；
   - 当前源文哈希与作业 `source_hash` 不同（原文又改）→ `l10nJobSrcChg`；
   - 行版本或 `row_token` 与读事实时不同（人工已保存）→ `l10nJobSupersd`；
   - 行已有 `draft_engine='manual'` 的人工草稿 → `l10nJobManual`；
   - 已审值与源文已成对（人工直接审过）→ 直接视为无需 AI。
4. 输出过滤：`media` 槽位派发前跳过；`html` 经白名单净化（丢 script/style/iframe/object/embed 连内容，拒 javascript:/vbscript:，href 拒 data:）后再过长度与类型校验；`slug` 额外过 `publish.SlugPolicy.Validate`（保留段、语言前缀、语法），非法写 `failed` 并记 `l10nJobSlug`。

### 13.4 翻译中心入口

| 入口 | 表单 | 行为 |
|---|---|---|
| 单条 AI 翻译 | `POST /api/translations/ai`（`mode=manual` + `slotPath`） | 为该槽位入队一条作业 |
| 批量 AI 预译 | 同上（`mode=batch`，无 `slotPath`） | 按当前实体或当前筛选（`sync=missing/stale/synced`、`draft=ready/stale`）入队，受 batch_limit 约束 |
| 批量审核通过 | 同上（`action=approve`） | 逐条 `ApproveDraft`，携带 `(version, draft_source_hash)`，冲突即中止并整体报错 |
| 取消 | 同上（`action=cancel`） | 取消该实体的活动作业 |
| 工程设置 | `POST /api/translations/settings` | 开关、供应商、模型、并发、批量上限，`expectedVersion` 乐观锁 |

权限：`/api/translations/ai` 与 `/api/translations/settings` 均为 `l10n:manage`，目录与策略在 `sys_permission` / `sys_casbin_rule`。

### 13.5 验证

```bash
go test ./public/test/l10n/feature -count=1
go test ./public/test/rls -run L10nJob -count=1
go build ./... && go vet ./...
```

覆盖点：草稿不上线→审核后进快照并触发 `l10n` 依赖失效；迟到回调三场景（人工先改 / 原文再变 / 槽位已删）全部丢弃；media 跳过与非法 slug 拦截；幂等、批量上限、取消；作业与设置的工程隔离（真角色切换）与活动唯一索引。

### 13.6 未覆盖

- 事件驱动只接页面/商品/文章/导航的保存与发布；商品分类、全局区块的保存尚未挂派发，需要时按同一端口补一行调用。
- 作业表没有按天分区与自动归档；`done`/`failed` 行会累积，靠 retention 或运维清理。
- 模型输出质量没有自动评分与回退重试；失败只记 error_key，重试由人工再次派发。
- `sys_l10n_job` 与 `sys_l10n_setting` 是新增表，存量库升级需按 §4 的停写窗口重放结构（`schema-304d6a6a`）。

