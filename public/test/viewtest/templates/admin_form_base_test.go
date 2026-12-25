package templates

import (
	"golang.org/x/net/html"
	"strings"
	"testing"
)

var adminFormBaseClasses = map[string]bool{
	"form-input": true, "form-select": true, "form-textarea": true, "wbs-native": true,
}

var adminFormSkipTypes = map[string]bool{
	"hidden": true, "checkbox": true, "radio": true, "submit": true, "button": true,
	"file": true, "color": true, "range": true, "image": true, "reset": true,
}

type adminFormScan struct {
	total int
	base  int
	bare  int
}

func scanFormMarkup(src string, searchOverridesOnly bool) adminFormScan {
	var out adminFormScan
	z := html.NewTokenizer(strings.NewReader(stripJetComments(src)))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, _ := z.TagName()
		tag := string(name)
		class := map[string]bool{}
		typ := ""
		search, override := false, false
		for {
			key, val, more := z.TagAttr()
			switch string(key) {
			case "x-search":
				search = true
			case ":class", ":classname", ":class-name":
				override = true
			case "class", "classname", "class-name":
				override = true
				if string(key) != "class" && !searchOverridesOnly {
					break
				}
				for _, c := range strings.Fields(string(val)) {
					class[c] = true
				}
			case "type":
				typ = strings.ToLower(strings.TrimSpace(string(val)))
			}
			if !more {
				break
			}
		}
		if searchOverridesOnly && !(tag == "input" && search && override) {
			continue
		}
		if tag == "input" || tag == "select" || tag == "textarea" {
			if !adminFormSkipTypes[typ] {
				out.total++
				if hasAnyClass(class, adminFormBaseClasses) {
					out.base++
				} else {
					out.bare++
				}
			}
			continue
		}
	}
}

func hasAnyClass(class map[string]bool, want map[string]bool) bool {
	for c := range class {
		if want[c] {
			return true
		}
	}
	return false
}

func TestAdminFormControlBaseFilterPartials(t *testing.T) {
	// 真实执行 filter_controls.html，检查展开后由公共块生成的搜索输入框及单选下拉。
	const src = `<input x-search type="search" name="q">
<select x-select name="phase"><option value="active">启用</option></select>
<select x-segmented name="state"><option value="all">全部</option></select>
<select x-multiselect multiple name="tag"><option value="vip">会员</option></select>`
	tpl, err := newAdminTestSet().Parse("admin/filter-probe.html", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, groupDRenderScope().VarMap(), nil); err != nil {
		t.Fatal(err)
	}
	got := scanFormMarkup(out.String(), false)
	if got.total != 3 || got.base != 3 || got.bare != 0 || strings.Count(out.String(), `type="search"`) != 2 {
		t.Fatalf("普通搜索框、单选下拉、多选搜索框必须带基座类：%+v\n%s", got, out.String())
	}
}
