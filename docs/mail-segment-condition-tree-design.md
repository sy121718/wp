# 邮件分群条件树设计（M4-T1）

- 对应计划书：`docs/mail-marketing-upgrade-plan.md` §6 M4-T1
- 规则源：`AGENTS.md`（分层、裸 SQL 边界、JSON 入口、RLS）
- 状态：设计定稿，按本文编码

## 1. 目标与边界

一套条件树同时服务三处，不建第二套条件模型：

1. 分群（`mail_segments`）的人数预览与选人；
2. 自动化 `filter` 节点（`NodeTypeFilter`）的条件判断；
3. 活动的受众选择（`segment_id` 或临时条件）。

编译器只产出「参数化 SQL 条件 + 参数」给 model 层执行；model 不解释业务字段，
只把已编译条件拼进本模块表的查询。编译产物是 service 交给 model 的筛选对象，
符合 AGENTS.md「model 只做本模块表 CRUD、筛选、count，不写业务规则」。

## 2. JSON Schema

```json
{
  "op": "and",
  "children": [
    {"field": "status", "cmp": "eq", "value": "subscribed"},
    {"field": "tags", "cmp": "contains", "value": "vip"},
    {"field": "attr.country", "cmp": "eq", "value": "CN"},
    {"field": "event.open", "cmp": "within_days_count", "value": {"days": 30, "min": 1}},
    {"op": "or", "children": [
      {"field": "source", "cmp": "in", "value": ["import", "subscribe"]},
      {"field": "last_activity_at", "cmp": "before_days", "value": 90}
    ]}
  ]
}
```

- 节点分两类：**分组节点**（`op` ∈ `and`/`or`/`not`，含 `children`）与**叶子节点**（`field` + `cmp` [+ `value`]）。
- `not` 只有一个子节点。
- 深度上限 5（根为深度 1），节点总数上限 50。
- 空树 = 无筛选，返回「全部可发联系人」这一明确语义，由调用方声明；分群页面禁止保存空树。

## 3. 字段白名单

| field | 语义 | 允许操作符 | 值类型 |
|---|---|---|---|
| `status` | 联系人状态 | `eq` / `ne` / `in` | 字符串 / 字符串数组 |
| `source` | 来源 | `eq` / `ne` / `in` | 字符串 / 字符串数组 |
| `tags` | 标签数组 | `contains` / `not_contains` | 单个标签字符串 |
| `subscribed_at` | 订阅时刻 | `before_days` / `within_days` / `is_set` | 整数天 / 无 |
| `last_activity_at` | 最近活跃 | `before_days` / `within_days` / `is_set` / `is_not_set` | 整数天 / 无 |
| `attr.<key>` | 联系人属性 JSONB | `eq` / `ne` / `in` / `contains` | 标量 / 数组 / 字符串 |
| `list` | 列表成员 | `in` / `not_in` | 列表 ID（uint64）数组 |
| `event.open` | 打开事件 | `within_days_count` | `{days, min}` |
| `event.click` | 点击事件 | `within_days_count` | `{days, min}` |

- `attr.<key>` 的 `<key>` 限定正则 `^[a-zA-Z][a-zA-Z0-9_]{0,39}$`，整体字段名长度 ≤ 48。
- 未在白名单内的字段（如 `event.reply`、任意前缀）一律拒绝。
- 事件类按 `mail_campaign_events` 聚合到 `contact_id`（campaign 维度不参与，代表全部营销事件）。

## 4. 编译规则

- 只生成参数化条件：字段名来自白名单常量，值一律进 `?` 占位参数；**禁止任何字符串拼值**。
- 表达式复用 `pkg/datarule`？否：其字段集合不覆盖本模块事件聚合，另建纯函数编译器，避免给通用包塞业务字段。
- 编译产物：

```go
type ContactQuery struct {
    SQL  string   // 形如 "status = ? AND tags @> ?::text[] AND ( ... )"
    Args []any
}
```

- 存储 / 写入时 PostgreSQL 原生 `jsonb`（`condition_json`）。JSON 只在 service 内用 `pkg/jsonx`（本模块统一 import 别名 `json "go_wp/pkg/jsonx"`）解析。
- 事件类子树编译为半连接子查询：
  `contact_id IN (SELECT contact_id FROM mail_campaign_events WHERE event_type = ? AND create_time >= ? GROUP BY contact_id HAVING COUNT(*) >= ?)`。
- `list` 类编译为半连接：`id IN (SELECT contact_id FROM mail_list_members WHERE list_id IN (?) AND status = 'active')`。
- `attr` 类：`attributes ->> ? = ?`（GORM 传占位参数），`contains` 用 `attributes -> ? @> ?::jsonb`。
- 超深/超节点/非法字段/非法操作符/超长值 → 返回明确业务错误（`MailErrSegmentConditionInvalid`），不落库。

## 5. 索引方案

| 用途 | 索引 |
|---|---|
| 状态 + 标签组合 | `idx_mail_contacts_status`（已有）、`idx_mail_contacts_tags` GIN（已有） |
| 事件聚合（近 N 天） | `idx_mail_campaign_events_contact_time (contact_id, event_type, create_time)` |
| 列表成员 | `mail_list_members(list_id, status)` + `(contact_id, status)` |
| 属性查询 | 默认无 GIN（属性可枚举度低）；量大且确有 attr 查询时再加 `GIN (attributes jsonb_path_ops)`，由设计评审决定 |

## 6. 性能预期（10 万联系人）

- 纯属性/状态筛选：单表 count 预期 < 150ms（顺序扫描或状态索引）。
- 含事件半连接：依赖 `(contact_id, event_type, create_time)` 索引，预期 < 800ms。
- 预览请求：3 秒语句超时（`statement_timeout`）+ 页面级限流，超时返回「条件过复杂，请简化」。

## 7. EXPLAIN 实测记录

- 本地夹具在 `public/test/mail/feature/segment_condition_explain_test.go` 中以 10 万行合成数据执行 `EXPLAIN (ANALYZE, BUFFERS)`，打印计划与耗时，断言耗时 < 3s。
- 空库环境无真实 10 万行时，该用例退化为计划形态断言（存在索引扫描/半连接节点），不造「假通过」。

## 8. 迁移与兼容

- 开发阶段不做兼容：`mail_campaigns.target_tags` 直接删除，由 `segment_id` + `mail_campaign_recipients` 快照替代。
- 自动化旧结构化条件向条件树迁移，旧形状删除（第二次改动集中处理）。

## 9. 安全

- 所有值参数化；字段名正则 + 白名单双校验。
- 深度/节点数/值长度上限，避免恶意树拖垮数据库。
- 预览端点限流 + 语句超时；错误不泄漏内部 SQL。
