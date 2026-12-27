package builder

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

// workflowPageJSON 造一页带工作流的文档：按钮触发，两个目标节点（show / load）。
func workflowPageJSON(t *testing.T) string {
	t.Helper()
	wf := map[string]any{"rules": []any{
		map[string]any{
			"trigger": map[string]any{"type": "click", "block": true},
			"when": map[string]any{"leaves": []any{
				map[string]any{"source": "url", "key": "utm_source", "op": "eq", "value": "ad"},
			}},
			"actions": []any{
				map[string]any{"type": "show", "target": "panel"},
				map[string]any{"type": "addclass", "target": "panel", "value": "is-open"},
			},
		},
		map[string]any{
			"trigger": map[string]any{"type": "click"},
			"actions": []any{
				map[string]any{"type": "load", "target": "deferred"},
			},
			"once": true,
		},
	}}
	props, err := json.Marshal(map[string]any{
		"text":     "加载更多",
		"advanced": map[string]any{"workflow": wf},
	})
	if err != nil {
		t.Fatalf("造按钮 props 失败: %v", err)
	}
	return `[
		{"id":"wrap","type":"core.container","props":{},"children":[
			{"id":"btn","type":"core.button","props":` + string(props) + `},
			{"id":"panel","type":"core.heading","props":{"text":"面板标题"}},
			{"id":"deferred","type":"core.heading","props":{"text":"稍后加载的内容"}}
		]}
	]`
}

func compileWorkflowPage(t *testing.T, root string, mode CompileMode) *CompiledPage {
	t.Helper()
	page := frontendPage(t, root)
	compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(mode))
	if err != nil {
		t.Fatalf("%s 编译失败: %v", mode, err)
	}
	return compiled
}

func TestWorkflowEmitsRuleScriptAfterNode(t *testing.T) {
	compiled := compileWorkflowPage(t, workflowPageJSON(t), CompileModePublish)

	if strings.Count(compiled.HTML, `data-wb-wf="btn"`) != 1 {
		t.Fatalf("规则脚本应恰好一个:\n%s", compiled.HTML)
	}
	start := strings.Index(compiled.HTML, `<script type="application/json" data-wb-wf="btn">`)
	if start < 0 {
		t.Fatalf("缺少工作流脚本:\n%s", compiled.HTML)
	}
	open := len(`<script type="application/json" data-wb-wf="btn">`)
	end := strings.Index(compiled.HTML[start:], "</script>")
	if end < 0 {
		t.Fatalf("脚本未闭合:\n%s", compiled.HTML)
	}
	body := compiled.HTML[start+open : start+end]
	if strings.Contains(body, "\n") {
		t.Fatalf("JSON 必须紧凑单行: %s", body)
	}
	var back struct {
		Rules []struct {
			Trigger struct {
				Type  string `json:"type"`
				Block bool   `json:"block"`
			} `json:"trigger"`
			Actions []struct {
				Type   string `json:"type"`
				Target string `json:"target"`
			} `json:"actions"`
			Once bool `json:"once"`
		} `json:"rules"`
	}
	if err := json.Unmarshal([]byte(body), &back); err != nil {
		t.Fatalf("产物 JSON 解析失败: %v（%s）", err, body)
	}
	if len(back.Rules) != 2 || back.Rules[0].Trigger.Type != "click" || !back.Rules[0].Trigger.Block {
		t.Fatalf("规则往返丢字段: %+v", back.Rules)
	}
	if back.Rules[1].Actions[0].Type != "load" || !back.Rules[1].Once {
		t.Fatalf("第二条规则往返丢字段: %+v", back.Rules[1])
	}
	// 脚本落在按钮自己的 HTML 之后（同一父级里，跟随节点元素收尾）。
	btnIdx := strings.Index(compiled.HTML, `sky-c-btn`)
	if btnIdx < 0 || start < btnIdx {
		t.Fatalf("脚本应在按钮元素之后（btn=%d script=%d）", btnIdx, start)
	}
}

