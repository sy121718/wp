package templates

import (
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func TestNativeTabsFiltersAndBulkBar(t *testing.T) {
	tpl, err := newAdminTestSet().Parse("admin/native-tabs-probe.html", `
<div x-tabs id="filter-tabs" persist>
 <div x-tab-list>
  <button x-tab type="button" panel="summary" label="记录" active></button>
  {{if canAccess("/api/menu/tree","GET")}}<button x-tab type="button" panel="details" label="详情"></button>{{end}}
 </div>
 <div x-tab-panel panel="summary" active>
  <select x-segmented name="status" label="状态">
    <option value="all" :selected='.Status == "all"'>全部</option>
    <option value="open" :selected='.Status == "open"'>处理中</option>
  </select>
  <select x-multiselect multiple name="region" label="区域" :options=".Regions" :value=".Selected"></select>
  {{if canAccess("/admin/menus/delete","POST")}}
   <div x-bulk-bar count="已选 {n} 项">
    <button type="submit" form="bulk-delete" class="btn btn-sm btn-danger" t:data-confirm="confirmDelete|确定删除？" data-confirm-danger>删除</button>
   </div>
  {{end}}
 </div>
 {{if canAccess("/api/menu/tree","GET")}}<div x-tab-panel panel="details">详情内容</div>{{end}}
</div>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []bool{true, false} {
		vars := groupDRenderScope().VarMap()
		vars.Set("canAccess", func(path, method string) bool {
			return allowed && ((path == "/admin/menus/delete" && method == "POST") || (path == "/api/menu/tree" && method == "GET"))
		})
		var out strings.Builder
		if err := tpl.Execute(&out, vars, map[string]any{"Status": "open", "Regions": []string{"east", "west", "north"}, "Selected": []string{"east", "north"}}); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		for _, mark := range []string{"x-tab", "x-segmented", "x-multiselect", "x-bulk", "<select", "<option"} {
			if strings.Contains(got, mark) {
				t.Fatalf("控件未展开 %q：%s", mark, got)
			}
		}
		root, err := html.Parse(strings.NewReader(got))
		if err != nil {
			t.Fatal(err)
		}
		one := func(key, value string) *html.Node {
			t.Helper()
			nodes := peAll(root, func(n *html.Node) bool { return peAttr(n, key) == value })
			if len(nodes) != 1 {
				t.Fatalf("%s=%s 数量错误：%s", key, value, got)
			}
			return nodes[0]
		}
		tabs := one("id", "filter-tabs")
		if !peHasAttr(tabs, "data-tabs") || !peHasAttr(tabs, "data-tabs-persist") || one("role", "tablist").Parent != tabs {
			t.Fatal("标签容器缺失分组或持久化标记")
		}
		for _, tc := range []struct {
			id, selected, tabindex string
			hidden                 bool
		}{{"summary", "true", "", false}, {"details", "false", "-1", true}} {
			if tc.id == "details" && !allowed {
				if strings.Contains(got, "details") || strings.Contains(got, "详情") {
					t.Fatal("未授权时不应输出详情按钮或面板")
				}
				continue
			}
			tab, panel := one("id", tc.id+"-tab"), one("id", tc.id)
			if !peEl(tab, "button") || peAttr(tab, "role") != "tab" || peAttr(tab, "aria-controls") != tc.id || peAttr(tab, "aria-selected") != tc.selected || peAttr(tab, "tabindex") != tc.tabindex ||
				peAttr(panel, "role") != "tabpanel" || peAttr(panel, "aria-labelledby") != tc.id+"-tab" || peHasAttr(panel, "hidden") != tc.hidden {
				t.Fatalf("标签 %s 与面板初始状态不一致：%s", tc.id, got)
			}
		}
		if peAttr(one("role", "radiogroup"), "aria-label") != "状态" || peAttr(one("role", "listbox"), "aria-multiselectable") != "true" {
			t.Fatal("筛选控件语义缺失")
		}
		for _, tc := range []struct {
			name, value, kind string
			checked           bool
		}{
			{"status", "all", "radio", false}, {"status", "open", "radio", true},
			{"region", "east", "checkbox", true}, {"region", "west", "checkbox", false}, {"region", "north", "checkbox", true},
		} {
			input := one("value", tc.value)
			if !peEl(input, "input") || peAttr(input, "type") != tc.kind || peAttr(input, "name") != tc.name || peHasAttr(input, "checked") != tc.checked {
				t.Fatalf("筛选值 %s 不符：%s", tc.value, got)
			}
		}
		for _, mark := range []string{`data-bulk-bar hidden`, `data-bulk-count`, `data-bulk-template="已选 {n} 项"`, `type="submit"`, `form="bulk-delete"`, `class="btn btn-sm btn-danger"`, `data-confirm="确定删除？"`, `data-confirm-danger`, `删除`} {
			if strings.Contains(got, mark) != allowed {
				t.Fatalf("批量操作权限 %v，标记 %q 输出不符：%s", allowed, mark, got)
			}
		}
	}
}
