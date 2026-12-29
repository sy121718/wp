package workbenchhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"

	"go_wp/pkg/web"
)

func newDiagnosticsRouter(t *testing.T) *web.Router {
	t.Helper()
	handle := &Handle{}
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.POST("/workbench/diagnostics", handle.Diagnostics)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func postDiagnostics(t *testing.T, router *web.Router, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/diagnostics", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)
	return recorder
}

// 成功路径：诊断是成功响应的一部分，问题清单按严重度与路径渲染，不改任何状态。
func TestDiagnosticsRendersIssues(t *testing.T) {
	router := newDiagnosticsRouter(t)
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"empty-text","type":"core.text","props":{"mode":"plaintext","text":""}},` +
		`{"id":"mystery","type":"core.unknown"}]}`
	recorder := postDiagnostics(t, router, `{"document":`+doc+`}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d：%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`data-wb-diag-list`,
		`data-wb-node="empty-text"`,
		`root[0]`,
		`core.text`,
		`data-wb-node="mystery"`,
		`root[1]`,
		`core.unknown`,
		"未完成",
		"严重",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("问题清单缺少 %q\n%s", want, body)
		}
	}
}

// 空文档：未发现问题时给空态，而不是空白片段。
func TestDiagnosticsEmptyState(t *testing.T) {
	router := newDiagnosticsRouter(t)
	recorder := postDiagnostics(t, router, `{"document":{"settings":{"layout":{"mode":"full"}},"root":[]}}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d：%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "data-wb-diag-empty") {
		t.Errorf("应输出空态标记，实际：%s", recorder.Body.String())
	}
}

// 页面级问题：文档可解析但 settings 缺版心模式时，问题定位到 settings 而非某个节点。
func TestDiagnosticsReportsPageLevelIssue(t *testing.T) {
	router := newDiagnosticsRouter(t)
	recorder := postDiagnostics(t, router, `{"document":{"settings":{},"root":[]}}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d：%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "settings.layout.mode") {
		t.Errorf("页面级问题应带明确路径 settings.layout.mode，实际：%s", body)
	}
}

// 非法输入：缺文档、坏 JSON 与非对象文档都是 400，且不进入诊断。
func TestDiagnosticsRejectsInvalidInput(t *testing.T) {
	router := newDiagnosticsRouter(t)
	for _, body := range []string{`{}`, `{"document":`, `{"document":"not-an-object"}`} {
		recorder := postDiagnostics(t, router, body)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("请求 %s 状态码 = %d，期望 400", body, recorder.Code)
		}
	}
}

// 工作台外壳提供检查入口与检查面板：入口是既有面板切换，面板表单走写基座。
func TestWorkbenchLayoutHasDiagnosticsPanel(t *testing.T) {
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/workbench", func(c *web.Ctx) {
		c.HTML(http.StatusOK, "workbench/layout", map[string]any{
			"title": "测试页", "pageId": "p-1", "isBlock": false, "draftPath": "/about",
			"version": int64(3), "document": `{"settings":{},"root":[]}`, "meta": `{}`,
			"schemas": `{}`, "previewURL": "/workbench/preview?id=p-1&editor=1", "jsVer": "test-1",
		})
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/workbench", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d：%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`data-wb-view="diagnostics"`,
		`id="wb-panel-diagnostics"`,
		`id="wb-diagnostics-body"`,
		`method="post" action="/workbench/diagnostics" novalidate`,
		`data-write-builder="workbench-diagnostics"`,
		`data-write-target="#wb-diagnostics-body" data-write-swap="morph" data-write-sync="replace"`,
		`id="wb-diagnostics-run"`,
		`id="wb-perf-status"`,
		`id="wb-perf-list"`,
		`id="wb-perf-item"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("工作台外壳缺少 %q", want)
		}
	}
}
