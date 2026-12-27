package workbenchhttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/internal/templates"

	view "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func newInspectorRouter(t *testing.T) *web.Router {
	t.Helper()
	handle := &Handle{}
	router := web.New(nil)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	view.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Group("").Fragment().POST("/workbench/inspector", handle.InspectorPanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func TestInspectorPanelRendersFields(t *testing.T) {
	router := newInspectorRouter(t)
	doc := `{"settings":{},"root":[{"id":"h1","type":"core.heading","props":{"text":"你好","tag":"h2","advanced":{"opacity":80,"radius":{"desktop":{"topLeft":"8px"}},"color":{"desktop":"#ff0000"}}}}]}`
	form := url.Values{"nodeId": {"h1"}, "document": {doc}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"内容",
		`data-wb-path="text"`,
		">你好<",
		`data-wb-path="tag"`,
		`<option value="h2" selected>`,
		`data-wb-path="advanced.opacity"`,
		`data-wb-slot="advanced.width"`,
		`data-wb-slot="advanced.height"`,
		`value="80"`,
		"wb-inspector-group",

		`data-wb-slot="advanced.color"`,
		`data-wb-enhance="corners"`,
		// 通用层圆角是三端结构：合并控件挂在桌面左上，客户端按当前设备读写。
		`data-wb-slot="advanced.radius.desktop.topLeft"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("面板缺少 %q\n%s", want, body)
		}
	}
}

// 条件显示与自定义宽高比都是共享控件机制，这里从真实渲染的面板确认契约：
// 包裹层常驻 DOM（前端就地翻转 hidden），ratio 由一个值载体 + 两个数字框组成。
func imagePanel(t *testing.T, props string) string {
	t.Helper()
	router := newInspectorRouter(t)
	doc := `{"settings":{},"root":[{"id":"i1","type":"core.image","props":` + props + `}]}`
	form := url.Values{"nodeId": {"i1"}, "document": {doc}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	return recorder.Body.String()
}

func TestInspectorPanelConditionalLinkFields(t *testing.T) {
	// 默认点击动作 = 无：链接三件套渲染但隐藏。
	body := imagePanel(t, `{"src":"https://example.test/a.png"}`)
	for _, want := range []string{
		`data-wb-showif="clickAction:link" hidden`,
		`data-wb-path="link"`,
		`data-wb-path="linkTarget"`,
		`data-wb-path="linkRel"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("面板缺少 %q\n%s", want, body)
		}
	}
	// 打开链接：同一批字段可见（hidden 不出现）。
	body = imagePanel(t, `{"src":"https://example.test/a.png","clickAction":"link"}`)
	if strings.Contains(body, `data-wb-showif="clickAction:link" hidden`) {
		t.Errorf("clickAction=link 时链接字段不该隐藏\n%s", body)
	}
	// 比例只由公共三端几何字段承载，客户端增强槽读取有效值。
	body = imagePanel(t, `{"src":"https://example.test/a.png","advanced":{"aspectRatio":{"desktop":"10 / 10","mobile":"4 / 3"}}}`)
	for _, want := range []string{`data-wb-slot="advanced.aspectRatio"`, `data-wb-enhance="rtext"`} {
		if !strings.Contains(body, want) {
			t.Errorf("公共比例控件缺少 %q", want)
		}
	}
	if strings.Contains(body, `data-wb-ratio-part=`) {
		t.Error("残留图片专属比例控件")
	}

}

// 图片组件的「内容」分组只能有一份：客户端 imageSourceField 走 sectionFor，
// 它曾因 querySelector 不比对自身而在分组内又建一个同名分组，图片地址落进折叠空壳。
// 服务端片段是所有客户端分组的宿主，这里守住「只有一个 content 分组」的前提。
func TestImagePanelSingleContentSection(t *testing.T) {
	body := imagePanel(t, `{"src":"https://example.test/a.png"}`)
	if got := strings.Count(body, `data-wb-section="content"`); got != 1 {
		t.Fatalf("内容分组出现 %d 次，期望 1\n%s", got, body)
	}
}
func TestInspectorPanelEmptyState(t *testing.T) {
	router := newInspectorRouter(t)
	form := url.Values{"nodeId": {"missing"}, "document": {`{"settings":{},"root":[]}`}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "选择组件") {
		t.Errorf("应输出空态提示，实际: %s", recorder.Body.String())
	}
}

