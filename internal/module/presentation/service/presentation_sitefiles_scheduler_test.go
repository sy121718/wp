package presentationservice

import (
	"context"
	"testing"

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
