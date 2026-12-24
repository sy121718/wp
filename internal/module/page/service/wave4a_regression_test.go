package pageservice

import (
	"context"
	"testing"

	"go_wp/internal/builder/publish"
	pagemodel "go_wp/internal/module/page/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
)

// 编译期断言：*Service 实现 project 侧约定的单工程 i18n 失效端口（BUG-249）。
var _ interface {
	MarkStaleForI18nProject(ctx context.Context, projectID string) error
} = (*Service)(nil)

func TestWave4ALogPublishReceiptPendingNoWake(t *testing.T) {
	svc := &Service{convergeWake: make(chan struct{}, 1)}

	// 收敛例程内部调用 logPublishReceiptPending 不应向 convergeWake 投递自激唤醒信号（BUG-087）。
	svc.logPublishReceiptPending("1001", "未结案原因")
	select {
	case <-svc.convergeWake:
		t.Fatal("logPublishReceiptPending 不应向 convergeWake 发送 Wake 信号")
	default:
	}

	// 普通业务路径调用 keepPublishReceiptPending 仍应触发唤醒。
	svc.keepPublishReceiptPending("1001", "事务提交失败")
	select {
	case <-svc.convergeWake:
	default:
		t.Fatal("keepPublishReceiptPending 应向 convergeWake 发送 Wake 信号")
	}
}

type spySiteFilesCall struct {
	dir          string
	baseURL      string
	langs        []string
	defaultLang  string
	langMode     string
	sitemapMode  string
	notFoundHTML string
}

type spySiteFilesRoutes struct {
	pubcontract.PublicationService
	calls []spySiteFilesCall
}

func (s *spySiteFilesRoutes) RefreshSiteFiles(_ context.Context, _, baseURL, dir string, langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) error {
	s.calls = append(s.calls, spySiteFilesCall{
		dir:          dir,
		baseURL:      baseURL,
		langs:        langs,
		defaultLang:  defaultLang,
		langMode:     siteLangMode,
		sitemapMode:  sitemapMode,
		notFoundHTML: notFoundHTML,
	})
	return nil
}

type stubPerSiteProject struct {
	projectcontract.ProjectReader
	langs       []string
	defaultLang string
	settings    json.RawMessage
	mode        string
}

func (s stubPerSiteProject) EnabledLangs(_ context.Context, _ string) ([]string, error) {
	return s.langs, nil
}

func (s stubPerSiteProject) Detail(_ context.Context, _ *projectcontract.DetailReq) (*projectcontract.ProjectResp, error) {
	return &projectcontract.ProjectResp{Settings: s.settings}, nil
}

func (s stubPerSiteProject) DefaultLocale(_ context.Context, _ string) (string, error) {
	return s.defaultLang, nil
}

func (s stubPerSiteProject) SiteLangURLMode(_ context.Context, _ string) (string, error) {
	return s.mode, nil
}

