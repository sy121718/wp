package slider_test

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
	"go_wp/pkg/builder/components/slider"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

func TestSliderPaginationBrowser(t *testing.T) {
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
	var nodes []string
	for _, tc := range []struct{ id, props string }{
		{"inside", `"dotPosition":"inside","dotContainerBg":"#fff","dotContainerRadius":"999px","dotContainerPadding":"7px 10px","hideArrowsMobile":true`},
		{"outside", `"dotPosition":"outside"`},
		{"bottom", `"perView":{"desktop":3,"mobile":1},"arrowPosition":"bottom","dotStyle":"progress"`},
		{"bottominside", `"hideArrowsMobile":true,"arrowPosition":"bottom","dotPosition":"inside","dotStyle":"progress","dotContainerBg":"#fff","dotContainerPadding":"7px 10px"`},
	} {
		nodes = append(nodes, fmt.Sprintf(`{"id":%q,"type":"core.slider","props":{"showArrows":true,"showDots":true,%s},"children":[{"id":"%sa","type":"core.heading","props":{"text":"一"}},{"id":"%sb","type":"core.heading","props":{"text":"二"}},{"id":"%sc","type":"core.heading","props":{"text":"三"}}]}`, tc.id, tc.props, tc.id, tc.id, tc.id))
	}
	nodes = append(nodes, `{"id":"dotonly","type":"core.slider","props":{"showArrows":false,"showDots":true,"dotPosition":"inside","arrowPosition":"bottom"},"children":[{"id":"da","type":"core.heading","props":{"text":"一"}},{"id":"db","type":"core.heading","props":{"text":"二"}}]}`)
	nodes = append(nodes, `{"id":"nestedparent","type":"core.slider","props":{"showArrows":true,"showDots":true,"dotPosition":"inside","hideArrowsMobile":true,"dotContainerBg":"#fff"},"children":[{"id":"nestedchild","type":"core.slider","props":{"showArrows":true,"showDots":true},"children":[{"id":"nc1","type":"core.heading","props":{"text":"内一"}},{"id":"nc2","type":"core.heading","props":{"text":"内二"}}]},{"id":"np2","type":"core.heading","props":{"text":"外二"}}]}`)
	doc, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[` + strings.Join(nodes, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	// 与生产增强置于同一作用域，额外两次挂载检验幂等，不替换滚动 API。
	js += `;document.addEventListener('DOMContentLoaded',function(){initSliders();initSliders();});`
	cp, err := builder.Compile(doc, builder.WithComponentSet(set), builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	html = strings.Replace(html, "</head>", `<style>.sky-slider .sky-slide{height:600px}</style></head>`, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := fmt.Fprint(w, html); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	out, err := exec.Command("node", "slider_controls_browser_test.cjs", srv.URL).CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("真实滑块产物验证失败: %v", err)
	}
}

func TestSliderPaddingInspector(t *testing.T) {
	schema, err := core.SchemaJSON(&slider.Props{})
	if err != nil {
		t.Fatal(err)
	}
	sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{Tab: "style", Node: &editor.DocNode{ID: "slider", Type: slider.Type, Props: json.RawMessage(`{"dotContainerPadding":"7px 10px"}`)}, Schemas: map[string]json.RawMessage{slider.Type: schema}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sections {
		for _, f := range s.Fields {
			if f.Key == "dotContainerPadding" {
				if f.UI != "text" || f.Value != "7px 10px" {
					t.Fatalf("检查器未保留多值内距: %+v", f)
				}
				return
			}
		}
	}
	t.Fatal("检查器未输出内距字段")
}
