package workbenchhttp

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// TestRichEditorFidelityBrowser 使用正式富文本片段和资源验证普通表单的装载与提交。
func TestRichEditorFidelityBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 使用独立 Chromium")
	}
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	overlay := jet.NewInMemLoader()
	formTemplate := `{{import "admin/partials/rich_editor.html"}}<!doctype html><html lang="zh-CN"><head><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/static/vendor/trix/trix.css"><link rel="stylesheet" href="/static/css/rich-editor.css"><script src="/static/vendor/trix/trix.umd.min.js"></script></head><body><script src="/static/js/ui/_util.js"></script><form id="ordinary" method="post" action="/save">{{yield richEditor(field="content", key="fidelity", value=.Value)}}<button id="save" type="submit">保存</button></form><script src="/static/js/rich-editor/index.js"></script></body></html>`
	ordinary := strings.Replace(formTemplate, `<script src="/static/vendor/trix/trix.umd.min.js"></script>`, "", 1)
	ordinary = strings.Replace(ordinary, "/static/js/rich-editor/index.js", "/static/js/ui/rich-editor-boot.js", 1)
	overlay.Set("fidelity.html", ordinary)
	late := strings.Replace(formTemplate, `<script src="/static/vendor/trix/trix.umd.min.js"></script>`, "", 1)
	late = strings.Replace(late, `<button id="save"`, `{{yield richEditor(field="second", key="repeated", value=.Value)}}<button id="save"`, 1)
	late = strings.Replace(late, "</body>", `<script src="/static/vendor/trix/trix.umd.min.js"></script></body>`, 1)
	overlay.Set("late.html", late)
	loader := multi.NewLoader(overlay, jet.NewOSFileSystemLoader("../../../../templates"))
	set := viewjet.NewJetSetFromLoader(loader)
	tpl, templateErr := set.GetTemplate("fidelity.html")
	if templateErr != nil {
		t.Fatal(templateErr)
	}
	var rendered strings.Builder
	if err := tpl.Execute(&rendered, nil, map[string]any{"Value": "<p>正文</p>"}); err != nil {
		t.Fatal(err)
	}
	router := web.New(nil)
	router.SetRenderer(viewjet.NewJetHTMLRenderWithSet(set))
	router.StaticFS("/static", assets)
	initial := `<p>保留段落 <a href="/target">正文链接</a><a href="ftp://example.com/file">下载</a></p><table><caption>交付清单</caption><thead><tr><th>项目</th><th>说明</th></tr></thead><tbody><tr><td><a href="/target">界面链接</a></td><td>完整说明</td></tr></tbody><tfoot><tr><td>合计</td><td>一项</td></tr></tfoot></table><p><img src="/wide.svg" alt="测试图片" width="50%" height="20px"></p><pre language="javascript">保留代码</pre>`
	saved := initial
	router.POST("/reset", func(c *web.Ctx) { saved = initial; c.WriteHeader(204) })
	router.GET("/form", func(c *web.Ctx) { c.HTML(200, "fidelity.html", map[string]any{"Value": saved}) })
	router.GET("/late", func(c *web.Ctx) { c.HTML(200, "late.html", map[string]any{"Value": initial}) })
	router.GET("/initial", func(c *web.Ctx) { c.String(200, "%s", initial) })
	router.POST("/save", func(c *web.Ctx) { saved = c.PostFormValue("content"); c.String(200, "%s", saved) })
	router.GET("/wide.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="2000" height="1000"><rect width="2000" height="1000" fill="#eee"/></svg>`))
	})
	router.GET("/target", func(c *web.Ctx) { c.String(200, "链接目标") })
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/rich_editor_fidelity_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("普通富文本保真验收失败: %v", err)
	}
	if !strings.Contains(string(out), "RICH-FIDELITY-OK") {
		t.Fatal("未完成保真断言")
	}
}