func TestWave4AScheduleSiteFilesRefreshUsesPerSiteConfig(t *testing.T) {
	siteA := "11111111-1111-1111-1111-111111111111"
	siteB := "22222222-2222-2222-2222-222222222222"
	routes := &spySiteFilesRoutes{}
	svc := &Service{
		project: stubPerSiteProject{
			langs:       []string{"zh-CN", "en-US"},
			defaultLang: "zh-CN",
			mode:        "default_plain",
			settings:    json.RawMessage(`{"domain":"https://main.example.com","sitemapMode":"auto","notFoundHtml":"<p>main 404</p>"}`),
		},
		routes: routes,
		sites: stubSitesReader{sites: []projectcontract.SiteResp{
			{ID: siteA, IsDefault: true},
			{
				ID:            siteB,
				PrimaryDomain: "sub.example.com",
				DefaultLang:   "fr-FR",
				EnabledLangs:  []string{"fr-FR", "de-DE"},
				Settings:      json.RawMessage(`{"langURLMode":"all_prefix","sitemapMode":"manual","notFoundHtml":"<p>sub 404</p>"}`),
			},
		}},
	}
	svc.scheduleSiteFilesRefresh(context.Background(), "proj-1")

	if len(routes.calls) != 2 {
		t.Fatalf("预期刷新 2 个站点，实际 %d", len(routes.calls))
	}
	gotA, gotB := routes.calls[0], routes.calls[1]
	if gotA.baseURL != "https://main.example.com" || gotA.defaultLang != "zh-CN" || gotA.sitemapMode != "auto" || gotA.notFoundHTML != "<p>main 404</p>" {
		t.Fatalf("主站应回退工程级配置，实际 %+v", gotA)
	}
	if gotB.baseURL != "https://sub.example.com" || gotB.defaultLang != "fr-FR" || len(gotB.langs) != 2 || gotB.langs[0] != "fr-FR" || gotB.langMode != "all_prefix" || gotB.sitemapMode != "manual" || gotB.notFoundHTML != "<p>sub 404</p>" {
		t.Fatalf("副站应使用站点级独立域名/语言/模式/404 配置，实际 %+v", gotB)
	}
}

type stubStructureTemplatePort struct {
	pipeline.StructureTemplatePort
	docs map[string]json.RawMessage
}

func (s stubStructureTemplatePort) ResolveStructureDocument(_ context.Context, _, templateID string) ([]byte, error) {
	return s.docs[templateID], nil
}

type stubAppearanceSiteReader struct {
	projectcontract.SiteReader
	sites map[string]projectcontract.SiteResp
}

func (s stubAppearanceSiteReader) GetSite(_ context.Context, _, siteID string) (*projectcontract.SiteResp, error) {
	st, ok := s.sites[siteID]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func TestWave4APageDependencyKeysMergesSiteAppearance(t *testing.T) {
	siteID := "11111111-1111-1111-1111-111111111111"
	hdrTplID := "tpl-header-1"
	appearance := json.RawMessage(`{"headerTemplateId":"` + hdrTplID + `"}`)
	svc := &Service{
		sites: stubAppearanceSiteReader{sites: map[string]projectcontract.SiteResp{
			siteID: {ID: siteID, Appearance: appearance},
		}},
		structureTemplates: stubStructureTemplatePort{docs: map[string]json.RawMessage{
			hdrTplID: json.RawMessage(`{"settings":{},"root":[{"id":"n1","type":"container","children":[]}]}`),
		}},
	}
	page := &pagemodel.PageEntity{
		ID:            "page-1",
		ProjectID:     "proj-1",
		SiteID:        siteID,
		DraftDocument: json.RawMessage(`{"settings":{},"root":[]}`),
	}
	deps := svc.pageDependencyKeys(context.Background(), page)
	want := publish.ContentTemplateKey(hdrTplID)
	found := false
	for _, d := range deps {
		if d.Kind == want.Kind && d.Key == want.Key {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("pageDependencyKeys 应合并 sites.appearance 并记录结构模板依赖 %+v，实际 %+v", want, deps)
	}
}

func TestWave4ADefaultSiteIDOf(t *testing.T) {
	svc := &Service{
		sites: stubSitesReader{sites: []projectcontract.SiteResp{
			{ID: "site-sub", IsDefault: false},
			{ID: "site-main", IsDefault: true},
		}},
	}
	if got := svc.defaultSiteIDOf(context.Background(), "proj-1"); got != "site-main" {
		t.Fatalf("预期返回 IsDefault=true 的 site-main，实际 %q", got)
	}
	svcFallback := &Service{
		sites: stubSitesReader{sites: []projectcontract.SiteResp{
			{ID: "site-first", IsDefault: false},
		}},
	}
	if got := svcFallback.defaultSiteIDOf(context.Background(), "proj-1"); got != "site-first" {
		t.Fatalf("无默认标记时预期退回首个站点 site-first，实际 %q", got)
	}
}
