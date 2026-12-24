package workbenchhttp

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/csp"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"golang.org/x/net/html"
)

// extractClassHTML 从编译产物里取含指定 class 的元素 outerHTML。
func extractClassHTML(pageHTML, class string) string {
	root, err := html.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return ""
	}
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "class" && strings.Contains(" "+a.Val+" ", " "+class+" ") {
					found = n
					return
				}
			}
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(root)
	if found == nil {
		return ""
	}
	var b strings.Builder
	if err := html.Render(&b, found); err != nil {
		return ""
	}
	return b.String()
}

// TestEditorSandboxSmokeBrowser 是真浏览器冒烟：sandbox="allow-scripts" 画布 iframe 下
// 桥通道握手、点击选中、局部回写（wb-patch）、撤销、设备切换、几何层安装（iframe 内）
// 与父页不可读画布文档都成立；控制台无错误、无 CSP 违规。
//
// 按需启用：GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http -run TestEditorSandboxSmokeBrowser
func TestEditorSandboxSmokeBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("浏览器冒烟按需启用：GOWP_EDITOR_BROWSER=1")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	router := web.New(nil)
	renderer := templates.NewJetHTMLRender("../../../../templates", true)
	router.SetRenderer(renderer)
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	router.StaticFS("/static", assets)

	docJSON := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"n1","type":"core.text","props":{"text":"你好","advanced":{"margin":{"desktop":{"top":"40px","left":"40px"}}}}}]}`
	compilePreview := func(c *web.Ctx) {
		draft := docJSON
		if c.Request().Method == http.MethodPost {
			if posted := strings.TrimSpace(c.PostFormValue("draftDocument")); posted != "" {
				draft = posted
			}
		}
		page, err := builder.ParsePage([]byte(draft))
		if err != nil {
			c.String(http.StatusInternalServerError, "%v", err)
			return
		}
		compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithNodeStyles(),
			builder.WithCompileMode(builder.CompileModePreview), builder.WithCanvasSlotFrames())
		if err != nil {
			c.String(http.StatusInternalServerError, "%v", err)
			return
		}
		html, err := builder.RenderDocument(compiled)
		if err != nil {
			c.String(http.StatusInternalServerError, "%v", err)
			return
		}
		html = injectEditorBridge(html, func(_, fb string) string { return fb })
		c.SetHeader("Content-Security-Policy", csp.VisitorPolicy)
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(html))
	}
	router.GET("/workbench/preview", compilePreview)
	router.POST("/workbench/preview", compilePreview)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(http.StatusNoContent) })
	// 节点片段端点：按编辑器提交的 node 编译出该节点的 HTML 与节点样式，走真实 wb-patch 局部替换。
	router.POST("/workbench/preview/node", func(c *web.Ctx) {
		raw, _ := c.GetRawData()
		var req struct {
			Node json.RawMessage `json:"node"`
		}
		if err := json.Unmarshal(raw, &req); err != nil || len(req.Node) == 0 {
			c.SetHeader("Content-Type", "application/json")
			c.String(http.StatusBadRequest, `{"code":400,"message":"bad node"}`)
			return
		}
		var nodeMap map[string]any
		if err := json.Unmarshal(req.Node, &nodeMap); err != nil {
			c.SetHeader("Content-Type", "application/json")
			c.String(http.StatusBadRequest, `{"code":400,"message":"bad node"}`)
			return
		}
		nodeID, _ := nodeMap["id"].(string)
		draft := `{"settings":{"layout":{"mode":"full"}},"root":[` + string(req.Node) + `]}`
		page, perr := builder.ParsePage([]byte(draft))
		if perr != nil {
			c.String(http.StatusInternalServerError, "%v", perr)
			return
		}
		compiled, cerr := builder.Compile(page, builder.WithComponentSet(set), builder.WithNodeStyles(),
			builder.WithCompileMode(builder.CompileModePreview))
		if cerr != nil {
			c.String(http.StatusInternalServerError, "%v", cerr)
			return
		}
		full, rerr := builder.RenderDocument(compiled)
		if rerr != nil {
			c.String(http.StatusInternalServerError, "%v", rerr)
			return
		}
		nodeHTML := extractClassHTML(full, "sky-c-"+nodeID)
		css := ""
		if m := regexp.MustCompile(`(?s)<style data-node-style="` + regexp.QuoteMeta(nodeID) + `">(.*?)</style>`).FindStringSubmatch(full); m != nil {
			css = m[1]
		}
		payload, _ := json.Marshal(map[string]any{"code": 200, "message": "", "data": map[string]any{"html": nodeHTML, "css": css}})
		c.SetHeader("Content-Type", "application/json")
		c.Bytes(http.StatusOK, "application/json", payload)
	})
	router.POST("/workbench/inspector", func(c *web.Ctx) {
		c.SetHeader("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, `<div data-wb-section="content"><div class="wb-field"><label>文本</label><input type="text" data-wb-path="text" data-wb-kind="text" value="你好"></div></div>`)
	})
	router.POST("/workbench/outline", func(c *web.Ctx) {
		c.SetHeader("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, `<ul><li><div class="wb-node" role="treeitem" tabindex="0" data-id="n1" data-type="core.text" draggable="true"><span class="wb-node-name">文本</span></div></li></ul>`)
	})
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.SetHeader("Content-Type", "application/json")
		c.String(http.StatusOK, `{"code":200,"data":{"list":[],"total":0}}`)
	})
	metaJSON := `{"pageId":"p1","projectId":"proj","draftPath":"/demo","version":1,"target":{"type":"page","save":{"path":"/api/page/draft/save"},"saveBody":{"versionKey":"expectedVersion"}}}`
	router.GET("/editor", func(c *web.Ctx) {
		data := map[string]any{
			"title": "沙箱冒烟", "csrf_token": "csrf-test", "jsVer": "test", "lang": "zh-CN",
			"pageId": "p1", "previewURL": "/workbench/preview?editor=1",
			"document": docJSON, "meta": metaJSON, "schemas": `[]`,
			"isBlock": false, "isTemplate": false,
			"t": func(key, fallback string) string { return fallback },
		}
		view.AttachScope(c)
		c.HTML(http.StatusOK, "workbench/layout.html", data)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: router, ReadHeaderTimeout: 3 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	origin := "http://" + listener.Addr().String()

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("沙箱冒烟需要 node")
	}
	script, err := filepath.Abs("../fixtures/editor_sandbox_smoke.cjs")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, nodeBin, script)
	cmd.Env = append(os.Environ(), "GOWP_EDITOR_BASE_URL="+origin)
	var captured bytes.Buffer
	cmd.Stdout = io.MultiWriter(&captured, os.Stdout)
	cmd.Stderr = io.MultiWriter(&captured, os.Stderr)
	runErr := cmd.Run()
	out := captured.String()
	if runErr != nil {
		t.Fatalf("沙箱冒烟失败: %v\n%s", runErr, out)
	}
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "SANDBOX-SMOKE ") {
			line = strings.TrimPrefix(l, "SANDBOX-SMOKE ")
		}
	}
	if line == "" {
		t.Fatalf("未找到 SANDBOX-SMOKE 结果行: %s", out)
	}
	var got struct {
		Errors   []string `json:"errors"`
		CSP      []string `json:"csp"`
		Isolated bool     `json:"isolated"`
		Selected string   `json:"selected"`
		Device   string   `json:"device"`
		Patched  bool     `json:"patched"`
		Undone   bool     `json:"undone"`
	}
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		t.Fatalf("解析冒烟结果失败: %v\n%s", err, line)
	}
	if len(got.Errors) > 0 {
		t.Errorf("控制台/页面错误: %v", got.Errors)
	}
	if len(got.CSP) > 0 {
		t.Errorf("画布出现 CSP 违规: %v", got.CSP)
	}
	if !got.Isolated {
		t.Error("父页仍能读取画布 contentDocument：sandbox 未生效")
	}
	if got.Selected != "n1" {
		t.Errorf("画布点击选中未联动，selectedId=%q", got.Selected)
	}
	if !got.Patched || !got.Undone {
		t.Errorf("局部回写/撤销未生效：patched=%v undone=%v", got.Patched, got.Undone)
	}
	if got.Device != "mobile" {
		t.Errorf("设备切换未生效：device=%q", got.Device)
	}
}
