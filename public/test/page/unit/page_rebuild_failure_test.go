package unit

import (
	"context"
	"testing"
	"time"

	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
)

func TestListStalePagesCarriesRebuildFailure(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/stale-rebuild-fail", pageDocument)

	model := pagemodel.NewPageModel(db)
	failedAt := time.Now().Add(-3 * time.Minute)
	if err := model.MarkRebuildFailure(ctx, projectID, page.ID, "build", failedAt); err != nil {
		t.Fatalf("记录重建失败失败: %v", err)
	}

	res, err := svc.ListStalePages(ctx, &pagedto.StalePageListReq{ProjectID: projectID, Limit: 20})
	if err != nil {
		t.Fatalf("读取待重建清单失败: %v", err)
	}
	got := findStale(res.Pages, page.ID)
	if got == nil {
		t.Fatalf("新建页面应出现在待重建清单里（清单共 %d 条）", len(res.Pages))
	}
	if got.RebuildFailedStage != "build" {
		t.Errorf("失败阶段应带出 build，实际 %q", got.RebuildFailedStage)
	}
	if got.RebuildFailedAt == nil {
		t.Fatal("失败时刻应带出（界面上靠它判断「这失败是刚发生的还是很久以前」）")
	}
	if diff := got.RebuildFailedAt.Time().Sub(failedAt); diff > time.Second || diff < -time.Second {
		t.Errorf("失败时刻偏差过大：%v", diff)
	}

	if err := model.ClearRebuildFailure(ctx, projectID, page.ID); err != nil {
		t.Fatalf("清除失败痕迹失败: %v", err)
	}
	res, err = svc.ListStalePages(ctx, &pagedto.StalePageListReq{ProjectID: projectID, Limit: 20})
	if err != nil {
		t.Fatalf("再次读取待重建清单失败: %v", err)
	}
	got = findStale(res.Pages, page.ID)
	if got == nil {
		t.Fatal("页面仍应待重建（清失败痕迹不代表重建完成了）")
	}
	if got.RebuildFailedStage != "" || got.RebuildFailedAt != nil {
		t.Errorf("清空后不应再带出失败痕迹：stage=%q at=%v", got.RebuildFailedStage, got.RebuildFailedAt)
	}
}

func TestMarkRebuildFailureRequiresScope(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/stale-scope", pageDocument)

	model := pagemodel.NewPageModel(db)
	if err := model.MarkRebuildFailure(ctx, "  ", page.ID, "plan", time.Now()); err == nil {
		t.Fatal("缺 project_id 应报错（否则业务角色下静默 0 行）")
	}
	if err := model.ClearRebuildFailure(ctx, "", page.ID); err == nil {
		t.Fatal("缺 project_id 应报错")
	}
}

func findStale(pages []pagedto.StalePageResp, id string) *pagedto.StalePageResp {
	for i := range pages {
		if pages[i].ID == id {
			return &pages[i]
		}
	}
	return nil
}

func TestRebuildStaleSelectionUsesListFilter(t *testing.T) {
	db, svc, _, pid := newPageService(t)
	ctx := t.Context()
	a := createPage(t, svc, pid, "/alpha-one", pageDocument)
	b := createPage(t, svc, pid, "/beta-two", pageDocument)
	m := pagemodel.NewPageModel(db)
	for _, id := range []string{a.ID, b.ID} {
		if err := m.MarkRebuildFailure(ctx, pid, id, "build", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	list := func(kw string) *pagedto.StalePageListResp {
		t.Helper()
		rows, err := svc.ListStalePages(ctx, &pagedto.StalePageListReq{ProjectID: pid, Keyword: kw, Paged: true})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := list("ALPHA"); rows.Total != 1 || len(rows.Pages) != 1 || rows.Pages[0].ID != a.ID {
		t.Fatalf("列表筛选错误 %+v", rows)
	}
	if rows := list("/%"); rows.Total != 0 {
		t.Fatalf("百分号必须按字面量匹配 %+v", rows)
	}
	for _, bad := range []pagedto.PagesStaleRebuildFormReq{{ProjectID: pid, Keyword: "alpha", IDs: []string{a.ID, b.ID}}, {ProjectID: pid}, {ProjectID: pid, IDs: []string{a.ID}, All: true}, {ProjectID: "unknown", All: true}} {
		if _, err := svc.RebuildStaleSelection(ctx, &bad); err == nil {
			t.Fatalf("越界或不明确的选择必须拒绝 %+v", bad)
		}
	}
	if rows := list("/"); rows.Total != 2 {
		t.Fatalf("无效选择不应发生部分处理 %+v", rows)
	}
	n, err := svc.RebuildStaleSelection(ctx, &pagedto.PagesStaleRebuildFormReq{ProjectID: pid, Keyword: "ALPHA", All: true})
	if err != nil || n != 1 {
		t.Fatalf("仅重建筛选内的一项 n=%d err=%v", n, err)
	}
	if rows := list("beta"); rows.Total != 1 || rows.Pages[0].RebuildFailedStage != "build" {
		t.Fatalf("筛选外的页面不可重建 %+v", rows)
	}
}

func TestNavigationPageTitlesRequireSiteAndActiveVersion(t *testing.T) {
	_, svc, _, pid := newPageService(t)
	page := createPage(t, svc, pid, "/site-menu", pageDocument)
	sid := defaultSiteIDOf(t, pid)
	ctx := t.Context()
	rows, err := svc.ListPageTitles(ctx, pid, sid)
	if err != nil || len(rows) != 1 || rows[0].ActivePath != nil {
		t.Fatalf("草稿不能提供公开路径 %+v %v", rows, err)
	}
	buildAndPublish(t, svc, page.ID)
	rows, err = svc.ListPageTitles(ctx, pid, sid)
	if err != nil || len(rows) != 1 || rows[0].ActivePath == nil || *rows[0].ActivePath != "/site-menu" {
		t.Fatalf("未返回实际发布路径 %+v %v", rows, err)
	}
	rows, err = svc.ListPageTitles(ctx, pid, "00000000-0000-4000-8000-000000000000")
	if err != nil || len(rows) != 0 {
		t.Fatalf("其他站点不应取得页面 %+v %v", rows, err)
	}
}
