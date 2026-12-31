package nav_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

const panelDoc = `{"settings":{"layout":{"mode":"full"}},"root":[
{"id":"nav","type":"core.nav","props":{"mobileCollapse":true,"mobileMode":"drawer","align":"right","items":[
{"label":"目录","url":"/shop","panelKey":"catalog","panelWidth":"640px"},
{"label":"品牌","url":"/about","panelKey":"about","panelWidth":"full"},
{"label":"普通","url":"/"}],"panels":[{"key":"about"},{"key":"catalog"}]},"children":[
{"id":"brand","type":"core.heading","props":{"text":"品牌介绍","color":"#4384ae"}},
{"id":"inside","type":"core.nav","props":{"orientation":"vertical","mobileCollapse":false,"items":[
{"label":"产品索引","url":"/index","panelKey":"catalog","panelWidth":"auto"},
{"label":"分类","children":[{"label":"小说","url":"/fiction"}]},
{"label":"相邻分类","url":"/neighbour"}],"panels":[{"key":"catalog"}]},"children":[
{"id":"deep","type":"core.heading","props":{"text":"产品明细"}}]}]}
]}`

const verticalDoc = `{"settings":{"layout":{"mode":"full"}},"root":[
{"id":"vertical","type":"core.nav","props":{"orientation":"vertical","advanced":{"width":{"desktop":"180px"}},"items":[
{"label":"仅展开","panelKey":"first","panelWidth":"1500px"},
{"label":"同级菜单","url":"/sibling"},
{"label":"Examplewithanextremelylongwordthatmustwrap","url":"/long"}],"panels":[{"key":"first"}]},"children":[
{"id":"deep","type":"core.heading","props":{"text":"分类面板"}}]}
]}`

const edgeDoc = `{"settings":{"layout":{"mode":"full"}},"root":[
{"id":"edge","type":"core.nav","props":{"mobileCollapse":false,"align":"right","items":[
{"label":"EN","url":"/en","children":[{"label":"International shopping and product support","url":"/help"}]},
{"label":"CN","url":"/cn"}]}}
]}`

func compiledPanels(t *testing.T, rawDoc string, expected ...string) string {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := builder.ParsePage([]byte(rawDoc))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟复制、保存和导入重写 ID；本地面板键在不同层级可同名。
	raw = []byte(strings.NewReplacer(`"id":"brand"`, `"id":"brand2"`, `"id":"inside"`, `"id":"inside2"`).Replace(string(raw)))
	doc, err = builder.ParsePage(raw)
	if err != nil {
		t.Fatal(err)
	}
	js += `;document.addEventListener("DOMContentLoaded",function(){initNavMenus();initNavMenus()});`
	if err = builder.ValidatePage(doc); err != nil {
		t.Fatal(err)
	}
	cp, err := builder.Compile(doc, builder.WithComponentSet(set), builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range expected {
		if !strings.Contains(html, part) {
			t.Fatalf("缺少 %q，编译结果开头 %.700s", part, html)
		}
	}
	return html
}

func TestNavInlinePanelsBrowser(t *testing.T) {
	html := compiledPanels(t, panelDoc, "产品明细", "品牌介绍", "sky-c-brand2", "sky-c-inside2", "640px", "data-nav-inline")
	vertical := compiledPanels(t, verticalDoc, "分类面板")
	edge := compiledPanels(t, edgeDoc, "data-nav-submenu", "sky-c-edge", "sky-nav-sub")
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("未安装浏览器驱动")
	}
	if _, err := os.Stat("/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core"); err != nil && os.Getenv("GOWP_PUPPETEER_MODULE") == "" {
		t.Skip("未安装 Chromium 驱动")
	}
	mux := http.NewServeMux()
	mux.Handle("/js/", http.FileServerFS(editor.AssetsFS()))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		content := html
		if r.URL.Path == "/edge" {
			content = edge
		} else if r.URL.Path == "/vertical" {
			content = vertical
		}
		if _, err := fmt.Fprint(w, content); err != nil {
			t.Error(err)
		}
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.Command("node", "panels_browser_test.cjs", server.URL)
	if xvfb, err := exec.LookPath("xvfb-run"); err == nil {
		cmd = exec.Command(xvfb, "-a", "node", "panels_browser_test.cjs", server.URL)
		cmd.Env = append(os.Environ(), "WB_NAV_XVFB=1")
	}
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("内嵌菜单浏览器验证失败: %v", err)
	}
}

func TestNavPanelDepthLimit(t *testing.T) {
	doc, err := builder.ParsePage([]byte(panelDoc))
	if err != nil {
		t.Fatal(err)
	}
	last := doc.Root[0].Children[1]
	for i := 0; i < builder.MaxNodeDepth; i++ {
		child := &core.Node{ID: fmt.Sprintf("p%d", i), Type: "core.nav", Props: last.Props}
		last.Children = []*core.Node{child}
		last = child
	}
	last.Children = []*core.Node{{ID: "end", Type: "core.heading", Props: []byte(`{"text":"末端"}`)}}
	if err := builder.ValidatePage(doc); err == nil {
		t.Fatal("内嵌导航不能绕过最大嵌套深度")
	}
}
