package feature

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go_wp/internal/builder/extensions/searchresults"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
	"go_wp/pkg/web"
)

// runPublicSearchSiteBrowser 使用现行Jet控件和公共JS，读取隔离PG与真实Host中间件。
func runPublicSearchSiteBrowser(t *testing.T, r *web.Router, projectID, siteB string) {
	t.Helper()
	if os.Getenv("GOWP_SEARCH_SITE_BROWSER") != "1" {
		return
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := set.GetTemplate("search_widget")
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var widget bytes.Buffer
	if err := tpl.Execute(&widget, vars, struct {
		Classes, CustomID string
		V                 searchresults.View
	}{V: searchresults.BuildView(&searchresults.Props{}, projectID, "zh-CN")}); err != nil {
		t.Fatal(err)
	}
	page := []byte(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>隔离公开搜索验收</title><body>` + widget.String() + `<script src="/static/js/ui/site-data.js"></script><script src="/static/js/ui/site-catalog.js"></script></body></html>`)
	r.StaticFS("/static", http.FS(ui.AssetsFS()))
	r.GET("/", func(c *web.Ctx) (web.Result, error) { return web.Bytes("text/html; charset=utf-8", page), nil })
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("testdata/public-search-site-browser.py")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]string{"port": origin.Port(), "projectId": projectID, "siteB": siteB, "evidenceDir": os.Getenv("GOWP_SEARCH_SITE_EVIDENCE_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", script)
	cmd.Stdin = bytes.NewReader(payload)
	output, err := cmd.CombinedOutput()
	t.Logf("公开搜索浏览器：%s", output)
	if err != nil {
		t.Fatal(fmt.Errorf("公开搜索浏览器失败: %w", err))
	}
}
