package pageservice

import (
	"context"
	"errors"
	"testing"
	"time"

	pagedto "go_wp/internal/module/page/dto"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	publish "go_wp/pkg/publish"
)

type stubSitesReader struct {
	projectcontract.SiteReader
	sites []projectcontract.SiteResp
	err   error
}

func (s stubSitesReader) ListSites(_ context.Context, _ string) ([]projectcontract.SiteResp, error) {
	return s.sites, s.err
}

type stubSiteFilesProject struct {
	projectcontract.ProjectReader
	langs []string
}

func (s stubSiteFilesProject) EnabledLangs(_ context.Context, _ string) ([]string, error) {
	return s.langs, nil
}

func (s stubSiteFilesProject) Detail(_ context.Context, _ *projectcontract.DetailReq) (*projectcontract.ProjectResp, error) {
	return &projectcontract.ProjectResp{}, nil
}

func (s stubSiteFilesProject) DefaultLocale(_ context.Context, _ string) (string, error) {
	return "zh-CN", nil
}

func (s stubSiteFilesProject) SiteLangURLMode(_ context.Context, _ string) (string, error) {
	return "", nil
}

type stubSiteFilesRoutes struct {
	pubcontract.PublicationService
	refreshed []string
	scheduled []string
}

func (s *stubSiteFilesRoutes) RefreshSiteFiles(_ context.Context, _, _, dir string, _ []string, _, _, _, _ string) error {
	s.refreshed = append(s.refreshed, dir)
	return nil
}

func (s *stubSiteFilesRoutes) ScheduleRefreshSiteFiles(_ context.Context, _, _, dir string, _ []string, _, _, _, _ string) {
	s.scheduled = append(s.scheduled, dir)
}

func TestRedirectRecordKeyPreventsDualSiteOverwrite(t *testing.T) {
	now := time.Now().UTC()
	recs := make(map[string]*redirectRecord)
	order := make([]string, 0, 2)

	rows := []*redirectRecord{
		{
			siteID:     "11111111-1111-1111-1111-111111111111",
			sourcePath: "/old",
			targetPath: "/new-a",
			statusCode: 301,
			effective:  true,
			enabled:    true,
			updatedAt:  now,
		},
		{
			siteID:     "22222222-2222-2222-2222-222222222222",
			sourcePath: "/old",
			targetPath: "/new-b",
			statusCode: 302,
			effective:  true,
			enabled:    false,
			updatedAt:  now,
		},
	}
	for _, r := range rows {
		key := redirectRecordKey(r.siteID, r.sourcePath)
		recs[key] = r
		order = append(order, key)
	}
	if len(recs) != 2 || len(order) != 2 {
		t.Fatalf("双站同路径不应互相覆盖: len(recs)=%d len(order)=%d", len(recs), len(order))
	}

	itemA := buildRedirectItem(recs, order[0], nil)
	itemB := buildRedirectItem(recs, order[1], nil)
	if itemA.SourcePath != "/old" || itemA.TargetPath != "/new-a" || itemA.StatusCode != 301 || !itemA.Enabled {
		t.Fatalf("站点 A 重定向结果异常: %+v", itemA)
	}
	if itemB.SourcePath != "/old" || itemB.TargetPath != "/new-b" || itemB.StatusCode != 302 || itemB.Enabled {
		t.Fatalf("站点 B 重定向结果异常: %+v", itemB)
	}
}

