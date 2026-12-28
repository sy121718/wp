package support

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// NonProjectRLSTables 供三处独立巡检核对控制面与跨工程队列。
// 只有表名、工程字段、归属列和关键约束均与实际职责相符时才允许排除。
// 任何新表默认按工程表检查，已接入（包括部分接入）RLS 的表必须退出这里。
func NonProjectRLSTables(t *testing.T, db *gorm.DB) map[string]string {
	t.Helper()
	verified, err := verifyNonProjectTables(db)
	if err != nil {
		t.Fatal(err)
	}
	return verified
}

func verifyNonProjectTables(db *gorm.DB) (map[string]string, error) {
	type contract struct {
		project  string
		columns  []string
		evidence string
		reason   string
	}
	const personal = "owner_id:bigint"
	const site = "site_id:character varying(64)"
	const scope = "character varying(64)"
	expected := map[string]contract{
		"ai_expert":             {scope, []string{personal, site}, "unique:owner_id,project_id,site_id,lower(name::text)", "个人专家以本人、工程、站点和名称唯一"},
		"ai_memory":             {scope, []string{personal, site, "memory_key:character varying(80)"}, "primary:owner_id,project_id,site_id,category,memory_key", "个人记忆按本人、工程、站点、类别和键隔离"},
		"ai_memory_setting":     {scope, []string{personal, site}, "primary:owner_id,project_id,site_id", "记忆偏好按本人、工程、站点隔离"},
		"ai_schedule":           {scope, []string{personal, site}, "index:owner_id,project_id,site_id", "跨工程领取到期计划，个人管理限定本人、工程及站点"},
		"ai_tool_reuse":         {scope, []string{personal, site}, "primary:owner_id,project_id,site_id,tool_key", "个人工具提议按本人、工程、站点和工具隔离"},
		"ai_access_token":       {scope, []string{"user_id:bigint"}, "unique:token_hash", "进入工程前按全局令牌摘要鉴权，工程为可选授权范围"},
		"ai_pending_action":     {scope, []string{"user_id:bigint", site, "session_id:bigint"}, "unique:action_uid", "按唯一操作编号定位，确认时核验发起人与会话"},
		"ai_task":               {scope, []string{personal, site}, "index:owner_id,status,update_time", "个人工作台按所有者取任务，可不绑定工程"},
		"ai_task_decision":      {scope, []string{"actor_id:bigint", site, "task_id:uuid"}, "FOREIGN KEY (task_id) REFERENCES ai_task(id) ON DELETE CASCADE", "决定绑定操作者并引用任务，工程为操作上下文"},
		"domain_claims":         {"uuid?", []string{"domain:text", "purpose:text"}, "primary:domain", "平台管理域名与访客域名全局排他，工程可空"},
		"sys_audit_logs":        {"uuid?", []string{"operator_id:bigint"}, "BEFORE DELETE OR UPDATE FOR EACH ROW master_data_changes_append_only", "全平台追加审计，工程仅作筛选"},
		"product_outbox_events": {"uuid", []string{"entity_type:text", "entity_id:text", "dependency_key:text"}, "index:id WHERE (processed_time IS NULL)", "商品失效事件随业务事务写入，按未处理状态跨工程领取"},
	}

	type row struct {
		Name     string
		Project  string
		Columns  string
		Evidence string
		HasRLS   bool `gorm:"column:has_rls"`
	}
	// 只核对实际定义。触发器位图 27 为 ROW(1) + BEFORE(2) + DELETE(8) + UPDATE(16)。
	var rows []row
	if err := db.Raw(`
        SELECT c.relname AS name, format_type(a.atttypid,a.atttypmod) || CASE WHEN a.attnotnull THEN '' ELSE '?' END AS project,
               (SELECT string_agg(x.attname || ':' || format_type(x.atttypid,x.atttypmod), ',')
                  FROM pg_attribute x WHERE x.attrelid=c.oid AND x.attnum>0 AND NOT x.attisdropped AND x.attnotnull) AS columns,
               array_to_string(ARRAY(
                 SELECT CASE WHEN k.indisprimary THEN 'primary:' WHEN k.indisunique THEN 'unique:' ELSE 'index:' END ||
                        array_to_string(ARRAY(SELECT pg_get_indexdef(k.indexrelid,i,true) FROM generate_series(1,k.indnkeyatts) i), ',') ||
                        COALESCE(' WHERE ' || pg_get_expr(k.indpred,k.indrelid), '')
                   FROM pg_index k WHERE k.indrelid=c.oid AND k.indisvalid AND k.indisready
                 UNION ALL SELECT pg_get_constraintdef(oid) FROM pg_constraint
                  WHERE conrelid=c.oid AND contype='f' AND convalidated AND confrelid='public.ai_task'::regclass
                 UNION ALL SELECT 'BEFORE DELETE OR UPDATE FOR EACH ROW master_data_changes_append_only'
                   FROM pg_trigger WHERE tgrelid=c.oid AND tgenabled IN ('O','A')
                    AND tgtype=27 AND tgqual IS NULL AND tgfoid='public.master_data_changes_append_only()'::regprocedure
               ), '|') AS evidence,
               c.relrowsecurity OR c.relforcerowsecurity OR EXISTS(SELECT 1 FROM pg_policy WHERE polrelid=c.oid) AS has_rls
          FROM pg_class c JOIN pg_namespace n ON c.relnamespace=n.oid
          JOIN pg_attribute a ON a.attrelid=c.oid AND a.attname='project_id' AND NOT a.attisdropped
         WHERE n.nspname=current_schema() AND c.relkind='r' AND NOT c.relispartition`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	verified := map[string]string{}
	for _, r := range rows {
		spec, ok := expected[r.Name]
		if !ok {
			continue
		}
		if r.HasRLS || r.Project != spec.project || !slices.Contains(strings.Split(r.Evidence, "|"), spec.evidence) {
			return nil, fmt.Errorf("%s 的 RLS、工程范围或约束 %s 已变化，请重新核实 %s", r.Name, spec.evidence, spec.reason)
		}
		for _, col := range spec.columns {
			if !slices.Contains(strings.Split(r.Columns, ","), col) {
				return nil, fmt.Errorf("%s 缺少非空归属列 %s", r.Name, col)
			}
		}
		verified[r.Name] = spec.reason
		delete(expected, r.Name)
	}
	for name := range expected {
		return nil, fmt.Errorf("未找到登记的基表或工程列 %s.project_id", name)
	}
	return verified, nil
}
