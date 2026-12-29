package templates

import (
	"strings"
	"testing"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	"golang.org/x/net/html"
)

func TestTrafficTabsBindFilterView(t *testing.T) {
	for _, view := range []string{"paths", "queries", "vitals"} {
		root := defectDOM(t, "admin/traffic/overview.html", systemFormData(map[string]any{
			"ViewMode": view, "Projects": []any{map[string]any{"ID": "pr1", "Name": "官网"}}, "Selected": "pr1", "Days": 28,
			"Vitals":   map[string]any{"From": "2026-01-01", "To": "2026-01-28", "Devices": []any{}},
			"GSCBound": view == "queries", "TopQueries": []any{}, "Paths": []any{}, "Referrers": []any{}, "UAClasses": []any{}, "Langs": []any{},
		}))
		fields := peAll(root, func(n *html.Node) bool { return n.Data == "input" && peAttr(n, "name") == "view" })
		if len(fields) != 1 || peAttr(fields[0], "id") != "traffic-view" || peAttr(fields[0], "value") != view || tableAncestor(fields[0], "form") == nil {
			t.Fatalf("%s 筛选表单应只提交一个已选视图", view)
		}
		groups := peAll(root, func(n *html.Node) bool { return peAttr(n, "data-tabs-input") == "traffic-view" })
		if view == "vitals" {
			if len(groups) != 0 {
				t.Error("访客性能页没有维度标签，不应绑定同步")
			}
			continue
		}
		if len(groups) != 1 {
			t.Fatalf("%s 应有且仅有一组标签控制筛选表单", view)
		}
		tabs := peAll(groups[0], func(n *html.Node) bool { return peAttr(n, "role") == "tab" })
		want := 5
		if view == "queries" {
			want++
		}
		if len(tabs) != want {
			t.Fatalf("%s 维度数 %d，预期 %d", view, len(tabs), want)
		}
		for _, tab := range tabs {
			key := peAttr(tab, "value")
			if key == "" || peAttr(tab, "aria-controls") != "trf-panel-"+key || (peAttr(tab, "aria-selected") == "true") != (view == key) {
				t.Errorf("维度目标或初始值丢失 %v", tab.Attr)
			}
		}
	}
}

func TestMenuParentChoicePreservesServiceDecision(t *testing.T) {
	root := defectDOM(t, "admin/system/drawers/menu_form.html", systemFormData(map[string]any{
		"Detail": map[string]any{"ID": uint64(12), "ParentID": uint64(10), "Title": "目录", "Type": 1, "IsHidden": 0, "Status": 1, "SortOrder": 4},
		"Parents": []any{
			map[string]any{"ID": uint64(10), "Type": 5, "Title": "无地址父级", "Disabled": false},
			map[string]any{"ID": uint64(11), "Type": 5, "Title": "有地址外链", "Disabled": true},
		},
	}))
	for _, id := range []string{"10", "11"} {
		options := peAll(root, func(n *html.Node) bool { return n.Data == "option" && peAttr(n, "value") == id })
		if len(options) != 1 || peHasAttr(options[0], "disabled") != (id == "11") || peHasAttr(options[0], "selected") != (id == "10") || peHasAttr(options[0], "data-type") {
			t.Errorf("父级 %s 未按后端选择、禁用状态呈现", id)
		}
	}
}

func TestSettingsUseNativePaletteAndSharedColor(t *testing.T) {
	root := defectDOM(t, "admin/system/settings.html", defectPageData(&sysconfigdto.SystemSettingsPageResp{
		I18N: sysconfigdto.GroupViewResp{}, Trade: sysconfigdto.GroupViewResp{}, CDN: sysconfigdto.GroupViewResp{},
		Appearance: sysconfigdto.GroupViewResp{Data: map[string]any{"theme_palette": "custom", "custom_primary": "#2468ac"}}}))
	radios := peAll(root, func(n *html.Node) bool { return peAttr(n, "name") == "themePalette" })
	if len(radios) != 6 {
		t.Fatalf("主题色板选项应保留六项，得到 %d", len(radios))
	}
	for _, radio := range radios {
		if peHasAttr(radio, "checked") != (peAttr(radio, "value") == "custom") {
			t.Errorf("预选值有误 %v", radio.Attr)
		}
	}
	fields := peAll(root, func(n *html.Node) bool { return peAttr(n, "name") == "customPrimary" })
	if len(fields) != 1 || !peHasAttr(fields[0], "data-color-field") || peAttr(fields[0], "value") != "#2468ac" || strings.TrimSpace(peAttr(fields[0], "aria-label")) == "" {
		t.Fatal("自定义色需保留表单原值与无障碍标签，并复用公共取色器")
	}
}

func TestMCPScopePickerSeparateTargets(t *testing.T) {
	item := map[string]any{"Code": "a", "Name": "管理", "Checked": true}
	root := defectDOM(t, "admin/ai/mcp.html", systemFormData(map[string]any{
		"MineOnly": true, "ScopeOptions": []any{item}, "Tokens": []any{}, "ScopeGroups": []any{
			map[string]any{"Module": "第一组", "Items": []any{item}},
			map[string]any{"Module": "第二组", "Items": []any{map[string]any{"Code": "b", "Name": "统计", "Checked": false}}},
		},
	}))
	groups := peAll(root, func(n *html.Node) bool { return peHasAttr(n, "data-perm-picker-group") })
	if len(groups) != 2 {
		t.Fatalf("应呈现两个分组，得到 %d", len(groups))
	}
	for _, group := range groups {
		titles := peAll(group, func(n *html.Node) bool { return n.Data == "summary" })
		boxes := peAll(group, func(n *html.Node) bool { return peAttr(n, "name") == "scopes" })
		if group.Data != "details" || !peHasAttr(group, "open") || len(titles) != 1 || titles[0].Parent != group || len(boxes) != 1 {
			t.Errorf("权限分组应能独立折叠并保留表单项 %v", group.Attr)
		}
	}
}
