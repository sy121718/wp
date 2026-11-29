package contextmeter

import (
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
)

// renderTemplate 用与生产一致的 Jet 执行方式渲染组件模板，
// t 缺失词条时按兜底文案处理。
func renderTemplate(t *testing.T, v View) string {
	t.Helper()
	src, ok := core.OwnedTemplate("contextmeter")
	if !ok {
		t.Fatal("contextmeter 模板未登记")
	}
	loader := jet.NewInMemLoader()
	loader.Set("contextmeter.jet", src)
	set := jet.NewSet(loader)
	tpl, err := set.GetTemplate("contextmeter.jet")
	if err != nil {
		t.Fatalf("模板必须能被 Jet 解析: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var out strings.Builder
	node := &core.NodeView{Classes: "sky-c-x", V: v}
	if err := tpl.Execute(&out, vars, node); err != nil {
		t.Fatalf("模板执行失败: %v", err)
	}
	return out.String()
}

func TestContextmeterTemplate(t *testing.T) {
	html := renderTemplate(t, BuildView(&Props{Segments: "Chat:42,Files:20", Label: "上下文", Max: 100}))
	for _, want := range []string{
		`class="sky-c-x sky-cm"`,
		`role="img"`,
		`aria-label="上下文：Chat 42，Files 20"`,
		`class="sky-cm-track"`,
		`class="sky-cm-seg" data-index="1" aria-label="Chat 42"`,
		`class="sky-cm-seg" data-index="2" aria-label="Files 20"`,
		`class="sky-cm-legend"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("渲染结果缺少 %q\n%s", want, html)
		}
	}
}

func TestContextmeterTemplateCompact(t *testing.T) {
	html := renderTemplate(t, BuildView(&Props{Segments: "Chat:42", Compact: true}))
	if strings.Contains(html, "sky-cm-legend") || strings.Contains(html, "sky-cm-label") {
		t.Errorf("紧凑模式不应输出标签与标题\n%s", html)
	}
	if !strings.Contains(html, `aria-label="上下文用量：Chat 42"`) {
		t.Errorf("无标题时整体可访问名称缺失\n%s", html)
	}
	if !strings.Contains(html, `aria-label="Chat 42"`) {
		t.Errorf("紧凑模式下每段仍需 aria-label\n%s", html)
	}
}
