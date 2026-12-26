package templates

import (
	"slices"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/view"
	"golang.org/x/net/html"
)

func TestSharedThemeSelectValues(t *testing.T) {
	values := map[string]string{
		"typography.heading.fontWeight": "600",
		"button.paddingX":               "28px",
		"motion.transitionDuration":     "0ms",
		"images.lazyLoad":               "off",
		"images.skeleton":               "false",
		"mobileToolbar.scheme":          "",
		"button.radius":                 "unknown",
	}
	for _, page := range []struct {
		name      string
		data      any
		workbench bool
	}{
		{"workbench/global_panel.html", &projectdto.GlobalPanelView{ThemeID: "theme", Values: values}, true},
		{"admin/project/theme_settings.html", &projectdto.ThemeSettingsPageResp{Values: values}, false},
	} {
		t.Run(page.name, func(t *testing.T) {
			doc := templateDOM(t, page.name, view.ViewMap(page.data))
			for _, field := range []struct {
				name, path string
				selected   []string
			}{
				{"typography.heading.weight", "typography.heading.fontWeight", []string{"600"}},
				{"button.px", "button.paddingX", []string{"28px"}},
				{"motion.duration", "motion.transitionDuration", []string{"0ms"}},
				{"images.lazyLoad", "images.lazyLoad", []string{"off"}},
				{"images.skeleton", "images.skeleton", []string{"false"}},
				{"mobileToolbar.scheme", "mobileToolbar.scheme", []string{""}},
				{"button.radius", "button.radius", nil},
			} {
				fields := peAll(doc, func(n *html.Node) bool { return peEl(n, "select") && peAttr(n, "name") == field.name })
				if len(fields) != 1 {
					t.Errorf("%s 下拉框数量 %d", field.name, len(fields))
					continue
				}
				el := fields[0]
				if page.workbench {
					if !peClass(el.Parent, "wb-field") || peAttr(el, "data-wb-theme-path") != field.path {
						t.Errorf("%s 工作台主题路径或容器错误", field.name)
					}
				} else {
					id := "tsf-" + field.name
					labels := peAll(el.Parent, func(n *html.Node) bool { return peEl(n, "label") && peAttr(n, "for") == id })
					if !peClass(el, "form-select") || peAttr(el, "id") != id || len(labels) != 1 || peHasAttr(el, "data-wb-theme-path") {
						t.Errorf("%s 后台字段或标签关联错误", field.name)
					}
				}
				var selected []string
				for _, opt := range peAll(el, func(n *html.Node) bool { return peEl(n, "option") && peHasAttr(n, "selected") }) {
					selected = append(selected, peAttr(opt, "value"))
				}
				if !slices.Equal(selected, field.selected) {
					t.Errorf("%s 选中 %q，预期 %q", field.name, selected, field.selected)
				}
			}
		})
	}
}
