package templates

import (
	jet "go_wp/pkg/view/engine"
	"strings"
	"testing"
)

func renderGlobal(t *testing.T, src string, vars jet.VarMap) (string, error) {
	t.Helper()
	loader := jet.NewInMemLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)
	loader.Set("t.html", src)
	tpl, err := set.GetTemplate("t.html")
	if err != nil {
		t.Fatalf("取模板失败: %v", err)
	}
	var sb strings.Builder
	if err := tpl.Execute(&sb, vars, nil); err != nil {
		return "", err
	}
	return sb.String(), nil
}

func mustRender(t *testing.T, src string, vars jet.VarMap) string {
	t.Helper()
	out, err := renderGlobal(t, src, vars)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	return out
}
