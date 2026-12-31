package templates

import (
	"reflect"
	"slices"
	"strings"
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
		"motion.defaultEntrance":        "mask-in",
		"motion.profile":                "tech",
		"motion.defaultHover":           "lift",
		"motion.defaultActive":          "ring",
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
				{"motion.profile", "motion.profile", []string{"tech"}},
				{"motion.entrance", "motion.defaultEntrance", []string{"mask-in"}},
				{"motion.defaultHover", "motion.defaultHover", []string{"lift"}},
				{"motion.defaultActive", "motion.defaultActive", []string{"ring"}},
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
					if !peClass(el.Parent, "wb-field") || peAttr(el, "data-wb-theme-path") != field.path || !peClass(el, "form-select--compact") {
						t.Errorf("%s 工作台主题路径或容器错误", field.name)
					}
				} else {
					id := "tsf-" + field.name
					labels := peAll(el.Parent, func(n *html.Node) bool { return peEl(n, "label") && peAttr(n, "for") == id })
					if !peClass(el, "form-select") || peClass(el, "form-select--compact") || peAttr(el, "id") != id || len(labels) != 1 || peHasAttr(el, "data-wb-theme-path") {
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

// 逐项比较最终控件，工作台的取色器槽也会在提交时成为同名字段。
func TestThemeSettingsFieldsMatchSharedJetPartial(t *testing.T) {
	tags := map[string]bool{}
	for _, field := range reflect.VisibleFields(reflect.TypeOf(projectdto.ThemeSettingsFormReq{})) {
		key, _, _ := strings.Cut(field.Tag.Get("form"), ",")
		// 标识、结构模板、动态字体行和工具栏项目不属于共享主题字段区。
		switch key {
		case "", "-", "id", "headerTemplateId", "footerTemplateId", "announcementTemplateId", "popupTemplateId",
			"customFontsFields", "customFontFamily", "customFontURL", "customFontWeight", "customFontStyle",
			"mobileToolbar.items", "mobileToolbarFields", "mobileToolbarBuiltin", "mobileToolbarCustomLabel",
			"mobileToolbarCustomURL", "mobileToolbarCustomIcon":
			continue
		}
		if tags[key] {
			t.Fatalf("主题 DTO 重复声明提交字段 %q", key)
		}
		tags[key] = true
	}
	values := map[string]string{"colors.primary": "#123456", "button.hoverBackground": "#abcdef", "typography.heading.fontFamily": `A & B "标题"`}
	var expected []string
	for _, page := range []struct {
		name      string
		data      any
		workbench bool
	}{
		{"admin/project/theme_settings.html", &projectdto.ThemeSettingsPageResp{Values: values}, false},
		{"workbench/global_panel.html", &projectdto.GlobalPanelView{ThemeID: "theme", Values: values}, true},
	} {
		doc := templateDOM(t, page.name, view.ViewMap(page.data))
		roots := peAll(doc, func(n *html.Node) bool { return peClass(n, "theme-fields-partial") })
		if len(roots) != 1 {
			t.Fatalf("%s 主题字段区域数量不为一", page.name)
		}
		seen := map[string]bool{}
		var names []string
		for n := range roots[0].Descendants() {
			if !peEl(n, "input") && !peEl(n, "select") && !peHasAttr(n, "data-wb-theme-color") {
				continue
			}
			name := peAttr(n, "name")
			if peEl(n, "input") && !peClass(n, "form-input") || peEl(n, "select") && !peClass(n, "form-select") {
				t.Errorf("%s 主题字段 %s 未加载公共控件", page.name, name)
			}
			if peHasAttr(n, "data-wb-theme-color") {
				name = peAttr(n, "data-wb-theme-color")
			}
			if !tags[name] || seen[name] {
				t.Errorf("%s 字段 %q 重复或缺少提交声明", page.name, name)
			}
			names = append(names, name)
			seen[name] = true
			path := name
			switch name {
			case "button.hoverBg":
				path = "button.hoverBackground"
			case "typography.heading.font":
				path = "typography.heading.fontFamily"
			}
			if value, ok := values[path]; ok {
				if page.workbench && peAttr(n, "data-wb-theme-path") != path {
					t.Errorf("%s 工作台配置路径错误", name)
				}
				if !peHasAttr(n, "data-wb-theme-color") && peAttr(n, "value") != value {
					t.Errorf("%s 未正确回显 %q", name, value)
				}
			}
			if !page.workbench {
				id := "tsf-" + name
				if peAttr(n, "id") != id || len(peAll(n.Parent, func(el *html.Node) bool { return peEl(el, "label") && peAttr(el, "for") == id })) != 1 {
					t.Errorf("%s 标签关联错误", name)
				}
			}
		}
		for name := range tags {
			if !seen[name] {
				t.Errorf("%s 共享主题字段区域缺少 DTO 字段 %q", page.name, name)
			}
		}
		if page.workbench && !slices.Equal(names, expected) {
			t.Errorf("工作台与后台主题字段顺序不一致：%q 和 %q", names, expected)
		}
		expected = names
	}
}
