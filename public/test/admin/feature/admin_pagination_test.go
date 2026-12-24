package feature

import (
	"fmt"
	adminmodel "go_wp/internal/module/admin/model"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/public/test/support"
)

func TestAdminPageOverflowUsesReturnedRows(t *testing.T) {
	svc := adminservice.NewService(support.NewMigratedPGTestDB(t))
	ctx := t.Context()
	res, err := svc.MenuPage(ctx, 9999999, 7, "")
	if err != nil {
		t.Fatal(err)
	}
	pg := res.Pagination
	if pg.Total != res.Total || !pg.HasPrev || pg.HasNext || pg.Page != pg.Pages || len(res.Rows) < pg.End-pg.Start+1 || int64(pg.End) != pg.Total {
		t.Fatalf("资源根节点总数、末页和实际范围不一致 %+v，实际 %d 行", pg, len(res.Rows))
	}
	for range 3 {
		svc.RecordAudit(ctx, admindto.AuditLogRecord{Method: "GET", Path: "/admin/test-pagination", Module: "pager-regression", StatusCode: 200})
	}
	audit := svc.AuditReport(ctx, &admindto.AuditReportQuery{AuditLogQuery: admindto.AuditLogQuery{Module: "pager-regression", Page: "99", Limit: "2"}})
	if audit.OpsFailed || audit.InvalidIDs {
		t.Fatalf("审计日志加载失败：%+v", audit)
	}
	rows := audit.Ops.Page
	if len(audit.Ops.Rows) != 1 || rows.Total != 3 || rows.Page != 2 || rows.Start != 3 || rows.End != 3 || rows.PrevPage != 1 || rows.HasNext {
		t.Fatalf("审计行和窗口不一致 %+v", rows)
	}
}

func TestAdminRoleChoicesBeyondFiveThousand(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := adminservice.NewService(db)
	roles := make([]adminmodel.RoleEntity, 5001)
	for i := range roles {
		code := fmt.Sprintf("pager_%05d", i)
		roles[i] = adminmodel.RoleEntity{RoleCode: code, RoleName: code, Status: 1, SortOrder: 10000 + i}
	}
	roles[5000].Status = 0
	if err := db.CreateInBatches(&roles, 500).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := svc.RoleChoices(t.Context(), []admindto.AdminRoleListItem{{RoleCode: "pager_05000"}, {RoleCode: "pager_missing"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 5002 || rows[len(rows)-1] != (admindto.AdminRoleChoice{Code: "pager_missing", Checked: true, Missing: true}) {
		t.Fatal("未保留失效绑定")
	}
	for i, row := range rows {
		if row.Code == "pager_05000" {
			if i < 5000 || row.Status != 0 || !row.Checked || row.Missing || row.Name != row.Code {
				t.Fatalf("停用角色状态错误 %+v", row)
			}
			return
		}
	}
	t.Fatal("最后一项被截断")
}
