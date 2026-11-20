package templates

import (
	"slices"
	"testing"

	navigationdto "go_wp/internal/module/navigation/dto"
	"golang.org/x/net/html"
)

func TestNavigationEditPanelSelects(t *testing.T) {
	blocks := []navigationdto.NavigationPanelBlockOption{{ID: "first", Name: "第一页"}, {ID: "second", Name: `目录 <b>二</b> & 链接`}}
	seenIDs := map[string]bool{}
	for _, tc := range []struct {
		row, block, width, shownBlock, shownWidth string
		blocks                                    []navigationdto.NavigationPanelBlockOption
	}{
		{"chosen", "second", "full", "second", "full", blocks},
		{"cleared", "", "auto", "", "auto", blocks},
		{"stale", "removed", "legacy", "", "auto", blocks},
		{"no-choices", "", "", "", "auto", nil},
	} {
		t.Run(tc.row, func(t *testing.T) {
			root := templateDOM(t, "admin/navigation/navigation_edit_form.html", map[string]any{
				"NavEditEcho":       navigationdto.NavigationEditEcho{ID: tc.row, ProjectID: "project-1", Kind: "header", PanelBlockID: tc.block, PanelWidth: tc.width},
				"NavEditPanelAvail": true, "NavEditPanelBlocks": tc.blocks, "NavEditError": "",
			})
			one := func(root *html.Node, attr, value string) *html.Node {
				t.Helper()
				nodes := peAll(root, func(n *html.Node) bool { return peAttr(n, attr) == value })
				if len(nodes) != 1 {
					t.Fatalf("[%s=%q] 应恰有一个，实际 %d", attr, value, len(nodes))
				}
				return nodes[0]
			}
			query := "?project=project-1&kind=header&menu=" + tc.row
			update := one(root, "hx-post", "/admin/navigations/update"+query)
			panel := one(root, "hx-post", "/admin/navigations/panel"+query)
			create := one(root, "hx-post", "/admin/navigations/panel/create"+query)
			for name, raw := range map[string]string{"panelBlockId": tc.block, "panelWidth": tc.width} {
				hidden := one(update, "name", name)
				extra := firstNode(create, func(n *html.Node) bool { return peAttr(n, "name") == name })
				if !peEl(hidden, "input") || peAttr(hidden, "type") != "hidden" || peAttr(hidden, "value") != raw || extra != nil {
					t.Fatalf("%s 的原始回显值或表单归属已改变", name)
				}
			}

			block, width := one(panel, "name", "panelBlockId"), one(panel, "name", "panelWidth")
			id := peAttr(block, "id")
			if id == "" || seenIDs[id] || peText(one(panel, "for", id)) != "悬浮面板（超级菜单）" || !peHasAttr(block, "data-ui-select") {
				t.Fatalf("面板下拉应使用公共控件并关联本行标签：%v", block.Attr)
			}
			seenIDs[id] = true
			if peAttr(width, "aria-label") != "面板宽度" || peHasAttr(width, "id") {
				t.Fatalf("宽度下拉应保留无 ID 的可访问名称：%v", width.Attr)
			}

			type option struct{ value, text string }
			check := func(n *html.Node, want []option, shown string) {
				t.Helper()
				if !peEl(n, "select") || !peClass(n, "form-select") {
					t.Fatalf("应保留原生后台下拉：%s %v", n.Data, n.Attr)
				}
				var got []option
				var selected []string
				for _, child := range peKids(n) {
					value := peAttr(child, "value")
					got = append(got, option{value, peText(child)})
					if peHasAttr(child, "selected") {
						selected = append(selected, value)
					}
				}
				if !slices.Equal(got, want) {
					t.Fatalf("%s 的候选 = %v，期望 %v", peAttr(n, "name"), got, want)
				}
				// 没有显式选中项时原生单选回落首项；不要求空选项必须带 selected 属性。
				if len(selected) == 0 {
					selected = []string{got[0].value}
				}
				if len(selected) != 1 || selected[0] != shown {
					t.Errorf("%s 的选中值 = %q，期望 %q", peAttr(n, "name"), selected, shown)
				}
			}
			want := []option{{"", "（无面板）"}}
			for _, b := range tc.blocks {
				want = append(want, option{b.ID, b.Name})
			}
			check(block, want, tc.shownBlock)
			check(width, []option{{"auto", "宽度：跟随内容"}, {"full", "宽度：通栏"}}, tc.shownWidth)
		})
	}
}
