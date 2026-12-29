package workbenchhttp

import (
	"bytes"
	dom "golang.org/x/net/html"
	"html"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorHostBrowserFixture 启动一个仅由 embed 资产与宿主桩组成的编辑器页面，
// 用真实 Chrome 覆盖 page / block / template / instance 四种宿主 × 三视口，
// 验证选择/联动/属性/撤销重做/预览禁写/保存冲突/块回跳/发布失败。
//
// 生产应用鉴权环境不可得时，这是「编辑器工具 + 应用宿主适配」的行为验收；
// 不冒充真实后台登录链路的验收。
func TestEditorHostBrowserFixture(t *testing.T) {
	runEditorHostBrowser(t, "editor_host_browser.cjs", "EDITOR-BROWSER-OK")
}

func TestEditorExitBrowser(t *testing.T) {
	runEditorHostBrowser(t, "editor_exit_browser.cjs", "EDITOR-EXIT-OK")
}

func runEditorHostBrowser(t *testing.T, filename, marker string) {
	t.Helper()
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("浏览器夹具按需启用：GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/http -run TestEditorHostBrowserFixture")
	}
	router := editorHostRouter(t)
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
		t.Fatal("浏览器夹具需要 node")
	}
	script, err := filepath.Abs("../fixtures/" + filename)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, script)
	cmd.Env = append(os.Environ(), "GOWP_EDITOR_BASE_URL="+origin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("浏览器夹具失败: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), marker) {
		t.Fatalf("浏览器夹具未报告成功:\n%s", out)
	}
	t.Log(string(out))
}

