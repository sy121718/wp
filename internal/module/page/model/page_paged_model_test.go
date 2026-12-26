package pagemodel_test

import (
	"context"
	"gorm.io/gorm"
	"testing"
	"time"

	pagemodel "go_wp/internal/module/page/model"
)

func TestListPagedPaginationAndStatusFilter(t *testing.T) {
	f := newVersionFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 0; i < 25; i++ {
		status := false
		if i%5 == 0 {
			status = true
		}
		if err := f.db.Exec(`INSERT INTO pages
			(id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
			VALUES (gen_random_uuid(), ?, ?, 'home', 'none', ?, '{"root":[]}'::jsonb, 1, ?, ?, ?)`,
			versionProject, versionSite, "/p/"+string(rune('a'+i)), status, now.Add(time.Duration(i)*time.Second), now.Add(time.Duration(i)*time.Second)).Error; err != nil {
			t.Fatalf("造页面失败: %v", err)
		}
	}
	f.m = pagemodel.NewPageModel(f.db)
	query := func(siteID, keyword string, statuses []string, offset, limit int) (rows []pagemodel.PageEntity, total int64, err error) {
		filter := pagemodel.PageFilter{ProjectID: versionProject, SiteID: siteID, Keyword: keyword, Statuses: statuses}
		err = f.m.TransactionScoped(ctx, versionProject, func(tx *gorm.DB) error {
			var e error
			total, e = f.m.CountPagesTx(tx, filter)
			if e != nil {
				return e
			}
			rows, e = f.m.ListPagesTx(tx, filter, offset, limit)
			return e
		})
		return
	}

	rows, total, err := query("", "", nil, 10, 10)
	if err != nil {
		t.Fatalf("ListPaged 失败: %v", err)
	}
	if total != 25 || len(rows) != 10 {
		t.Fatalf("分页结果不符：total=%d len=%d", total, len(rows))
	}
	if rows[0].DraftPath != "/p/o" {
		t.Fatalf("第二页应按 update_time 倒序，首行实际 %q", rows[0].DraftPath)
	}

	rows, total, err = query("", "/p/a", nil, 0, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].DraftPath != "/p/a" {
		t.Fatalf("关键词过滤不符：total=%d rows=%v err=%v", total, rows, err)
	}

	_, total, err = query("", "", []string{"stale"}, 0, 20)
	if err != nil || total != 5 {
		t.Fatalf("stale 状态过滤应得 5 条，实际 total=%d err=%v", total, err)
	}

	// 验证按 SiteID 过滤（BUG-294）：插入另一个站点页面的记录不应混入原站点查询。
	otherSite := "22222222-2222-2222-2222-222222222299"
	if err := f.db.Exec(`INSERT INTO sites (id, project_id, code, name, is_default, status) VALUES (?, ?, 'sub-list', '副站', false, 'active')`, otherSite, versionProject).Error; err != nil {
		t.Fatalf("造副站失败: %v", err)
	}
	if err := f.db.Exec(`INSERT INTO pages
		(id, project_id, site_id, kind, content_target_type, draft_path, draft_document, draft_version, stale, create_time, update_time)
		VALUES (gen_random_uuid(), ?, ?, 'home', 'none', '/p/sub-only', '{"root":[]}'::jsonb, 1, false, ?, ?)`,
		versionProject, otherSite, now.Add(time.Minute), now.Add(time.Minute)).Error; err != nil {
		t.Fatalf("造副站页面失败: %v", err)
	}
	rows, total, err = query(otherSite, "", nil, 0, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].DraftPath != "/p/sub-only" {
		t.Fatalf("按副站过滤不符：total=%d rows=%v err=%v", total, rows, err)
	}
	allSub, err := f.m.ListAllForSite(ctx, versionProject, otherSite, "")
	if err != nil || len(allSub) != 1 || allSub[0].DraftPath != "/p/sub-only" {
		t.Fatalf("ListAllForSite 按副站过滤不符：len=%d err=%v", len(allSub), err)
	}
}