func TestWorkflowMarksTargetsAndLazy(t *testing.T) {
	compiled := compileWorkflowPage(t, workflowPageJSON(t), CompileModePublish)

	if !strings.Contains(compiled.HTML, `data-wb-wf-target="panel"`) {
		t.Fatalf("show 目标缺少 data-wb-wf-target:\n%s", compiled.HTML)
	}
	panelTag := startTagOf(compiled.HTML, "sky-c-panel")
	if strings.Contains(panelTag, "hidden") {
		t.Fatalf("show 目标不该初始隐藏: %s", panelTag)
	}

	deferredTag := startTagOf(compiled.HTML, "sky-c-deferred")
	for _, want := range []string{`data-wb-wf-target="deferred"`, "hidden", `data-wb-wf-lazy="1"`} {
		if !strings.Contains(deferredTag, want) {
			t.Fatalf("load 目标的起始标签缺少 %q: %s", want, deferredTag)
		}
	}

	if !strings.Contains(compiled.CSS, "[data-wb-wf-lazy] {") || !strings.Contains(compiled.CSS, "display: none !important") {
		t.Fatalf("样式表缺少 lazy 初始隐藏规则:\n%s", compiled.CSS)
	}
	if !strings.Contains(compiled.CSS, "[data-wb-wf-target][hidden] {") {
		t.Fatalf("样式表缺少 [data-wb-wf-target][hidden] 隐藏规则:\n%s", compiled.CSS)
	}
	if !strings.Contains(compiled.HTML, `<noscript><style>[data-wb-wf-lazy]{display:revert!important;visibility:visible!important}</style></noscript>`) {
		t.Fatalf("缺少关闭 JS 时的兜底:\n%s", compiled.HTML)
	}
	if strings.Count(compiled.HTML, "<noscript>") != 1 {
		t.Fatalf("noscript 兜底应只出现一次:\n%s", compiled.HTML)
	}
}

func TestWorkflowPreviewMarksWithoutHiding(t *testing.T) {
	compiled := compileWorkflowPage(t, workflowPageJSON(t), CompileModePreview)

	if !strings.Contains(compiled.HTML, `data-wb-wf-preview="1"`) {
		t.Fatalf("预览产物要带跳过标记（画布不执行）:\n%s", compiled.HTML)
	}
	if strings.Contains(compiled.HTML, `data-wb-wf-lazy="1"`) || strings.Contains(compiled.HTML, "<noscript>") {
		t.Fatalf("预览态不该隐藏目标、也不该出 noscript:\n%s", compiled.HTML)
	}
	if strings.Contains(compiled.CSS, "[data-wb-wf-lazy]") {
		t.Fatalf("预览态不该产出 lazy 隐藏样式:\n%s", compiled.CSS)
	}
	if !strings.Contains(compiled.HTML, `data-wb-wf-target="deferred"`) {
		t.Fatalf("预览态仍要标出目标节点（编辑器要能高亮）:\n%s", compiled.HTML)
	}
}

func TestWorkflowInteractivePreviewRunsRuntimeInReadOnlyMode(t *testing.T) {
	page := frontendPage(t, workflowPageJSON(t))
	compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePreview), WithInteractivePreview())
	if err != nil {
		t.Fatalf("交互预览编译失败: %v", err)
	}
	if strings.Contains(compiled.HTML, `data-wb-wf-preview="1"`) {
		t.Fatalf("独立交互预览不应带跳过标记:\n%s", compiled.HTML)
	}
	for _, want := range []string{`data-wb-wf-target="deferred"`, `data-wb-wf-lazy="1"`, "<noscript>"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("独立交互预览缺少 %q:\n%s", want, compiled.HTML)
		}
	}
	if !compiled.PreviewReadOnly {
		t.Fatalf("独立交互预览必须保持 PreviewReadOnly=true 以阻止真实写入")
	}
}

func TestWorkflowAbsentWhenNoRules(t *testing.T) {
	compiled := compileWorkflowPage(t, `[{"id":"plain","type":"core.heading","props":{"text":"没有工作流"}}]`, CompileModePublish)
	if strings.Contains(compiled.HTML, "data-wb-wf") {
		t.Fatalf("无规则页面不该产出任何工作流标记:\n%s", compiled.HTML)
	}
	if strings.Contains(compiled.CSS, "data-wb-wf") {
		t.Fatalf("无规则页面不该产出 lazy 样式:\n%s", compiled.CSS)
	}
}

