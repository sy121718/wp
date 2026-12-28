# public 目录索引

## 结构与系统数据

- [schema](schema/README.md) 是结构唯一来源。全局对象在 `base.sql`，单表文件在 `tables/`，按 `-- @phase pre|ddl|constr|idx|fk|comment|data` 分段。权限、资源、字典和默认配置放对应表的 data 段，系统数据的装载顺序见 [order.txt](schema/order.txt)。[defaults.sql](schema/defaults.sql) 在没有工程时创建默认工程，并按工程补齐默认内容模板。
- [schema.Apply](schema/schema.go) 负责装载与基线核对。空库在同一事务内建表并记录 `sys_baseline`。已有库摘要不符时停止，不能通过重放建表脚本升级。现有库接入见[脚本说明](../scripts/README.md)和[数据库与 RLS 技能](../.agents/skills/database-and-rls/SKILL.md)。业务数据不放入结构文件。
- [lang](lang/) 的 `{zh-CN,en-US}/<module>.json` 是系统词条默认源。分组与 `modulekit.Manifest.I18nShards` 对齐，按 key 排序。嵌入后由 `pkg/i18n.SyncDefaults` 同步，结构文件不写词条 INSERT。升级与恢复见[取词升级手册](../docs/i18n-l10n-upgrade.md)。

## 资产与测试

- `/static` 是[复合资源出口](../internal/templates/static_embed.go)。修改源码先查[模板与前端目录](../internal/templates/CLAUDE.md)，不要把 `public/static` 当作公共 UI 源。
- [发布根](../pkg/publish/root.go) 由 `GO_WP_ARTIFACT_ROOT` 指定，默认 `public/runtime/artifacts`。激活路径在该根的 `public/active` 下。发布产物不手改。
- [test](test/CLAUDE.md) 包含 feature、架构门禁、真实渲染和浏览器用例，生产代码不得导入。
