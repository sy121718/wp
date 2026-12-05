package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"

	containerPkg "go_wp/pkg/builder/components/container"
	headingPkg "go_wp/pkg/builder/components/heading"
	"go_wp/pkg/builder/core"
)

func wrapperNodeView(callback func(any) string) *core.NodeView {
	child := &core.NodeView{
		Type: "core.heading", Template: "heading", NodeID: "h1", Classes: "sky-c-h1",
		V: headingPkg.View{Tag: "h2", Text: "标题"}, PlaceholderText: "占位",
		OnRenderFailure: callback,
	}
	return &core.NodeView{
		Type: "core.container", Template: "container", NodeID: "root", Classes: "sky-c-root",
		Tag: "section", Children: []*core.NodeView{child}, PlaceholderText: "占位",
		V:               containerPkg.View{Tag: "section"},
		OnRenderFailure: callback,
	}
}

func renderWithWrapper(t *testing.T, set *jet.Set) string {
	t.Helper()
	tpl, err := set.GetTemplate("_nodewrap")
	if err != nil {
		t.Fatalf("获取包装模板: %v", err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, wrapperNodeView(func(any) string { return "" })); err != nil {
		t.Fatalf("包装渲染失败: %v", err)
	}
	return out.String()
}

func TestComponentWrapper(t *testing.T) {
	dev, err := NewComponentSet("components")
	if err != nil {
		t.Fatalf("开发组件 Set: %v", err)
	}
	embedded, err := NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("嵌入组件 Set: %v", err)
	}
	for name, set := range map[string]*jet.Set{"开发": dev, "嵌入": embedded} {
		t.Run(name, func(t *testing.T) {
			html := renderWithWrapper(t, set)
			if !strings.Contains(html, "<section") || !strings.Contains(html, "标题") {
				t.Fatalf("正常组件通过包装后渲染异常:\n%s", html)
			}
			if strings.Contains(html, "sky-render-failed") {
				t.Fatalf("正常组件误判为渲染失败:\n%s", html)
			}
		})
	}
}

func TestComponentRecursiveIncludesUseWrapper(t *testing.T) {
	roots := []string{"../../pkg/builder/components", "../builder/extensions"}
	dynamic := regexp.MustCompile(`include\s+[A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*`)
	found := 0
	for _, root := range roots {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".jet") {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range dynamic.FindAllString(string(body), -1) {
				found++
				t.Errorf("%s 仍直接 include 动态模板（应经 _nodewrap）: %s", path, match)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s: %v", root, err)
		}
	}
	if found != 0 {
		t.Fatalf("仍有 %d 处绕过统一包装", found)
	}
}

func wrapperSources(t *testing.T) (string, string) {
	t.Helper()
	nodewrap, err := os.ReadFile("components/_nodewrap.jet")
	if err != nil {
		t.Fatalf("读取 _nodewrap.jet: %v", err)
	}
	failure, err := os.ReadFile("components/_node_render_failure.jet")
	if err != nil {
		t.Fatalf("读取 _node_render_failure.jet: %v", err)
	}
	return string(nodewrap), string(failure)
}

func TestJetRenderFailureDoesNotCommitPartialSuccess(t *testing.T) {
	nodewrap, failure := wrapperSources(t)
	loader := jet.NewInMemLoader()
	loader.Set("_nodewrap", nodewrap)
	loader.Set("_node_render_failure", failure)
	loader.Set("bad", `半截输出{{ .Missing.Deep }}`)
	set := jet.NewSet(loader)
	injectGlobals(set)
	tpl, err := set.GetTemplate("_nodewrap")
	if err != nil {
		t.Fatalf("解析包装模板: %v", err)
	}

	preview := &core.NodeView{
		Type: "core.bad", Template: "bad", NodeID: "bad-1", Classes: "sky-c-bad",
		PlaceholderText: "渲染失败占位", OnRenderFailure: func(any) string { return "" },
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, preview); err != nil {
		t.Fatalf("预览模式应降级: %v", err)
	}
	html := out.String()
	if strings.Contains(html, "半截输出") {
		t.Fatalf("失败前的半截输出被提交:\n%s", html)
	}
	if !strings.Contains(html, `data-sky-render-failed="true"`) || !strings.Contains(html, `data-sky-id="bad-1"`) {
		t.Fatalf("占位缺少节点身份:\n%s", html)
	}

	strict := &core.NodeView{
		Type: "core.bad", Template: "bad", NodeID: "bad-2", Classes: "sky-c-bad",
		PlaceholderText: "渲染失败占位",
		OnRenderFailure: func(any) string {
			panic(&core.NodeRenderError{NodeID: "bad-2", NodeType: "core.bad", Template: "bad"})
		},
	}
	out.Reset()
	err = tpl.Execute(&out, nil, strict)
	if err == nil {
		t.Fatal("严格模式必须返回错误")
	}
	if !strings.Contains(err.Error(), "bad-2") {
		t.Fatalf("严格错误缺少节点身份: %v", err)
	}
	if strings.Contains(out.String(), `data-sky-render-failed`) {
		t.Fatal("严格模式不得渲染占位")
	}
}
