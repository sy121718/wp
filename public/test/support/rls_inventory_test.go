package support

import (
	"strings"
	"testing"
)

func TestNonProjectTablesRejectScopeDrift(t *testing.T) {
	db := NewMigratedPGTestDB(t)
	if _, err := verifyNonProjectTables(db); err != nil {
		t.Fatal(err)
	}
	for name, ddl := range map[string]string{
		"ai_expert":             "DROP INDEX idx_ai_expert_scope_name; CREATE UNIQUE INDEX idx_ai_expert_scope_name ON ai_expert (owner_id,project_id,name)",
		"ai_task_decision":      "ALTER TABLE ai_task_decision DROP CONSTRAINT fk_ai_task_decision_task, ADD CONSTRAINT fk_ai_task_decision_task FOREIGN KEY (task_id) REFERENCES ai_task(id)",
		"ai_memory_setting":     "ALTER TABLE ai_memory_setting ENABLE ROW LEVEL SECURITY",
		"sys_audit_logs":        "ALTER TABLE sys_audit_logs DISABLE TRIGGER trg_sys_audit_logs_append_only",
		"product_outbox_events": "DROP INDEX idx_product_outbox_pending; CREATE INDEX idx_product_outbox_pending ON product_outbox_events (id)",
	} {
		t.Run(name, func(t *testing.T) {
			tx := db.Begin()
			defer tx.Rollback()
			for _, stmt := range strings.Split(ddl, ";") {
				if err := tx.Exec(stmt).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := verifyNonProjectTables(tx); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("未正确定位范围变化 %v", err)
			}
		})
	}
}
