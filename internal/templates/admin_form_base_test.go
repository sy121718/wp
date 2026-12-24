package templates

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	viewjet "go_wp/pkg/view/jet"

	"golang.org/x/net/html"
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

func scanAdminFormControls(path, src string) (adminFormScan, error) {
	expanded, err := viewjet.ExpandAdminSugar(filepath.ToSlash(path), src)
	if err != nil {
		return adminFormScan{}, err
	}
	result := scanFormMarkup(expanded, false)
	// 搜索框的 class 在展开后成为 searchField 的参数，仍要校验调用点覆盖的基座类。
	if strings.Contains(src, "x-search") {
		overrides := scanFormMarkup(src, true)
		result.total += overrides.total
		result.base += overrides.base
		result.bare += overrides.bare
	}
	return result, nil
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

func TestAdminFormControlBaseCoverageAllMigrated(t *testing.T) {
	total, base, bare := 0, 0, 0
	var offending []string
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				walk(path)
				continue
			}
			if !strings.HasSuffix(entry.Name(), ".html") {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			s, err := scanAdminFormControls(path, string(src))
			if err != nil {
				t.Fatalf("展开 %s 失败：%v", path, err)
			}
			total += s.total
			base += s.base
			bare += s.bare
			if s.bare > 0 {
				offending = append(offending,
					fmt.Sprintf("%s: %d 个", strings.TrimPrefix(path, "admin"+string(filepath.Separator)), s.bare))
			}
			if s.total > 0 {
				t.Logf("  %-34s total=%d base=%d bare=%d",
					strings.TrimPrefix(path, "admin"+string(filepath.Separator)), s.total, s.base, s.bare)
			}
		}
	}
	walk("admin")
	t.Logf("后台可见表单控件 %d：带基座类 %d / 裸写 %d", total, base, bare)

	sort.Strings(offending)
	if len(offending) > 0 {
		t.Errorf("出现裸写的表单控件（没有任何基座类，会掉回浏览器默认外观）：%s；"+
			"修法：给控件加 class=form-input / form-select / form-textarea —— "+
			"容器不再提供兜底外观（.admin-layout :where(…) 已删）", strings.Join(offending, "; "))
	}
}

func TestAdminFormControlBaseRejectsBareMarkup(t *testing.T) {
	if _, err := scanAdminFormControls("admin/broken.html", `<select x-segmented name="phase">`); err == nil {
		t.Fatal("未闭合的分段筛选必须返回模板展开错误")
	}
	for _, src := range []string{
		`<select name="status"></select>`,
		`<input name="title">`,
		`<textarea name="body"></textarea>`,
		`<input x-search type="search" class="custom-only" name="q">`,
	} {
		got, err := scanAdminFormControls("admin/form-probe.html", src)
		if err != nil || got.bare != 1 {
			t.Errorf("没有识别无基座类的控件 %s：%+v %v", src, got, err)
		}
	}
}

func TestAdminFormControlBaseSearchClassName(t *testing.T) {
	for _, tc := range []struct {
		class string
		bare  int
	}{{"form-input custom", 0}, {"custom", 1}} {
		got, err := scanAdminFormControls("admin/search.html", `<input x-search type="search" className="`+tc.class+`">`)
		if err != nil || got.total != 1 || got.bare != tc.bare {
			t.Fatalf("显式 className=%q 的扫描结果不符：%+v %v", tc.class, got, err)
		}
	}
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