func editorHostRouter(t *testing.T) *web.Router {
	t.Helper()
	router := web.New(nil)
	renderer := templates.NewJetHTMLRender("../../../templates", true)
	router.SetRenderer(renderer)
	staticFS, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	router.StaticFS("/static", staticFS)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(http.StatusNoContent) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})

	// 宿主桩：保存第一次冲突、第二次成功；构建失败；发布成功。
	// 每个视口先调 /qa/reset 开始新一代；每代第一次保存返回 409，重试成功。
	var conflicted atomic.Bool
	router.POST("/qa/reset", func(c *web.Ctx) {
		conflicted.Store(false)
		c.WriteHeader(http.StatusNoContent)
	})
	save := func(c *web.Ctx) {
		raw, _ := c.GetRawData()
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		// 实例跟随模板时，只有明确确认分离才能保存。这不是版本冲突。
		if c.Request().URL.Path == "/workbench/instance/save" {
			if body["confirmDetach"] != true {
				c.JSON(http.StatusConflict, map[string]any{
					"code": 409, "message": "这次修改会让本站此页独立排版，后续模板更新不再同步。确认保存并发布所有语言版本？",
					"data": map[string]any{"errorKey": workbenchenums.ErrDetachConfirmRequired},
				})
				return
			}
			c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": 2, "renderMode": "document"}})
			return
		}
		block := c.Request().URL.Path == "/admin/blocks/save-content"
		if !conflicted.Swap(true) {
			if block {
				c.Bytes(http.StatusConflict, "text/html; charset=utf-8", []byte(`<p data-ui-error>版本冲突：请先核对修订历史</p>`))
				return
			}
			c.JSON(http.StatusConflict, map[string]any{"code": 409, "message": "版本冲突：请先核对修订历史"})
			return
		}
		if block {
			c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(`<p role="status">已保存</p>`))
			return
		}
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": 2}})
	}
	for _, path := range []string{
		"/api/page/draft/save", "/admin/blocks/save-content",
		"/api/contenttemplate/update", "/workbench/instance/save",
	} {
		router.POST(path, save)
	}
	router.POST("/api/page/build", func(c *web.Ctx) {
		c.JSON(http.StatusInternalServerError, map[string]any{"code": 500, "message": "构建失败：请重试"})
	})
	router.POST("/api/page/publish", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": map[string]any{}})
	})
	router.POST("/workbench/inspector", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(`<details class="wb-inspector-group" data-wb-section="content" open><summary class="wb-inspector-section">内容</summary><div class="wb-field"><label>文本</label><input type="text" data-wb-path="text" data-wb-kind="text" value="你好"></div></details>`))
	})
	router.POST("/workbench/outline", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(`<ul><li><div class="wb-node is-selected" role="treeitem" tabindex="0" data-id="n1" data-type="core.text" draggable="true"><button class="wb-caret"></button><span class="wb-node-name" data-named="1">标题文本</span><span class="wb-node-actions"><button type="button" class="wb-node-action" data-wb-op="del">✕</button></span></div></li></ul>`))
	})
	preview := func(c *web.Ctx) {
		// 回显本次提交的文档，夹具据此区分「初始加载」与「刷新后重新渲染」。
		submitted := c.PostFormValue("draftDocument")
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="zh-CN"><body><div data-sky-id="n1" class="sky-c-n1" style="height:1600px">预览正文</div><pre id="preview-doc">`+html.EscapeString(submitted)+`</pre></body></html>`))
	}
	for _, path := range []string{"/workbench/preview", "/workbench/block/preview", "/workbench/template/preview"} {
		router.GET(path, preview)
		router.POST(path, preview)
	}
	// 块保存成功后的安全回跳目标。
	router.GET("/admin", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte("<!doctype html><title>后台首页</title><link rel=stylesheet href=/static/css/theme.min.css>"))
	})
	router.GET("/admin/blocks", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte("<!doctype html><title>块列表</title>"))
	})

	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"n1","type":"core.text","props":{"text":"你好"}}]}`
	// 版本冲突面板读取可重放的服务端文档，必须是 JSON 对象。
	router.GET("/api/page/detail", func(c *web.Ctx) {
		query := c.Request().URL.Query()
		if query.Get("projectId") != "proj" || (query.Get("id") != "p1" && query.Get("id") != "t1") {
			c.JSON(http.StatusNotFound, map[string]any{"code": 404})
			return
		}
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": 2, "draftDocument": json.RawMessage(doc)}})
	})
	type mode struct {
		name, preview, meta string
		data                map[string]any
	}
	modes := []mode{
		{
			name: "page", preview: "/workbench/preview?id=p1&editor=1",
			meta: `{"pageId":"p1","projectId":"proj","draftPath":"/demo","version":1,"target":{"type":"page","save":{"path":"/api/page/draft/save"},"saveBody":{"versionKey":"expectedVersion"}}}`,
			data: map[string]any{"isBlock": false, "isTemplate": false},
		},
		{
			name: "block", preview: "/workbench/block/preview?id=b1&editor=1",
			meta: `{"pageId":"b1","projectId":"proj","saveBase":"block","blockName":"页脚块","version":1,"returnUrl":"/admin/blocks","target":{"type":"block","save":{"path":"/admin/blocks/save-content"},"saveBody":{"idKey":"id","documentKey":"document","versionKey":"expectedVersion","extras":{"name":"blockName"}}}}`,
			data: map[string]any{"isBlock": true, "isTemplate": false},
		},
		{
			name: "template", preview: "/workbench/template/preview?id=t1&entityType=product&entityId=e1&editor=1",
			meta: `{"pageId":"t1","projectId":"proj","saveBase":"template","entityType":"product","entityId":"e1","version":1,"target":{"type":"template","save":{"path":"/api/contenttemplate/update"},"saveBody":{"idKey":"id","documentKey":"draftDocument"}}}`,
			data: map[string]any{"isBlock": false, "isTemplate": true, "isStructureTemplate": false, "previewQS": "id=t1&entityType=product&entityId=e1"},
		},
		{
			name: "instance", preview: "/workbench/template/preview?instance=i1&entityType=product&entityId=e1&editor=1",
			meta: `{"pageId":"i1","projectId":"proj","saveBase":"instance","entityType":"product","entityId":"e1","version":1,"instanceMode":true,"renderMode":"template","target":{"type":"instance","save":{"path":"/workbench/instance/save"},"saveBody":{"idKey":"id","documentKey":"draftDocument","extras":{"projectId":"projectId"}}}}`,
			data: map[string]any{"isBlock": false, "isTemplate": true, "instanceMode": true, "renderModeLabel": "跟随模板", "previewQS": "instance=i1&entityType=product&entityId=e1"},
		},
	}

	renderPage := func(m mode) web.Middleware {
		var meta struct {
			PageID    string `json:"pageId"`
			ProjectID string `json:"projectId"`
		}
		if err := json.Unmarshal([]byte(m.meta), &meta); err != nil {
			t.Fatal(err)
		}
		return func(c *web.Ctx) {
			data := map[string]any{
				"title": "浏览器夹具", "csrf_token": "csrf-test", "jsVer": "test", "lang": "zh-CN",
				"pageId": meta.PageID, "previewURL": m.preview, "projectId": meta.ProjectID,
				"titleKind": m.name, "canAccess": func(path string, methods ...string) bool {
					return m.name == "page" && (path == "/api/block/create" || path == "/workbench/navigation/create") && len(methods) == 1 && methods[0] == "POST"
				}, "editorLang": "zh-CN", "projectLangs": []string{"zh-CN", "en-US"},
				"document": doc, "meta": m.meta, "schemas": `[]`,
				"t": func(key, fallback string) string { return fallback },
			}
			for k, v := range m.data {
				data[k] = v
			}
			// 工作台模板用请求级 t，和真实编辑器一样由响应 writer 携带渲染作用域。
			view.AttachScope(c)
			c.HTML(http.StatusOK, "workbench/layout.html", data)
		}
	}
	for _, m := range modes {
		router.GET("/"+m.name, renderPage(m))
	}

	return router
}

// TestEditorPreviewForms 为字段和端点门禁交付四个真实宿主的提交结构。
func TestEditorPreviewForms(t *testing.T) {
	router := editorHostRouter(t)
	var out bytes.Buffer
	for _, mode := range []string{"page", "block", "template", "instance"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/"+mode, nil))
		if w.Code != 200 {
			t.Fatalf("%s 渲染失败 %d", mode, w.Code)
		}
		root, err := dom.Parse(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for n := range root.Descendants() {
			if n.Type != dom.ElementNode || n.Data != "form" {
				continue
			}
			for _, a := range n.Attr {
				if a.Key != "id" || a.Val != "wb-preview-form" {
					continue
				}
				count++
				if err := dom.Render(&out, n); err != nil {
					t.Fatal(err)
				}
			}
		}
		if count != 1 {
			t.Fatalf("%s 预览表单数量 %d", mode, count)
		}
	}
	if path := os.Getenv("GOWP_PREVIEW_FORMS"); path != "" {
		if err := os.WriteFile(path, out.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
