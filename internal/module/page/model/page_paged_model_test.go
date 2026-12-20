package pagemodel_test

import (
	"context"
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

	rows, total, err := f.m.ListPaged(ctx, versionProject, "", "", nil, 10, 10)
	if err != nil {
		t.Fatalf("ListPaged 失败: %v", err)
	}
	if total != 25 || len(rows) != 10 {
		t.Fatalf("分页结果不符：total=%d len=%d", total, len(rows))
	}
	if rows[0].DraftPath != "/p/o" {
		t.Fatalf("第二页应按 update_time 倒序，首行实际 %q", rows[0].DraftPath)
	}

	rows, total, err = f.m.ListPaged(ctx, versionProject, "", "/p/a", nil, 0, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].DraftPath != "/p/a" {
		t.Fatalf("关键词过滤不符：total=%d rows=%v err=%v", total, rows, err)
	}

	_, total, err = f.m.ListPaged(ctx, versionProject, "", "", []string{"stale"}, 0, 20)
	if err != nil || total != 5 {
		t.Fatalf("stale 状态过滤应得 5 条，实际 total=%d err=%v", total, err)
	}
}
