package workbenchhttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func postInspector(t *testing.T, doc, nodeID, tab string) string {
	t.Helper()
	router := newInspectorRouter(t)
	form := url.Values{"nodeId": {nodeID}, "document": {doc}, "tab": {tab}}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码 %d", recorder.Code)
	}
	return recorder.Body.String()
}

const accordionDoc = `{"settings":{},"root":[{"id":"acc1","type":"core.accordion",` +
	`"props":{"items":[{"title":"第一项","open":true},{"title":"第二项"}]},` +
	`"children":[{"id":"c1","type":"core.text","props":{}},{"id":"c2","type":"core.text","props":{}}]}]}`

func TestInspectorPanelRendersAccordionRepeater(t *testing.T) {
	body := postInspector(t, accordionDoc, "acc1", "content")
	for _, want := range []string{
		`data-wb-rep="core.accordion"`,
		`data-wb-rep-field="title"`,
		`data-wb-rep-input="0"`,
		`value="第一项"`,
		`placeholder="折叠项1 标题"`,
		`data-wb-rep-extra="open" data-wb-rep-index="0" checked`,
		`data-wb-rep-op="move" data-wb-rep-index="0" data-wb-rep-to="1"`,
		`data-wb-rep-op="remove" data-wb-rep-index="1"`,
		`data-wb-rep-op="add"`,
		`折叠项与面板数量一致（2）`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("面板缺少 %q\n%s", want, body)
		}
	}

	if strings.Contains(body, "&lt;div class=") || strings.Contains(body, "data-wb-rep=&quot;") {
		t.Errorf("骨架被转义了 —— 模板分支少了 | unsafe：\n%s", body)
	}
}

func TestInspectorPanelRepeaterCountMismatch(t *testing.T) {
	doc := `{"settings":{},"root":[{"id":"acc1","type":"core.accordion",` +
		`"props":{"items":[{"title":"唯一一项"}]},` +
		`"children":[{"id":"c1","type":"core.text","props":{}},{"id":"c2","type":"core.text","props":{}}]}]}`
	body := postInspector(t, doc, "acc1", "content")
	if !strings.Contains(body, "数量不一致（折叠项 1 个 / 面板 2 个）") {
		t.Errorf("应有数量不一致提示：\n%s", body)
	}
	if !strings.Contains(body, "var(--c-danger") {
		t.Error("不一致时应标红")
	}
}

func TestInspectorPanelRepeaterTabs(t *testing.T) {
	doc := `{"settings":{},"root":[{"id":"t1","type":"core.tabs",` +
		`"props":{"tabs":[{"label":"概览"},{"label":"参数"}]},` +
		`"children":[{"id":"p1","type":"core.text","props":{}},{"id":"p2","type":"core.text","props":{}}]}]}`
	body := postInspector(t, doc, "t1", "content")
	for _, want := range []string{
		`data-wb-rep="core.tabs"`,
		`data-wb-rep-field="label"`,
		`value="概览"`,
		`placeholder="页签1 标签"`,
		`页签与面板数量一致（2）`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("页签面板缺少 %q\n%s", want, body)
		}
	}

	if strings.Contains(body, "data-wb-rep-extra") {
		t.Error("页签面板不该有额外字段控件")
	}
}

// 条目里的图标/链接/媒体必须能在面板里直接改，且主文案输入排在附加字段之前。
func TestInspectorPanelRepeaterRichExtras(t *testing.T) {
	doc := `{"settings":{},"root":[{"id":"dock1","type":"core.dockmenu",` +
		`"props":{"items":[{"label":"首页","icon":"house","url":"/"}]}}]}`
	body := postInspector(t, doc, "dock1", "content")
	for _, want := range []string{
		`data-wb-rep="core.dockmenu"`,
		`data-wb-rep-extra="icon" data-wb-rep-index="0" data-wb-rep-kind="icon" value="house"`,
		`data-wb-rep-icon="0" data-wb-rep-extra-key="icon"`,
		`data-wb-rep-extra="url" data-wb-rep-index="0" data-wb-rep-kind="text" value="/"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("图标菜单面板缺少 %q\n%s", want, body)
		}
	}
	labelAt := strings.Index(body, `data-wb-rep-input="0"`)
	iconAt := strings.Index(body, `data-wb-rep-extra="icon"`)
	if labelAt < 0 || iconAt < 0 || labelAt > iconAt {
		t.Errorf("主文案输入必须排在附加字段之前（label=%d icon=%d）", labelAt, iconAt)
	}
}

// 媒体类附加字段渲染成「输入框 + 媒体库按钮」，不再让作者手抄路径。
func TestInspectorPanelRepeaterMediaExtra(t *testing.T) {
	doc := `{"settings":{},"root":[{"id":"av1","type":"core.avatarsel",` +
		`"props":{"people":[{"label":"阿青","avatar":"/media/a.png"}]}}]}`
	body := postInspector(t, doc, "av1", "content")
	for _, want := range []string{
		`data-wb-rep="core.avatarsel"`,
		`data-wb-rep-extra="avatar" data-wb-rep-index="0" data-wb-rep-kind="media" value="/media/a.png"`,
		`data-wb-rep-media="0" data-wb-rep-extra-key="avatar"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("头像面板缺少 %q\n%s", want, body)
		}
	}
}

func TestInspectorPanelRepeaterHiddenOnStyleTab(t *testing.T) {
	if body := postInspector(t, accordionDoc, "acc1", "style"); strings.Contains(body, "data-wb-rep=") {
		t.Errorf("样式页签不该出现重复项面板：\n%s", body)
	}
}
