package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"go_wp/internal/middleware/builtin"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 从真实发布目录取标记，经打点入口、缓冲、PG 汇总和 Jet 看板，验证缓存中的旧文档不会改挂新版。
func TestVitalsPublicationVersions(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	loadProductionGlossary(t, db)
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "版本对照")
	site, second := support.SeedDefaultSiteRow(t, db, project), uuid.NewString()
	if err := db.Table("sites").Create(map[string]any{"id": second, "project_id": project, "code": "secondary", "name": "第二站点"}).Error; err != nil {
		t.Fatal(err)
	}
	svc := analyticsservice.NewService(db, projectservice.NewService(db), strings.Repeat("a", 32))
	t.Cleanup(func() {
		if err := svc.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	f := &analyticsFixture{db: db, svc: svc, projectID: project, siteID: site}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	active := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	r := web.New(nil)
	r.GET("/{path...}", builtin.AccessGuardMiddleware(""), builtin.SiteRedirectMiddleware(""), func(c *web.Ctx) {
		c.Set(builtin.SiteProjectIDKey, f.projectID)
		c.Set(builtin.SiteIDKey, f.siteID)
		builtin.SetSiteVitalVersion(c, svc.SignVitalVersion)
		c.Next()
	}, builtin.SiteCacheMiddleware(), func(c *web.Ctx) {
		file, _ := builtin.SiteResponseFile(c, "")
		http.ServeFile(c.Writer(), c.Request(), file)
	})
	activate := func(path, source, body string) string {
		t.Helper()
		a, err := publish.NewArtifact([]byte(body), &publish.Manifest{CanonicalPath: path, SourceType: source, SourceID: "content"})
		if err != nil {
			t.Fatal(err)
		}
		loc, err := store.PutArtifact(a)
		if err != nil {
			t.Fatal(err)
		}
		if err := active.Activate(path, loc); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"/?key=secret", nil))
		token := strings.TrimSuffix(strings.TrimPrefix(rec.Header().Get("Server-Timing"), `gwpub;desc="`), `"`)
		if rec.Code != 200 || rec.Body.String() != body || !strings.HasPrefix(token, a.Hash+".") {
			t.Fatalf("站点正文或标记错误 %d %s %v", rec.Code, rec.Body, rec.Header())
		}
		return token
	}
	post := func(id, seq int, path, version, lcp, cls string) {
		t.Helper()
		values := vitalForm(id, seq, path)
		if version != "" {
			values.Set("version", version)
		}
		values.Set("lcp", lcp)
		values.Set("cls", cls)
		if rec := f.postCollect(t, values, testUA); rec.Code != 204 {
			t.Fatal(rec.Code)
		}
	}
	report := func(site, path string) analyticsdto.VitalsSummary {
		t.Helper()
		out, err := svc.Summary(t.Context(), &analyticsdto.SummaryReq{ProjectID: f.projectID, SiteID: site, VitalsOnly: true, VitalsPath: path})
		if err != nil {
			t.Fatal(err)
		}
		return out.Vitals
	}
	const product = "/products/desk"
	old := activate(product, publish.SourceTypePresentation, "old")
	post(1, 1, product+"/", old, "1100", "0.2")
	if got := report(f.siteID, product); len(got.Versions) != 1 || got.Versions[0].Version != old[:64] {
		t.Fatalf("未读到首版 %+v", got)
	}
	current := activate(product, publish.SourceTypePresentation, "new")
	post(1, 2, product, current, "8000", "1") // 跨批、跨版本
	post(2, 1, product, current, "1900", "0.1")
	post(2, 2, product, old, "9000", "1") // 同批、跨版本
	post(3, 1, product, old, "1200", "0.2")
	post(4, 1, product, "", "7000", "0")
	post(5, 1, product, "fake", "7000", "0")
	page := activate("/about", publish.SourceTypePage, "page")
	post(6, 1, "/about", page, "1800", "0")
	post(7, 1, product, page, "7000", "0")
	v := report(f.siteID, product)
	if len(v.Versions) != 2 || len(v.Paths) != 1 || v.Paths[0].Samples != 6 || v.Paths[0].LCP.P75 != 7000 {
		t.Fatalf("路径统计与版本不符 %+v", v)
	}
	a, b := v.Versions[0], v.Versions[1]
	if a.Version != current[:64] || b.Version != old[:64] || b.Samples != 2 || !b.LastSeen.After(a.FirstSeen) ||
		a.LCP.P75 != 1900 || b.LCP.P75 != 1200 || !a.LCP.Comparable || a.LCP.Change != 700 ||
		!a.CLS.Comparable || a.CLS.Change != -0.1 || a.INP.Comparable || b.LCP.Comparable {
		t.Fatalf("版本统计或迟到快照归属错误 %+v", v.Versions)
	}
	for i, token := range []string{current, svc.SignVitalVersion(project, second, product, current[:64])} {
		values := vitalForm(20+i, 1, product)
		values.Set("lcp", "9500")
		values.Set("version", token)
		if rec := f.postCollectWithScope(t, project, second, values, testUA); rec.Code != 204 {
			t.Fatal(rec.Code)
		}
	}
	if other := report(second, product); len(other.Paths) != 1 || other.Paths[0].Samples != 2 || len(other.Versions) != 1 || other.Versions[0].Samples != 1 || other.Versions[0].LCP.P75 != 9500 {
		t.Fatalf("同工程第二站点的有效版本或样本串站 %+v", other)
	}
	if all := report("", ""); len(all.Versions) != 0 || len(all.Paths) != 2 {
		t.Fatalf("跨站不能直接比较版本 %+v", all)
	}
	admin := vitalsReportRouter(t, f)
	for lang, title := range map[string]string{"en-US": "Compare published versions", "zh-CN": "发布版本对照"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/admin/traffic?view=vitals&project="+f.projectID+"&siteId="+f.siteID, nil)
		req.Header.Set("Accept-Language", lang)
		admin.ServeHTTP(rec, req)
		html := rec.Body.String()
		for _, want := range []string{title, current[:64], old[:64], page[:64], "+700 ms", "-0.1", a.FirstSeen.Format("01-02 15:04:05")} {
			if rec.Code != 200 || !strings.Contains(html, want) || strings.Contains(html, current) {
				t.Fatalf("报告状态 %d 缺少 %q 或泄露签名，响应 %.360s", rec.Code, want, html)
			}
		}
	}
	for i, body := range []string{"third", "fourth"} {
		post(10+i, 1, product, activate(product, publish.SourceTypePresentation, body), "2000", "0.1")
	}
	if last := report(f.siteID, product); len(last.Versions) != 3 || last.Versions[2].Version != current[:64] {
		t.Fatalf("只应取最近三版 %+v", last.Versions)
	}
}
