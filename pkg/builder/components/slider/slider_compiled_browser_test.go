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
)

// 真正经过组件注册、CSS 编译与增强脚本选择的产物，不替换任何滚动 API。
func compiledSliderMatrix(t *testing.T) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	var nodes []string
	for n := 1; n <= 3; n++ {
		var children []string
		for i := 0; i < 6; i++ {
			children = append(children, fmt.Sprintf(`{"id":"p%dc%d","type":"core.heading","props":{"text":"卡片 %d"}}`, n, i, i))
		}
		nodes = append(nodes, fmt.Sprintf(`{"id":"p%d","type":"core.slider","props":{"perView":{"desktop":%d,"tablet":%d,"mobile":%d},"loop":true,"showArrows":true,"showDots":true,"gap":"24px"},"children":[%s]}`, n, n, n, n, strings.Join(children, ",")))
	}
	nodes = append(nodes, `{"id":"responsive","type":"core.slider","props":{"perView":{"desktop":3,"tablet":2,"mobile":1},"loop":true,"showArrows":true,"showDots":true},"children":[{"id":"r1","type":"core.heading","props":{"text":"一"}},{"id":"r2","type":"core.heading","props":{"text":"二"}},{"id":"r3","type":"core.heading","props":{"text":"三"}},{"id":"r4","type":"core.heading","props":{"text":"四"}},{"id":"r5","type":"core.heading","props":{"text":"五"}},{"id":"r6","type":"core.heading","props":{"text":"六"}}]}`)
	nodes = append(nodes, `{"id":"auto","type":"core.slider","props":{"perView":{"desktop":1},"autoplay":0.3,"loop":true,"showArrows":true,"showDots":true},"children":[{"id":"a1","type":"core.heading","props":{"text":"一"}},{"id":"a2","type":"core.heading","props":{"text":"二"}},{"id":"a3","type":"core.heading","props":{"text":"三"}}]}`)
	for _, mode := range []string{"none", "icon", "background", "number"} {
		var items []string
		for i := 0; i < 6; i++ {
			items = append(items, fmt.Sprintf(`{"visualType":"%s","image":"https://example.test/matrix-image.svg","iconText":"0%d","title":"信息卡 %d"}`, mode, i, i))
		}
		nodes = append(nodes, fmt.Sprintf(`{"id":"ifc%s","type":"core.infoboxcarousel","props":{"items":[%s],"perView":3,"gap":24,"loop":true,"showArrows":true,"showDots":true}}`, mode, strings.Join(items, ",")))
	}
	nodes = append(nodes, `{"id":"outer","type":"core.slider","props":{"showArrows":true,"showDots":true,"loop":true},"children":[{"id":"inner","type":"core.slider","props":{"showArrows":true,"showDots":true,"loop":true},"children":[{"id":"in1","type":"core.heading","props":{"text":"内一"}},{"id":"in2","type":"core.heading","props":{"text":"内二"}}]},{"id":"out2","type":"core.heading","props":{"text":"外二"}}]}`)
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + strings.Join(nodes, ",") + "]}"
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	cp, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatal(err)
	}
	result, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatal(err)
	}
	result = strings.Replace(result, "</head>", "<style>.sky-slide{min-height:160px}</style></head>", 1)
	return strings.Replace(result, "</body>", `<button id="outside">组件外</button></body>`, 1)
}

func TestSliderCompiledBrowserMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过耗时约 100s 的 Chromium 矩阵测试（去掉 -short 以完整运行）")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core"); err != nil {
		t.Skip("未安装独立 Chromium 驱动")
	}
	doc := compiledSliderMatrix(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/matrix-image.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80"><rect width="120" height="80" fill="teal"/></svg>`))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	}))
	defer server.Close()
	cmd := exec.Command(node, "slider_compiled_browser_test.cjs", server.URL)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("真实产物 Chromium 验收失败: %v", err)
	}
}
