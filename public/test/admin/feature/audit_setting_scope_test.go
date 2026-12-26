package feature

import (
	"go_wp/pkg/pagination"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/public/test/support"
)

func TestSettingAuditProjectAndGlobalScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	a, b := uuid.NewString(), uuid.NewString()
	logs := adminmodel.NewAuditLogModel(db)
	for name, pid := range map[string]*string{"scopeGlobal": nil, "scopeA": &a, "scopeB": &b} {
		row := adminmodel.SettingAuditLogEntity{ID: uuid.NewString(), ProjectID: pid, Module: name, SettingKey: "scope", OperatorName: name, CreateTime: time.Now()}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, project string
		want          []string
	}{
		{"A", a, []string{"scopeA", "scopeGlobal"}},
		{"B", b, []string{"scopeB", "scopeGlobal"}},
		{"all", "", []string{"scopeA", "scopeB", "scopeGlobal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, total, err := logs.ListSettingAudits(ctx, adminmodel.SettingAuditQueryFilter{ProjectID: tc.project}, pagination.ByPage(1, 10))
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, row := range rows {
				keys = append(keys, row.Module)
			}
			slices.Sort(keys)
			summary, err := logs.Summary(ctx, tc.project)
			if err != nil {
				t.Fatal(err)
			}
			mods, err := logs.ListSettingModules(ctx, tc.project)
			if err != nil {
				t.Fatal(err)
			}
			names, err := logs.ListSettingOperators(ctx, tc.project)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(keys, tc.want) || !slices.Equal(mods, tc.want) || !slices.Equal(names, tc.want) || total != int64(len(tc.want)) || summary.SettingTotal != total {
				t.Fatalf("期望 %v，记录=%v 模块=%v 操作人=%v 总数=%d 摘要=%d", tc.want, keys, mods, names, total, summary.SettingTotal)
			}
		})
	}
}
