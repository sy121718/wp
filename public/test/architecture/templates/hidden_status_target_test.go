package templates

import (
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var (
	statusComment   = regexp.MustCompile(`(?s)\{\{?\*.*?\*\}\}?`)
	statusEscape    = strings.NewReplacer(`"`, "&quot;", "'", "&#39;", "<", "&lt;", ">", "&gt;")
	statusJetExpr   = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	statusInputName = regexp.MustCompile(`(?i)^(?:is[_-]?)?(?:status|state|enabled|active|disabled|published|locked|visible)$`)
	statusBranches  = regexp.MustCompile(`(?s)\{\{\s*if\s+.*?\}\}\s*[^{}\s]+\s*\{\{\s*else\s*\}\}\s*[^{}\s]+\s*\{\{\s*end\s*\}\}`)
	statusTernary   = regexp.MustCompile(`(?s)[^?]\?[^?].*?:.+`)
	statusNot       = regexp.MustCompile(`^(?:\{\{\s*)?\(*\s*(?:!\s*[^=!]|not(?:\s+|\())`)
)

// 在源模板上检查写表单。先转义 Jet 表达式内的引号，避免 HTML 分词器
// 把 value="{{if r.Status == "active"}}..." 从中间拆开。行号仍对应源文件。
func hiddenStatusTargets(src string) []int {
	if !strings.Contains(strings.ToLower(src), "<input") {
		return nil
	}
	src = statusComment.ReplaceAllStringFunc(src, func(comment string) string { return strings.Repeat("\n", strings.Count(comment, "\n")) })
	src = statusJetExpr.ReplaceAllStringFunc(src, statusEscape.Replace)
	z := html.NewTokenizer(strings.NewReader(src))
	type candidate struct {
		line       int
		owner      string
		nestedPost bool
	}
	var inputs []candidate
	forms := map[string]bool{}
	post := false
	line := 1
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			var hits []int
			for _, input := range inputs {
				if (input.owner == "" && input.nestedPost) || forms[input.owner] {
					hits = append(hits, input.line)
				}
			}
			return hits
		}
		start := line
		line += strings.Count(string(z.Raw()), "\n")
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.EndTagToken {
			continue
		}
		tag, _ := z.TagName()
		if string(tag) != "form" && string(tag) != "input" {
			continue
		}
		if kind == html.EndTagToken {
			if string(tag) == "form" {
				post = false
			}
			continue
		}
		var method, typ, name, value, id, owner string
		for {
			key, v, more := z.TagAttr()
			switch string(key) {
			case "id":
				id = string(v)
			case "form":
				owner = string(v)
			case "method":
				method = string(v)
			case "type":
				typ = string(v)
			case "name":
				name = string(v)
			case "value", ":value":
				value = strings.TrimSpace(string(v))
			}
			if !more {
				break
			}
		}
		if string(tag) == "form" {
			post = strings.EqualFold(method, "post")
			if id != "" {
				forms[id] = post
			}
			continue
		}
		if strings.EqualFold(typ, "hidden") && statusInputName.MatchString(name) &&
			(statusBranches.MatchString(value) || statusTernary.MatchString(value) || statusNot.MatchString(value)) {
			inputs = append(inputs, candidate{start, owner, post})
		}
	}
}

func TestHiddenStatusTargetsComeFromService(t *testing.T) {
	for _, p := range pageTemplateFiles(t) {
		for _, line := range hiddenStatusTargets(layeredTemplateSource(t, p)) {
			t.Errorf("%s:%d 写表单的目标状态由模板推算，请直接绑定服务交付的目标", p, line)
		}
	}
}

func TestHiddenStatusTargetExamples(t *testing.T) {
	for _, tc := range []struct {
		name, markup string
		bad          bool
	}{
		{"枚举", `<input type="hidden" name="status" value="{{if r.Status == "active"}}disabled{{else}}active{{end}}">`, true},
		{"跨行", `<input
    name='enabled' type='hidden'
    value="{{if row.Enabled}}
      false
      {{else}}true{{end}}">`, true},
		{"数字", `<input name="status" value="{{if p.Status == 1}}0{{else}}1{{end}}" type="hidden">`, true},
		{"三元", `<input type="hidden" name="enabled" :value="v.Enabled ? 0 : 1">`, true},
		{"紧凑三元", `<input type="hidden" name="enabled" :value="v.Enabled?0:1">`, true},
		{"not 反转", `<input name="enabled" type="hidden" :value="not x.Enabled">`, true},
		{"Jet 注释", `{* <input type="hidden" name="enabled" :value="!x.Enabled"> *}`, false},
		{"示例注释", `{{* <input type="hidden" name="enabled" :value="!x.Enabled"> *}}`, false},
		{"布尔反转", `<input type="hidden" name="enabled" :value="!v.Enabled">`, true},
		{"Jet 反转", `<input type="hidden" name="isActive" value="{{ !r.Active }}">`, true},
		{"筛选参数", `<input type="hidden" name="hideRevoked" value="{{if hideRevoked}}1{{else}}0{{end}}">`, false},
		{"编辑字段", `<input type="checkbox" name="enabled" :checked="v.Enabled"><input type="hidden" name="status" :value="v.Status ?? 0">`, false},
		{"显示", `<button>{{if r.Status}}启用{{else}}停用{{end}}</button>`, false},
		{"服务目标", `<input type="hidden" name="status" :value="r.NextStatus">`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hiddenStatusTargets("<form method='POST'>\n" + tc.markup + "</form>"); (len(got) != 0) != tc.bad || tc.bad && (len(got) != 1 || got[0] != 2) {
				t.Errorf("命中行 %v，应拦截 %v", got, tc.bad)
			}
			if got := hiddenStatusTargets("<form method='get'>" + tc.markup + "</form>"); len(got) != 0 {
				t.Errorf("误报筛选 %v", got)
			}
		})
	}
}

func TestHiddenStatusTargetExternalForm(t *testing.T) {
	src := `<input form="save" type="hidden" name="enabled" :value="not row.Enabled">
 <form method="post" id="save"><input type="hidden" form="filter" name="status" :value="row.Status ? 0 : 1"></form>
 <form id="filter" method="get"></form>`
	if hits := hiddenStatusTargets(src); len(hits) != 1 || hits[0] != 1 {
		t.Fatalf("外部控件归属错误 %v", hits)
	}
}
