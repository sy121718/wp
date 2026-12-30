package searchresults_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions/searchresults"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
)

func TestSearchIconBrowser(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("未安装 Node 浏览器测试驱动")
	}
	if _, err := os.Stat("/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core"); err != nil && os.Getenv("GOWP_PUPPETEER_MODULE") == "" {
		t.Skip("未安装独立 Chromium 驱动")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	ui := map[string]string{}
	for _, file := range builder.UIAssetFiles() {
		data, err := templates.StaticJS("ui/" + file)
		if err != nil {
			t.Fatal(err)
		}
		ui[file] = data
	}
	doc, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"inline","type":"core.searchResults","props":{"submitStyle":"icon"}},{"id":"modal","type":"core.searchResults","props":{"mode":"modal","triggerStyle":"icon","submitStyle":"icon","triggerLabel":"查找家具"}},{"id":"second","type":"core.searchResults","props":{"mode":"modal"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	js += `;document.addEventListener('DOMContentLoaded',function(){initSearchModals();initSearchModals();});`
	cp, err := builder.Compile(doc, builder.WithCompileMode(builder.CompileModePublish), builder.WithComponentSet(set), builder.WithProjectID("proj-1"), builder.WithUISources(ui), builder.WithUIStyle(templates.UICSS()), builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/site/") {
			w.Header().Set("Content-Type", "application/json")
			if _, err := fmt.Fprint(w, `{"code":200,"data":{"articles":[],"products":[{"name":"搜索到的家具","url":"/products/chair","subtitle":"真实搜索夹具"}]}}`); err != nil {
				t.Error(err)
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := fmt.Fprint(w, html); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	out, err := exec.Command("node", "icon_browser_test.cjs", srv.URL).CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("真实搜索产物验证失败: %v", err)
	}
}
