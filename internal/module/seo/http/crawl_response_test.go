package seohttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	"go_wp/internal/templates"
	jet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestCrawlResponseTemplates(t *testing.T) {
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) {
		jet.AttachScope(c)
		c.Next()
		for _, err := range c.Errors() {
			t.Fatalf("渲染抓取证据失败 %v", err)
		}
	})
	var rows []seodto.CrawlResponseRow
	for _, name := range []string{"crawl", "crawl_evidence"} {
		path := "/" + name
		engine.GET(path, func(c *web.Ctx) {
			c.HTML(http.StatusOK, "admin/traffic/components/"+name+".html", map[string]any{
				"HasRun": true, "SelectedRun": seodto.CrawlRunRow{ID: 1, Status: "completed"},
				"ProjectID": "p", "Running": false, "Runs": []seodto.CrawlRunRow{},
				"HasFindings": false, "Responses": rows, "CacheSummary": seodto.CrawlCacheSummary{Hits: 1, Rate: "100.0", HitMS: 81},
				"canAccess": func(string, ...string) bool { return false },
			})
		})
		render := func() string {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 未能渲染 %d", name, rec.Code)
			}
			return rec.Body.String()
		}
		rows = []seodto.CrawlResponseRow{
			{FinalURL: "https://example.org/page", HTTPS: true, StatusCode: 200, ResponseMS: 81, CacheControl: "public, max-age=60", CFCacheStatus: "HIT", XCache: "MISS"},
			{FinalURL: "http://example.org/older", StatusCode: 404},
		}
		body := render()
		if strings.Count(body, "81 ms") != 2 {
			t.Fatalf("%s 缺少命中时长中位数或原始读数", name)
		}
		for _, expected := range []string{"https://example.org/page", "HTTPS 200", "public, max-age=60", "CF-Cache-Status", "HIT", "X-Cache", "MISS", "http://example.org/older", "HTTP 404", "0 ms", "100.0%"} {
			if strings.Count(body, expected) != 1 {
				t.Errorf("%s 响应缺失或重复 %s", name, expected)
			}
		}
		rows = nil
		if body := render(); strings.Contains(body, "Cache-Control") || strings.Contains(body, "页面响应") {
			t.Fatalf("%s 无页面时不应显示响应表", name)
		}
	}
}