func TestWorkflowMissingTargetFailsPublish(t *testing.T) {
	props, err := json.Marshal(map[string]any{
		"text": "按钮",
		"advanced": map[string]any{"workflow": map[string]any{"rules": []any{
			map[string]any{
				"trigger": map[string]any{"type": "click"},
				"actions": []any{map[string]any{"type": "show", "target": "ghost"}},
			},
		}}},
	})
	if err != nil {
		t.Fatalf("造 props 失败: %v", err)
	}
	page := frontendPage(t, `[{"id":"btn","type":"core.button","props":`+string(props)+`}]`)

	_, err = Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish))
	if err == nil || !strings.Contains(err.Error(), `指向不存在的节点: "ghost"`) {
		t.Fatalf("发布编译必须拒绝悬空目标，实际: %v", err)
	}
	// 预览/画布阶段放行：作者正在改名或刚删节点，画布不该整页失败。
	if _, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePreview)); err != nil {
		t.Fatalf("预览编译不该因悬空目标失败: %v", err)
	}
}

// 同一份文档两次编译必须逐字节相同（AGENTS.md 不变量 5）。
func TestWorkflowCompileIsDeterministic(t *testing.T) {
	root := workflowPageJSON(t)
	first := compileWorkflowPage(t, root, CompileModePublish)
	second := compileWorkflowPage(t, root, CompileModePublish)
	if first.HTML != second.HTML {
		t.Fatalf("两次编译 HTML 不一致（工作流引入了非确定性）")
	}
	if first.CSS != second.CSS {
		t.Fatalf("两次编译 CSS 不一致")
	}
}

// startTagOf 取出包含某个 class 的元素的起始标签文本。
func startTagOf(markup, class string) string {
	idx := strings.Index(markup, class)
	if idx < 0 {
		return ""
	}
	start := strings.LastIndex(markup[:idx], "<")
	if start < 0 {
		return ""
	}
	end := strings.Index(markup[start:], ">")
	if end < 0 {
		return ""
	}
	return markup[start : start+end+1]
}

// TestWorkflowRegistersRuntimeEnhancement 验证「有规则 → 特征登记 → 运行时拼进产物」这条链。
//
// 只测编译期产物是不够的：增强脚本按 data-* 特征注入，特征漏登记时 HTML 里
// 明明有 data-wb-wf、页面上却没有任何脚本接手，点击毫无反应。
func TestWorkflowRegistersRuntimeEnhancement(t *testing.T) {
	compiled := compileWorkflowPage(t, workflowPageJSON(t), CompileModePublish)
	if _, ok := compiled.Features.Attrs()["data-wb-wf"]; !ok {
		t.Fatalf("带工作流的页面没有登记 data-wb-wf 特征: %v", compiled.Features.Attrs())
	}
	script := mustEnhanceScript(t, compiled.Features.Attrs(), "/* site enhance source */")
	if !strings.Contains(script, "function initWorkflows(") {
		t.Fatalf("增强脚本没有拼进工作流运行时:\n%s", script)
	}
	if !strings.Contains(script, "runSiteEnhancements([initWorkflows])") {
		t.Fatalf("增强脚本没有登记 initWorkflows 初始化器:\n%s", script)
	}

	plain := compileWorkflowPage(t, "[{\"id\":\"h1\",\"type\":\"core.heading\",\"props\":{\"text\":\"普通标题\"}}]", CompileModePublish)
	if _, ok := plain.Features.Attrs()["data-wb-wf"]; ok {
		t.Fatal("没有工作流的页面不该带 data-wb-wf 特征")
	}
	if got := mustEnhanceScript(t, plain.Features.Attrs(), "/* site enhance source */"); strings.Contains(got, "initWorkflows") {
		t.Fatalf("没有工作流的页面不该拼进工作流运行时:\n%s", got)
	}
}

