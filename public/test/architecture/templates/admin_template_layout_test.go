package templates

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

var adminExtendsPath = regexp.MustCompile(`^extends\s+"([^"]+)"\s*$`)

// TestAdminModuleTemplateLayout 检查 AGENTS.md 规定的后台模块模板三分层目录。
func TestAdminModuleTemplateLayout(t *testing.T) {
	checked := 0
	for _, name := range pageTemplateFiles(t) {
		parts := strings.Split(name, "/")
		if len(parts) < 3 || parts[0] != "admin" {
			continue
		}
		switch parts[1] {
		case "partials", "errors", "my":
			continue
		}

		checked++
		if problem := adminModuleTemplateLayoutProblem(name, layeredTemplateSource(t, name)); problem != "" {
			t.Errorf("%s：%s", name, problem)
		}
	}
	if checked == 0 {
		t.Fatal("未扫描到后台业务模板")
	}
}

func adminModuleTemplateLayoutProblem(name, src string) string {
	fullPage := false
	for _, tag := range scanTemplateTags(stripJetComments(src)) {
		match := adminExtendsPath.FindStringSubmatch(tag)
		if match == nil {
			continue
		}
		target := match[1]
		if path.Ext(target) == "" {
			target += ".html"
		}
		if !path.IsAbs(target) {
			target = path.Join("/", path.Dir(name), target)
		}
		fullPage = path.Clean(target) == "/admin/layout.html"
		break
	}

	parts := strings.Split(name, "/")
	switch {
	case len(parts) == 3:
		if !fullPage {
			return "模块顶层只放继承 admin/layout.html 的整页，局部模板请移入 drawers/ 或 components/"
		}
	case len(parts) == 4 && (parts[2] == "drawers" || parts[2] == "components"):
		if fullPage {
			return "继承后台布局的整页请放回模块顶层"
		}
	default:
		return "模块模板只放在顶层、drawers/ 或 components/"
	}
	return ""
}

func TestAdminModuleTemplateLayoutSamples(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		ok   bool
	}{
		{"admin/demo/page.html", `{{extends "../layout.html"}}`, true},
		{"admin/demo/page.html", `{{extends "/admin/layout"}}`, true},
		{"admin/demo/page.html", `{{extends "./layout.html"}}`, false},
		{"admin/demo/part.html", `{* {{extends "../layout.html"}} *}<section></section>`, false},
		{"admin/demo/drawers/edit.html", `<form></form>`, true},
		{"admin/demo/components/table.html", `<table></table>`, true},
		{"admin/demo/components/page.html", `{{extends "../../layout.html"}}`, false},
		{"admin/demo/other/part.html", `<section></section>`, false},
	} {
		if problem := adminModuleTemplateLayoutProblem(tc.name, tc.src); (problem == "") != tc.ok {
			t.Errorf("%s：通过应为 %t，实际判据输出 %q", tc.name, tc.ok, problem)
		}
	}
}