func fetchInspectorPanel(t *testing.T, router *web.Router, tab string) string {
	t.Helper()
	doc := `{"settings":{},"root":[{"id":"h1","type":"core.heading","props":{"text":"你好","tag":"h2","advanced":{"opacity":80,"color":{"desktop":"#ff0000"}}}}]}`
	form := url.Values{"nodeId": {"h1"}, "document": {doc}, "tab": {tab}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	return recorder.Body.String()
}

func TestInspectorPanelTabFiltering(t *testing.T) {
	router := newInspectorRouter(t)

	content := fetchInspectorPanel(t, router, "content")
	if !strings.Contains(content, `data-wb-path="text"`) {
		t.Errorf("content 页签缺少内容字段\n%s", content)
	}
	if strings.Contains(content, `data-wb-path="advanced.opacity"`) {
		t.Errorf("content 页签不应包含样式字段\n%s", content)
	}

	style := fetchInspectorPanel(t, router, "style")
	if !strings.Contains(style, `data-wb-path="advanced.opacity"`) {
		t.Errorf("style 页签缺少样式字段\n%s", style)
	}
	if strings.Contains(style, `data-wb-path="text"`) {
		t.Errorf("style 页签不应包含内容字段\n%s", style)
	}

	logic := fetchInspectorPanel(t, router, "logic")
	if !strings.Contains(logic, `data-wb-slot="advanced.workflow"`) {
		t.Errorf("触发器页签缺少 advanced.workflow")
	}
	for _, key := range []string{`data-wb-path="advanced.syncGroup"`, `data-wb-path="advanced.syncRole"`} {
		if strings.Contains(logic, key) {
			t.Errorf("不支持联动的文本节点不应显示 %s", key)
		}
	}
	// 支持联动的组件（tabs）应完整显示工作流与联动组/角色。
	tabsDoc := `{"settings":{},"root":[{"id":"tb1","type":"core.tabs","props":{"tabs":[{"label":"甲"}]}}]}`
	tabsForm := url.Values{"nodeId": {"tb1"}, "document": {tabsDoc}, "tab": {"logic"}}
	tabsRec := httptest.NewRecorder()
	tabsReq := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(tabsForm.Encode()))
	tabsReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(tabsRec, tabsReq)
	tabsLogic := tabsRec.Body.String()
	for _, key := range []string{`data-wb-slot="advanced.workflow"`, `data-wb-path="advanced.syncGroup"`, `data-wb-path="advanced.syncRole"`} {
		if !strings.Contains(tabsLogic, key) {
			t.Errorf("tabs 触发器页签缺少 %s", key)
		}
	}
	if strings.Count(logic, "data-wb-section=") != 1 {
		t.Error("触发器页签混入其它分组")
	}
	for _, tab := range []string{"content", "layout", "style", "motion"} {
		if strings.Contains(fetchInspectorPanel(t, router, tab), `data-wb-section="logic"`) {
			t.Errorf("%s 页签不应重复显示触发器", tab)
		}
	}

	all := fetchInspectorPanel(t, router, "")
	if !strings.Contains(all, `data-wb-path="text"`) || !strings.Contains(all, `data-wb-path="advanced.opacity"`) {
		t.Errorf("空 tab 应渲染全部字段\n%s", all)
	}
}

func TestInspectorPanelRichTextSlot(t *testing.T) {
	router := newInspectorRouter(t)
	doc := `{"settings":{},"root":[{"id":"cd1","type":"core.card","props":{"title":"卡片","text":"<p>正文</p>"}}]}`
	form := url.Values{"nodeId": {"cd1"}, "document": {doc}, "tab": {"content"}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`data-wb-slot="text"`,
		`data-wb-enhance="richtext"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("面板缺少 %q\n%s", want, body)
		}
	}

	if strings.Contains(body, `data-wb-path="text"`) {
		t.Errorf("富文本字段不应直出输入框\n%s", body)
	}
}

func TestInspectorPanelBoxSpacingSlot(t *testing.T) {
	router := newInspectorRouter(t)
	doc := `{"settings":{},"root":[{"id":"c1","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{}},"advanced":{"padding":{"desktop":{"top":"10px","right":"20px","bottom":"10px","left":"20px"}},"margin":{"desktop":{"top":"auto","right":"auto","bottom":"auto","left":"auto"}}}}}]}`

	form := url.Values{"nodeId": {"c1"}, "document": {doc}, "tab": {"style"}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		`data-wb-slot="advanced.padding"`,
		`data-wb-enhance="spacing"`,
		`data-wb-slot="advanced.margin"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("面板缺少 %q\n%s", want, body)
		}
	}
}
