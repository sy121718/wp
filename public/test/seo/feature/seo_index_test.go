package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	seodto "go_wp/internal/module/seo/dto"
	seomodel "go_wp/internal/module/seo/model"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/public/test/support"
)

func seedSEOProject(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	if err := db.Table("projects").Create(&struct {
		ID        string           `gorm:"column:id;primaryKey"`
		Name      string           `gorm:"column:name"`
		Settings  seomodel.RawJSON `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time        `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time        `gorm:"column:update_time;autoUpdateTime"`
	}{ID: id, Name: name, Settings: seomodel.RawJSON(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
}

func seedSEOSite(t *testing.T, db *gorm.DB, projectID, siteID, code, name string, isDefault bool) {
	t.Helper()
	if err := db.Exec(
		`INSERT INTO sites (id, project_id, code, name, status, is_default) VALUES (?, ?, ?, ?, 'active', ?)`,
		siteID, projectID, code, name, isDefault,
	).Error; err != nil {
		t.Fatalf("造站点 %s 失败: %v", code, err)
	}
}

// TestIndexSnapshotConservationAndIsolation 钉住：快照缺失就是缺失；
// 守恒关系拒绝写入；另一个工程看不到这份快照。
func TestIndexSnapshotConservationAndIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectA := "11111111-1111-1111-1111-111111111111"
	projectB := "22222222-2222-2222-2222-222222222222"
	seedSEOProject(t, db, projectA, "站点 A")
	seedSEOProject(t, db, projectB, "站点 B")
	svc := seoservice.NewService(db, "test-secret", nil)

	summary, err := svc.IndexSummary(ctx, projectA)
	if err != nil {
		t.Fatalf("读取缺失快照失败: %v", err)
	}
	if summary.HasSnapshot {
		t.Fatal("没有导入快照时不能伪装成 0 条收录")
	}

	indexed, notIndexed := 10, 5
	req := &seodto.IndexSnapshotReq{
		Project: projectA, ReportDate: "2026-11-22",
		Indexed: &indexed, NotIndexed: &notIndexed, Source: "manual",
		Reasons: `[{"reason":"Crawled - currently not indexed","count":3},{"reason":"Duplicate","count":2}]`,
		URLs:    `[{"url":"https://example.com/a","state":"not_indexed","reason":"Duplicate","last_crawled":"2026-11-01"}]`,
	}
	if err := svc.ImportIndexSnapshot(ctx, req); err != nil {
		t.Fatalf("导入快照失败: %v", err)
	}
	summary, err = svc.IndexSummary(ctx, projectA)
	if err != nil || !summary.HasSnapshot {
		t.Fatalf("导入后应读到快照: %+v %v", summary, err)
	}
	if summary.Indexed+summary.NotIndexed != summary.Total || summary.Total != 15 {
		t.Fatalf("收录数量不守恒: %+v", summary)
	}
	urls, err := svc.IndexURLs(ctx, projectA, "Duplicate", 1)
	if err != nil || len(urls.Rows) != 1 || urls.Rows[0].URL != "https://example.com/a" {
		t.Fatalf("URL 证据未落库: %+v %v", urls, err)
	}

	bad := *req
	bad.ReportDate = "2026-11-21"
	bad.Reasons = `[{"reason":"x","count":4}]`
	if err := svc.ImportIndexSnapshot(ctx, &bad); err == nil {
		t.Fatal("原因分布与未收录数不一致时必须拒绝")
	}
	other, err := svc.IndexSummary(ctx, projectB)
	if err != nil || other.HasSnapshot {
		t.Fatalf("跨工程不应看到快照: %+v %v", other, err)
	}
}

// TestCrawlAndSitemapPersistEvidence 用本机 HTTP 服务走完整抓取与 Sitemap 落库。
func TestCrawlAndSitemapPersistEvidence(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "33333333-3333-3333-3333-333333333333"
	siteA := "44444444-4444-4444-8444-444444444444"
	siteB := "55555555-5555-4555-8555-555555555555"
	seedSEOProject(t, db, projectID, "抓取测试站")
	seedSEOSite(t, db, projectID, siteA, "site-a", "测试站 A", true)
	seedSEOSite(t, db, projectID, siteB, "site-b", "测试站 B", false)
	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=120, internal=secret")
		w.Header().Set("CF-Cache-Status", "HIT")
		w.Header().Set("X-Cache", "MISS from edge-secret")
		_, _ = w.Write([]byte(`<html lang="en"><head><title>Test site</title><meta name="description" content="desc"><meta name="viewport" content="width=device-width"><link rel="canonical" href="/"></head><body><h1>Home</h1><a href="/missing">missing</a></body></html>`))
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	mux.HandleFunc("/foreign.xml", func(http.ResponseWriter, *http.Request) { t.Error("跨工程站点在归属校验前发起了抓取") })
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><urlset><url><loc>%s/</loc><lastmod>2026-11-20</lastmod></url></urlset>`, serverURL)
	})
	mux.HandleFunc("/sitemap-b.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><urlset><url><loc>%s/b</loc><lastmod>2026-11-20</lastmod></url></urlset>`, serverURL)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	serverURL = server.URL

	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient:     server.Client(),
		TargetGuard:    func(context.Context, string) error { return nil },
		CrawlDelay:     0,
		CrawlUserAgent: "GoWP-Test/1.0",
	})
	svc.Link(seoservice.SeoLinkDeps{Sites: projectservice.NewSiteService(db, nil)})
	otherProject := "66666666-6666-4666-8666-666666666666"
	seedSEOProject(t, db, otherProject, "外部工程")
	if _, err := svc.SitemapPanel(ctx, otherProject, siteA); err == nil {
		t.Fatal("跨工程站点不得用于读取 Sitemap")
	}
	if err := svc.SyncSitemap(ctx, otherProject, serverURL+"/foreign.xml", siteA); err == nil {
		t.Fatal("跨工程站点不得用于同步 Sitemap")
	}
	runID, err := svc.StartCrawl(ctx, projectID, serverURL+"/?token=secret", 2, 1)
	if err != nil {
		t.Fatalf("发起抓取失败: %v", err)
	}
	var panel *seodto.CrawlPanelResp
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		panel, err = svc.CrawlPanel(ctx, projectID, runID)
		if err != nil {
			t.Fatalf("读取抓取结果失败: %v", err)
		}
		if !panel.Running {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if panel == nil || panel.Running || !panel.HasRun {
		t.Fatalf("抓取未在超时内完成: %+v", panel)
	}
	if panel.SelectedRun.PagesFetched != 2 || panel.SelectedRun.Status != "partial" {
		t.Fatalf("抓取批次事实不符: %+v", panel.SelectedRun)
	}
	if !panel.HasFindings {
		t.Fatalf("404 页面应留下规则证据: %+v", panel)
	}
	if strings.Contains(fmt.Sprint(panel.Runs, panel.SelectedRun, panel.Responses, panel.Findings), "secret") {
		t.Fatal("抓取证据不应显示敏感查询参数或响应头扩展")
	}
	if len(panel.Responses) != 1 || panel.Responses[0].FinalURL != serverURL+"/" ||
		panel.Responses[0].HTTPS || panel.Responses[0].StatusCode != 200 ||
		panel.Responses[0].CacheControl != "public, max-age=120" ||
		panel.Responses[0].CFCacheStatus != "HIT" || panel.Responses[0].XCache != "MISS" {
		t.Fatalf("应只返回完成抓取的 HTML 响应及已识别的缓存线索，实际 %+v", panel.Responses)
	}
	first := panel.Responses[0]
	if _, err := svc.CrawlPanel(ctx, otherProject, runID); err == nil {
		t.Fatal("另一工程不应读到该批次的响应")
	}

	if err := svc.SyncSitemap(ctx, projectID, serverURL+"/sitemap.xml"); err == nil {
		t.Fatal("缺少 siteID 时 SyncSitemap 必须拒绝执行")
	}
	if err := svc.SyncSitemap(ctx, projectID, serverURL+"/sitemap.xml", siteA); err != nil {
		t.Fatalf("同步站点 A Sitemap 失败: %v", err)
	}
	sitemapA, err := svc.SitemapPanel(ctx, projectID, siteA)
	if err != nil || !sitemapA.HasSync || sitemapA.URLCount != 1 || sitemapA.Status != "complete" {
		t.Fatalf("站点 A Sitemap 未落库: %+v %v", sitemapA, err)
	}
	if len(sitemapA.URLs) != 1 || sitemapA.URLs[0].URL != serverURL+"/" {
		t.Fatalf("站点 A Sitemap URL 不符: %+v", sitemapA.URLs)
	}
	if err := svc.SyncSitemap(ctx, projectID, serverURL+"/sitemap-b.xml", siteB); err != nil {
		t.Fatalf("同步站点 B Sitemap 失败: %v", err)
	}
	sitemapA, err = svc.SitemapPanel(ctx, projectID, siteA)
	if err != nil || !sitemapA.HasSync || sitemapA.URLCount != 1 || sitemapA.Status != "complete" || len(sitemapA.URLs) != 1 || sitemapA.URLs[0].URL != serverURL+"/" {
		t.Fatalf("同步站点 B 后站点 A Sitemap 被覆盖或污染: %+v %v", sitemapA, err)
	}
	sitemapB, err := svc.SitemapPanel(ctx, projectID, siteB)
	if err != nil || !sitemapB.HasSync || sitemapB.URLCount != 1 || sitemapB.Status != "complete" || len(sitemapB.URLs) != 1 || sitemapB.URLs[0].URL != serverURL+"/b" {
		t.Fatalf("站点 B Sitemap 未按站点独立落库: %+v %v", sitemapB, err)
	}
	summary, err := svc.IndexSummary(ctx, projectID)
	if err != nil || summary.HasSnapshot {
		t.Fatalf("Sitemap 不能回填收录快照: %+v %v", summary, err)
	}

	slowRun, err := svc.StartCrawl(ctx, projectID, serverURL+"/slow", 1, 0)
	if err != nil {
		t.Fatalf("发起慢抓取失败: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		panel, err = svc.CrawlPanel(ctx, projectID, slowRun)
		if err != nil {
			t.Fatalf("读取慢抓取失败: %v", err)
		}
		if panel.SelectedRun.Status == "running" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := svc.CancelCrawl(ctx, projectID, slowRun); err != nil {
		t.Fatalf("取消抓取失败: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		panel, err = svc.CrawlPanel(ctx, projectID, slowRun)
		if err != nil {
			t.Fatalf("读取取消结果失败: %v", err)
		}
		if !panel.Running {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if panel.SelectedRun.Status != "cancelled" {
		t.Fatalf("取消后状态 = %q，want cancelled", panel.SelectedRun.Status)
	}
	if len(panel.Responses) != 0 {
		t.Fatalf("取消批次混入其他批次的响应 %+v", panel.Responses)
	}
	history, err := svc.CrawlPanel(ctx, projectID, runID)
	if err != nil || len(history.Responses) != 1 || history.Responses[0] != first {
		t.Fatalf("历史批次未保留原始响应证据 %+v, %v", history, err)
	}
	time.Sleep(50 * time.Millisecond)
}

type seoProjectList string

func (p seoProjectList) List(context.Context) ([]projectdto.ProjectResp, error) {
	return []projectdto.ProjectResp{{ID: string(p), Name: "巡检工程"}}, nil
}

func TestSEOReadDoesNotReapRunningJobs(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	const projectID = "31313131-3131-3131-3131-313131313131"
	seedSEOProject(t, db, projectID, "巡检工程")
	svc := seoservice.NewService(db, "test-secret", seoProjectList(projectID))
	m := seomodel.New(db)
	old := time.Now().Add(-time.Hour)
	report := seomodel.ReportRun{ProjectID: projectID, ReportID: seoservice.ReportCatalog()[0].ID, Status: "running", StartedAt: old, Params: seomodel.RawJSON("{}"), Evidence: seomodel.RawJSON("{}"), Findings: seomodel.RawJSON("[]"), Caveats: seomodel.RawJSON("[]"), Provenance: seomodel.RawJSON("{}")}
	crawl := seomodel.CrawlRun{ProjectID: projectID, StartURL: "https://example.com", Status: "running", StartedAt: old, MaxPages: 10, MaxDepth: 1, Evidence: seomodel.RawJSON("{}")}
	if err := m.CreateReportRun(ctx, projectID, &report); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateCrawlRun(ctx, projectID, &crawl); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportsPage(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportRunDetail(ctx, projectID, report.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CrawlPanel(ctx, projectID, crawl.ID); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		r, err := m.ReportRunByID(ctx, projectID, report.ID)
		if err != nil || r == nil || r.Status != want {
			t.Fatalf("报告应为 %s，实际 %+v，错误 %v", want, r, err)
		}
		c, err := m.CrawlRunByID(ctx, projectID, crawl.ID)
		if err != nil || c == nil || c.Status != want {
			t.Fatalf("抓取应为 %s，实际 %+v，错误 %v", want, c, err)
		}
	}
	check("running")
	svc.ResumeRunningJobs(ctx)
	check("failed")
}
