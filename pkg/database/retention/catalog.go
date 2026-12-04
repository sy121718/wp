package retention

import (
	"time"
)

type CleanupKind string

const (
	CleanupDelete CleanupKind = "delete"

	CleanupNone CleanupKind = "none"

	CleanupOrphan CleanupKind = "orphan"
)

type Declaration struct {
	Table string

	TimeColumn string

	Retain time.Duration

	Executor string

	Kind CleanupKind

	Note string
}

const (
	RetainPageRevisionDays = 90
	RetainArtifactDays     = 30
	RetainMailDays         = 180
)

var declarations = []Declaration{
	{
		Table: "page_views", TimeColumn: "viewed_at",
		Retain:   0,
		Executor: "analytics 每日任务（PurgeExpiredViews）",
		Kind:     CleanupDelete,
		Note:     "**已按月分区**（迁移 173，按 viewed_at）：时间窗查询走分区裁剪，过期数据可整块 DETACH 归档；保留期**按工程可配**（projects.analytics_retention_days，默认 90 天，0=不清理），因此本行不给固定天数。这是全库唯一由访客浏览器写入的表",
	},
	{
		Table: "inventory_stock_movements", TimeColumn: "create_time",
		Retain:   0,
		Executor: "（未接入）",
		Kind:     CleanupNone,
		Note:     "**已按月分区**（迁移 173）：将来定下保留期后，清理方式是整块 DETACH 归档而不是逐行删。库存流水是账实相符的依据，属于合规留档 —— 保留期需要业务确认（通常数年），工程侧不应单方面决定删除，因此显式声明不清理而不是留空",
	},
	{
		Table: "mail_campaign_events", TimeColumn: "create_time",
		Retain:   RetainMailDays * 24 * time.Hour,
		Executor: "mail 每日任务（PurgeRetention，先固化汇总再删）",
		Kind:     CleanupDelete,
		Note:     "删除前把「全部事件已过期」的活动的打开/点击数固化到 mail_campaigns（open_count / click_count），报表因此不会因清理而变空",
	},
	{
		Table: "mail_logs", TimeColumn: "create_time",
		Retain:   RetainMailDays * 24 * time.Hour,
		Executor: "mail 每日任务（PurgeRetention）",
		Kind:     CleanupDelete,
		Note:     "逐封发送留档；排障窗口远小于保留期",
	},
	{
		Table: "master_data_changes", TimeColumn: "create_time",
		Retain:   0,
		Executor: "（未接入）",
		Kind:     CleanupNone,
		Note:     "**已按月分区**（迁移 173，append-only 触发器建在父表上并自动下沉到分区）；字段级审计（迁移 111 的触发器在库层禁止 UPDATE/DELETE）；属于合规留档，保留期需业务确认",
	},
	{
		Table: "page_revisions", TimeColumn: "create_time",
		Retain:   RetainPageRevisionDays * 24 * time.Hour,
		Executor: "page 保存草稿时即时收敛 + 每日任务兜底",
		Kind:     CleanupDelete,
		Note:     "两个条件同时满足才删（超出每页 20 份 **且** 早于 90 天）：只按条数删会把刚存的版本删掉，编辑者最不能接受这一种",
	},
	{
		Table: "page_artifacts", TimeColumn: "create_time",
		Retain:   RetainArtifactDays * 24 * time.Hour,
		Executor: "page 每日任务（PurgeRetention → GarbageCollectArtifacts）",
		Kind:     CleanupDelete,
		Note:     "保护集合（页面指针 / 每语言激活 / 路由指向）内的产物一律不回收；同 hash 仍被其他行引用时只标 gc_pending 不删文件；同一趟里清掉孤儿内容对象（IDX-016）",
	},
	{
		Table: "artifacts 磁盘目录", TimeColumn: "（随产物行）",
		Retain:   RetainArtifactDays * 24 * time.Hour,
		Executor: "page 每日任务（与产物行同一趟）",
		Kind:     CleanupDelete,
		Note:     "内容寻址目录 artifacts/<hash>/；删除失败只记日志，孤儿目录由反向对账（IDX-015）暴露",
	},
	{

		Table: "content_objects", TimeColumn: "create_time",
		Retain:   RetainArtifactDays * 24 * time.Hour,
		Executor: "page 每日任务（产物 GC 同一趟：GarbageCollectArtifacts → collectOrphanContentObjects，DryRun=false）",
		Kind:     CleanupDelete,
		Note:     "标记清除：标记 =「是否仍被现存产物行引用」（page_artifact_objects 闭包 + 注入的外部引用来源），只回收无标记对象；保留窗口与产物 GC 同口径（30 天，窗口内一律不回收）；闭包行随对象级联删除（迁移 204）。保留期给了天数但**真正的判据是引用关系**，时间只是安全窗",
	},
	{
		Table: "order_status_logs", TimeColumn: "create_time",
		Retain:   0,
		Executor: "（无需清理）",
		Kind:     CleanupNone,
		Note:     "订单流转链是订单详情的一部分，而订单本身不删除 —— 日志因此随订单存续；将来若支持订单归档，应与归档同步搬运而不是单独清理",
	},
	{
		Table: "sys_localization", TimeColumn: "",
		Retain:   0,
		Executor: "（无需清理）",
		Kind:     CleanupNone,
		Note:     "内容槽位译文按 (project_id, entity_type, entity_id, slot_path, lang) 寻址，实体删除与 Repeater 删项由 l10n.PurgeEntity/PurgeSlotPrefix 在同事务级联清理；草稿侧过期由审核入口替换。存量一致性用只读巡检 cmd/l10n-audit 查（完成度、孤儿槽位、残留伴随字段），不做时间驱动的自动删除",
	},

	{
		Table: "sys_l10n_job", TimeColumn: "update_time",
		Retain:   30 * 24 * time.Hour,
		Executor: "l10n 每小时任务（PurgeRetention）",
		Kind:     CleanupDelete,
		Note:     "AI 预译作业是运行记录：pending/running 参与活动唯一索引，必须保留；终态行（done/failed/skipped/canceled）只用于排障，保留 30 天后按工程分批删除，删除走 rls.InProjectScope 逐工程作用域",
	},

	{
		Table: "mail_automation_node_logs", TimeColumn: "create_time",
		Retain:   RetainMailDays * 24 * time.Hour,
		Executor: "mail 每日任务（PurgeRetention）",
		Kind:     CleanupDelete,
		Note:     "自动化流程逐节点一行（启用后增长最快）；定位是排障视图而非常年留档",
	},
	{
		Table: "product_ratings", TimeColumn: "create_time",
		Retain:   0,
		Executor: "（不清理）",
		Kind:     CleanupNone,
		Note:     "评分明细是**业务数据**（用户产生的内容），不是运行痕迹 —— 评分会进集合排序与最低评分筛选，按时间清理等于悄悄改变前台呈现",
	},

	{
		Table: "page_views_daily", TimeColumn: "day",
		Retain:   0,
		Executor: "（不清理）",
		Kind:     CleanupNone,
		Note:     "按天预聚合（DB-005 / IDX-010）：历史窗口的统计读数来源，删了报表就没了；体量可控（天数 × 路径数）",
	},
}

func Declarations() []Declaration {
	out := make([]Declaration, len(declarations))
	copy(out, declarations)
	return out
}

func DeclarationOf(table string) (Declaration, bool) {
	for _, d := range declarations {
		if d.Table == table {
			return d, true
		}
	}
	return Declaration{}, false
}
