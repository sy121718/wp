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
	if !strings.Contains(body, "wb-rep-mismatch") {
		t.Error("不一致时应挂上 wb-rep-mismatch 类（颜色由 editor.css 负责）")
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

	// core.tabs 的 AlignedRepeater 显式声明了 Extra{Key:"icon"}（pkg/builder/components/tabs/tabs.go:48），
	// 面板必须渲染该字段；反过来仍要守住「不要凭空多出别的附加字段」。
	if !strings.Contains(body, `data-wb-rep-extra="icon"`) {
		t.Error("页签条目声明了 icon 附加字段，面板应渲染图标控件")
	}
	if strings.Contains(body, `data-wb-rep-extra="link"`) || strings.Contains(body, `data-wb-rep-extra="media"`) {
		t.Error("页签面板不该有链接或媒体附加字段控件")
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
	doc := `{"settings":{},"root":[{"id":"fabm1","type":"core.fabmenu",` +
		`"props":{"actions":[{"label":"扫码关注","kind":"qr","image":"/media/qr.png"}]}}]}`
	body := postInspector(t, doc, "fabm1", "content")
	for _, want := range []string{
		`data-wb-rep="core.fabmenu"`,
		`data-wb-rep-extra="image" data-wb-rep-index="0" data-wb-rep-kind="media" value="/media/qr.png"`,
		`data-wb-rep-media="0" data-wb-rep-extra-key="image"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("媒体附加字段面板缺少 %q\n%s", want, body)
		}
	}
}

func TestInspectorPanelRepeaterHiddenOnStyleTab(t *testing.T) {
	if body := postInspector(t, accordionDoc, "acc1", "style"); strings.Contains(body, "data-wb-rep=") {
		t.Errorf("样式页签不该出现重复项面板：\n%s", body)
	}
}

// 行内下拉与条件字段：行为决定显示哪个目标输入，二维码行不显示链接输入。
func TestInspectorPanelRepeaterSelectExtras(t *testing.T) {
	doc := `{"settings":{},"root":[{"id":"fab1","type":"core.fabmenu",` +
		`"props":{"actions":[` +
		`{"label":"在线咨询","icon":"message-circle","kind":"link","url":"/contact"},` +
		`{"label":"关注我们","icon":"qr-code","kind":"qr","image":"/static/img/qr-sample.svg"}]}}]}`
	body := postInspector(t, doc, "fab1", "content")
	for _, want := range []string{
		`data-wb-rep-extra="kind" data-wb-rep-index="0" data-wb-rep-kind="select"`,
		`<option value="link" selected>打开链接</option>`,
		`<option value="qr" selected>显示二维码</option>`,
		`data-wb-rep-cond="kind=link"`,
		`data-wb-rep-cond="kind=qr"`,
		`data-wb-rep-kind="media" value="/static/img/qr-sample.svg"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("浮动菜单条目面板缺少 %q\n%s", want, body)
		}
	}
}

// 稳定路径 + 批量导入/清空：路径用 data-wb-rep-path（不能被检查器的 data-wb-path 委托接走）；
// 两个按钮走既有 repeater op 委托，由客户端解析 JSON 一次提交。
func TestInspectorPanelRepeaterBatchAndPath(t *testing.T) {
	body := postInspector(t, accordionDoc, "acc1", "content")
	for _, want := range []string{
		`data-wb-rep-index="0" data-wb-rep-path="items[0].title"`,
		`data-wb-rep-index="1" data-wb-rep-path="items[1].title"`,
		`data-wb-rep-batch`,
		`data-wb-rep-op="import"`,
		`data-wb-rep-op="clear"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("重复项面板缺少 %q\n%s", want, body)
		}
	}
	// 批量控件不得带 data-wb-path：否则外层委托会把 JSON 字符串当成单个字段写坏数组。
	if strings.Contains(body, `data-wb-rep-batch" data-wb-path`) || strings.Contains(body, `data-wb-path="items"`) {
		t.Errorf("批量控件不能走 data-wb-path 委托：\n%s", body)
	}
}