// TestWorkflowRenderedDocumentCarriesRuntime 走完整渲染出口再确认一遍：
// 单元层看到「拼进去了」不等于 document.html 真的把这段脚本写进了页面。
func TestWorkflowRenderedDocumentCarriesRuntime(t *testing.T) {
	page := frontendPage(t, workflowPageJSON(t))
	compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish),
		WithEnhanceSource("/* site enhance source */"))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	doc, err := RenderDocument(compiled)
	if err != nil {
		t.Fatalf("渲染文档失败: %v", err)
	}
	if !strings.Contains(doc, "function initWorkflows(") {
		t.Fatal("渲染产物里没有工作流运行时")
	}
	if !strings.Contains(doc, "data-wb-wf=\"btn\"") {
		t.Fatal("渲染产物里没有节点规则脚本")
	}
}

const workflowDialogRoot = `[
 {"id":"start","type":"core.button","props":{"text":"开始","action":"internal","value":"/unused","advanced":{"workflow":{"rules":[
  {"trigger":{"type":"click","block":true},"actions":[{"type":"openDialog","target":"first"}]},
  {"trigger":{"type":"click"},"actions":[{"type":"addclass","target":"status","value":"ran"}]}
 ]}}}},
 {"id":"status","type":"core.heading","props":{"text":"状态"}},
 {"id":"first","type":"core.dialog","props":{"title":"第一步","modalId":"firstModal","hideTrigger":true},"children":[
  {"id":"next","type":"core.button","props":{"text":"继续","action":"internal","value":"/unused","advanced":{"workflow":{"rules":[
   {"trigger":{"type":"click","block":true},"when":{"leaves":[{"source":"url","key":"skip","op":"exists"}]},"actions":[{"type":"closeDialog","target":"first"}],"otherwise":[{"type":"openDialog","target":"child"}]}
  ]}}}},
  {"id":"child","type":"core.dialog","props":{"title":"确认","hideTrigger":true}},
  {"id":"finish","type":"core.button","props":{"text":"完成","action":"internal","value":"/unused","advanced":{"workflow":{"rules":[
   {"trigger":{"type":"click","block":true},"actions":[{"type":"closeDialog","target":"first"},{"type":"openDialog","target":"last"}]}
  ]}}}}
 ]},
 {"id":"last","type":"core.dialog","props":{"title":"结束","hideTrigger":true}}
]`

func TestWorkflowDialogCompile(t *testing.T) {
	cp := compileWorkflowPage(t, workflowDialogRoot, CompileModePublish)
	for _, fragment := range []string{`data-wb-wf-target="first"`, `data-wb-wf-target="child"`, `data-wb-wf-target="last"`,
		`"otherwise":[{"type":"openDialog","target":"child"}]`, `id="firstModal" role="dialog" aria-label="第一步"`} {
		if !strings.Contains(cp.HTML, fragment) {
			t.Errorf("发布页面缺少 %s", fragment)
		}
	}
	if strings.Count(cp.HTML, "<dialog ") != 3 || strings.Contains(cp.HTML, "data-dialog-open=") || strings.Contains(cp.HTML, "data-wb-wf-preview") {
		t.Fatal("发布页重复渲染或带有自带触发器、预览标识")
	}
}

func TestWorkflowTextCarrierMarkup(t *testing.T) {
	cp := compileWorkflowPage(t, `[
		{"id":"trigger","type":"core.button","props":{"text":"更新","action":"internal","value":"/","advanced":{"workflow":{"rules":[{"trigger":{"type":"click"},"actions":[{"type":"settext","target":"title","value":"新标题"},{"type":"settext","target":"note","value":"新说明"},{"type":"settext","target":"trigger","value":"已更新"},{"type":"show","target":"box"}]}]}}}},
		{"id":"title","type":"core.heading","props":{"text":"标题","subtitle":"说明"}},
		{"id":"note","type":"core.text","props":{"mode":"plaintext","text":"正文"}},
		{"id":"box","type":"core.container","props":{}}
	]`, CompileModePublish)
	for id, kind := range map[string]string{"title": "heading", "note": "plaintext", "trigger": "button"} {
		if !strings.Contains(cp.HTML, `data-wb-wf-target="`+id+`" data-wb-wf-text="`+kind+`"`) {
			t.Errorf("%s 缺少文字载体 %s", id, kind)
		}
	}
	if strings.Count(cp.HTML, `data-wb-wf-text="`) != 3 {
		t.Fatal("非文字节点不能作为文字载体")
	}
}