func TestResolveRedirectTailIsolatesSites(t *testing.T) {
	siteA := "11111111-1111-1111-1111-111111111111"
	siteB := "22222222-2222-2222-2222-222222222222"
	recs := map[string]*redirectRecord{
		redirectRecordKey(siteA, "/a"): {siteID: siteA, sourcePath: "/a", targetPath: "/b", effective: true},
		redirectRecordKey(siteA, "/b"): {siteID: siteA, sourcePath: "/b", targetPath: "/c", effective: true},
		// 站点 B 刻意制造反向跳转 /b -> /a，不应干扰站点 A 的链路判断。
		redirectRecordKey(siteB, "/b"): {siteID: siteB, sourcePath: "/b", targetPath: "/a", effective: true},
		// 站点 A 内部闭环用例
		redirectRecordKey(siteA, "/x"): {siteID: siteA, sourcePath: "/x", targetPath: "/y", effective: true},
		redirectRecordKey(siteA, "/y"): {siteID: siteA, sourcePath: "/y", targetPath: "/x", effective: true},
	}

	tail, err := resolveRedirectTail(recs, siteA, "/a", "/b")
	if err != nil {
		t.Fatalf("跨站隔离失败，误判为环或报错: %v", err)
	}
	if tail != "/c" {
		t.Fatalf("站点 A /a -> /b -> /c 预期终跳 /c，实际 %q", tail)
	}

	itemA := buildRedirectItem(recs, redirectRecordKey(siteA, "/a"), nil)
	if !itemA.MultiHop || itemA.Loop || itemA.FinalPath != "/c" {
		t.Fatalf("站点 A /a buildRedirectItem 异常: %+v", itemA)
	}

	if _, err := resolveRedirectTail(recs, siteA, "/x", "/y"); !errors.Is(err, ErrRedirectLoop) {
		t.Fatalf("同站闭环应返回 ErrRedirectLoop，实际 %v", err)
	}
	itemLoop := buildRedirectItem(recs, redirectRecordKey(siteA, "/x"), nil)
	if !itemLoop.Loop {
		t.Fatalf("同站闭环 item.Loop 应为 true: %+v", itemLoop)
	}
}

func TestScheduleSiteFilesRefreshUsesPerSiteSpaceRoot(t *testing.T) {
	siteA := "11111111-1111-1111-1111-111111111111"
	siteB := "22222222-2222-2222-2222-222222222222"
	routes := &stubSiteFilesRoutes{}
	svc := &Service{
		project: stubSiteFilesProject{langs: []string{"zh-CN"}},
		routes:  routes,
		sites: stubSitesReader{sites: []projectcontract.SiteResp{
			{ID: siteA},
			{ID: siteB},
		}},
	}
	svc.scheduleSiteFilesRefresh(context.Background(), "proj-1")

	wantA, err := publish.SpaceRoot(publish.ActiveRoot(), siteA)
	if err != nil {
		t.Fatalf("SpaceRoot(siteA) 失败: %v", err)
	}
	wantB, err := publish.SpaceRoot(publish.ActiveRoot(), siteB)
	if err != nil {
		t.Fatalf("SpaceRoot(siteB) 失败: %v", err)
	}
	if len(routes.scheduled) != 0 {
		t.Fatalf("有 SiteReader 时不应走工程级去抖调度，实际 scheduled=%v", routes.scheduled)
	}
	if len(routes.refreshed) != 2 || routes.refreshed[0] != wantA || routes.refreshed[1] != wantB {
		t.Fatalf("预期逐站刷新 [%s, %s]，实际 %v", wantA, wantB, routes.refreshed)
	}

	// s.sites == nil 时退回工程级调用
	fallbackRoutes := &stubSiteFilesRoutes{}
	fallbackSvc := &Service{
		project: stubSiteFilesProject{langs: []string{"zh-CN"}},
		routes:  fallbackRoutes,
	}
	fallbackSvc.scheduleSiteFilesRefresh(context.Background(), "proj-1")
	if len(fallbackRoutes.scheduled) != 1 || fallbackRoutes.scheduled[0] != publish.ActiveRoot() {
		t.Fatalf("s.sites == nil 时应退回 publish.ActiveRoot() 调度，实际 scheduled=%v refreshed=%v",
			fallbackRoutes.scheduled, fallbackRoutes.refreshed)
	}
}

func TestRedirectSiteLookupFailure(t *testing.T) {
	failed := errors.New("获取站点失败")
	svc := &Service{sites: stubSitesReader{err: failed}}
	if _, err := svc.ListRedirects(context.Background(), &pagedto.RedirectListReq{ProjectID: "p1"}); !errors.Is(err, failed) {
		t.Fatalf("站点查询失败未传递，得到 %v", err)
	}
	if _, err := svc.redirectWriteSite(context.Background(), "p1", ""); !errors.Is(err, failed) {
		t.Fatalf("未阻止缺少站点的写入，得到 %v", err)
	}
}
