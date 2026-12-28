package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var (
	jetActions      = regexp.MustCompile(`(?s)\{\*.*?\*\}|<!--.*?-->|\{\{.*?\}\}`)
	inlineBool      = regexp.MustCompile(`\{\{\s*if\s+([^{}]+?)\s*\}\}\s+(selected|checked|disabled|hidden|required|open|readonly|multiple|autofocus)\s*\{\{\s*end\s*\}\}`)
	routeCondition  = regexp.MustCompile(`^canAccess\(\s*"(/[^"\s]+)"\s*(?:,\s*"(GET|POST|PUT|PATCH|DELETE)"\s*)?\)$`)
	rawCondition    = regexp.MustCompile(`\{\{[-]?\s*if\s`)
	simpleCondition = regexp.MustCompile(`^(?:!?[.\w]+|not [\w.]+|len\([\w.]+\) > \d+|[\w.]+ != "")$`)
	voidTag         = regexp.MustCompile(`^(area|base|br|col|embed|hr|img|input|link|meta|param|source|track|wbr)$`)
)

// 只在请求与权限完全相同，或独立区域没有请求地址时建议 x-can。
func simpleGuard(el html.Token, expr string) string {
	prefix := ""
	if a, b, ok := strings.Cut(expr, " && canAccess("); ok && !strings.Contains(a, "||") && !strings.Contains(a, "canAccess(") {
		prefix = "保留资格条件 x-if，权限改用 "
		expr = "canAccess(" + b
	}
	m := routeCondition.FindStringSubmatch(expr)
	if m == nil {
		return ""
	}
	path, method := m[1], m[2]
	if method == "" {
		method = "GET"
	}
	auto := false
	var url string
	verb := "GET"
	for _, a := range el.Attr {
		switch strings.TrimPrefix(a.Key, ":") {
		case "x-action":
			auto = true
		case "x-can", "x-resource", "data-drawer-src", "data-read-src", "formaction":
			return ""
		case "action", "href":
			if url != "" || strings.HasPrefix(a.Key, ":") {
				return ""
			}
			url = a.Val
		case "method":
			verb = strings.ToUpper(a.Val)
		}
	}
	if url == "" {
		return prefix + `x-can="` + method + " " + path + `"`
	}
	if url == path && verb == method {
		if auto && method == "POST" {
			return "去掉 x-action 已验证的同址权限"
		}
		return prefix + "x-can"
	}
	return ""
}

// 将 Jet 动作等长遮住，避免表达式内的引号、比较符干扰 HTML 分词。
// if 与 end 及 HTML 元素分别配对，跳过多元素、分支、变量定义和已有循环。
func scanElementConditions(src string, report func(pos int, hint string)) {
	type branch struct {
		start, opening, closing int
		expr                    string
	}
	byTag := map[int]*branch{}
	var stack []*branch
	masked := []byte(src)
	for _, loc := range jetActions.FindAllStringIndex(src, -1) {
		i, j := loc[0], loc[1]
		for k := i; k < j; k++ {
			masked[k] = '_'
		}
		if src[i:i+2] != "{{" {
			continue
		}
		action := strings.TrimSpace(src[i+2 : j-2])
		trim := strings.HasPrefix(action, "-") || strings.HasSuffix(action, "-")
		fields := strings.Fields(strings.Trim(action, "-"))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "if", "range", "block", "try":
			b := &branch{start: i, opening: j}
			stack = append(stack, b)
			if fields[0] == "if" && !trim {
				b.expr = strings.TrimSpace(action[2:])
				byTag[len(src)-len(strings.TrimLeft(src[j:], " \n\t\r"))] = b
			}
		case "yield":
			if len(fields) > 2 && fields[len(fields)-1] == "content" {
				stack = append(stack, &branch{})
			}
		case "else", "catch":
			if len(stack) > 0 {
				stack[len(stack)-1].expr = ""
			}
		case "end":
			if len(stack) > 0 {
				b := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if !trim {
					b.closing = i
				}
			}
		}
	}
	z := html.NewTokenizer(strings.NewReader(string(masked)))
	type element struct {
		tag html.Token
		pos int
	}
	opens := map[string][]element{}
	for offset := 0; ; {
		kind := z.Next()
		i := offset
		offset += len(z.Raw())
		if kind == html.ErrorToken {
			return
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.EndTagToken {
			continue
		}
		el := z.Token()
		if el.Data == "script" || el.Data == "style" {
			continue
		}
		raw := src[i:offset]
		if kind == html.EndTagToken {
			items := opens[el.Data]
			if len(items) == 0 {
				continue
			}
			prev := items[len(items)-1]
			opens[el.Data] = items[:len(items)-1]
			el, i = prev.tag, prev.pos
		} else {
			for _, loc := range inlineBool.FindAllStringSubmatchIndex(raw, -1) {
				if strings.Count(string(masked[i:i+loc[0]]), `"`)%2 != 0 || strings.Count(string(masked[i:i+loc[0]]), "'")%2 != 0 {
					continue
				}
				expr := raw[loc[2]:loc[3]]
				if strings.ContainsAny(expr, ";\n'") {
					continue
				}
				report(i+loc[0], ":"+raw[loc[4]:loc[5]])
			}
			for _, a := range el.Attr {
				if a.Key == "x-if" && !rawCondition.MatchString(raw) {
					if hint := simpleGuard(el, strings.TrimSpace(a.Val)); hint != "" {
						report(i, hint)
					}
				}
			}
			if kind == html.StartTagToken && !voidTag.MatchString(el.Data) {
				opens[el.Data] = append(opens[el.Data], element{el, i})
				continue
			}
		}
		b := byTag[i]
		if b == nil || b.expr == "" || b.closing < offset || strings.TrimSpace(src[offset:b.closing]) != "" || strings.ContainsAny(b.expr, ";\n'") || strings.Contains(b.expr, ":=") {
			continue
		}
		// 行内空格可能是文本分隔符，须与元素一起按条件输出。
		if i > b.opening && !strings.Contains(src[b.opening:i], "\n") || b.closing > offset && !strings.Contains(src[offset:b.closing], "\n") {
			continue
		}
		// 只有分支末尾携带换行时，换行随条件输出，不能移动到元素外。
		if i == b.opening && b.closing > offset {
			continue
		}
		skip := false
		for _, a := range el.Attr {
			switch a.Key {
			case "x-if":
				if !simpleCondition.MatchString(b.expr) || !simpleCondition.MatchString(a.Val) {
					skip = true
				}
			case "x-for", "x-slot", "x-switch", "x-case", "x-default":
				skip = true
			}
		}
		if skip {
			continue
		}
		report(b.start, "x-if 或 x-can")
	}
}

func TestElementConditions(t *testing.T) {
	for _, root := range []string{"admin", "site", "components", "workbench", "fragments", "../builder", "../../pkg/builder", "../../pkg/view/ui/templates", "../../cmd/ui-showcase/templates"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := string(raw)
			scanElementConditions(src, func(i int, hint string) {
				t.Errorf("%s:%d 请简化单元素条件，建议 %s", path, 1+strings.Count(src[:i], "\n"), hint)
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestElementConditionExamples(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want bool
	}{
		{`{{if ok}}<div><div>{{if x}}X{{else}}Y{{end}}</div></div>{{end}}`, true},
		{`<!-- ignore -->{{ if ok }}
 <input type="checkbox">{{ end }}`, true},
		{`<input{{if !ok}} disabled{{end}}>`, true},
		{`<form
 x-if = 'canAccess("/save", "POST")' method="post" action="/save"></form>`, true},
		{`<section x-if='canAccess("/reports")'></section>`, true},
		{`<button x-if='ok && canAccess("/save", "POST")'></button>`, true},
		{`<form x-if='ok && canAccess("/save", "POST")' x-action method="post" action="/save"></form>`, true},
		{`{{if ok}}<i></i><i></i>{{end}}`, false},
		{`{{if ok}}<i></i>{{else}}<b></b>{{end}}`, false},
		{`{{if ok}}<li x-for="a in items"></li>{{end}}`, false},
		{`{{if ok}}<p x-if="other"></p>{{end}}`, true},
		{`{{if ok}}<button x-if="len(rows) > 0"></button>{{end}}`, true},
		{`{{if a := item; a}}<p>{{a}}</p>{{end}}`, false},
		{`{{- if ok -}}<b></b>{{- end -}}`, false},
		{`{{if ok}}<script></script>{{end}}`, false},
		{`{{if ok}}<p x-if="other || denied"></p>{{end}}`, false},
		{`{{if .Title}}<title>{{.Title}}</title>
{{end}}`, false},
		{`{{if ok}} <i></i>{{end}}`, false},
		{`<div class="{{if ok}} hidden{{end}}"></div>`, false},
		{`{* {{if ok}}<b></b>{{end}} *}<!-- {{if ok}}<a></a>{{end}} -->`, false},
		{`<form x-if='canAccess("/other", "POST")' method="post" action="/save"></form>`, false},
		{`<form x-if='canAccess("/save", "GET")' method="post" action="/save"></form>`, false},
		{`<a x-if='canAccess("/preview")' :href="url"></a>`, false},
		{`<p x-if='canAccess("/a") && canAccess("/b")'></p>`, false},
		{`<div x-if='canAccess("/save", "POST")' {{if ok}}data-id="x"{{end}}></div>`, false},
	} {
		count := 0
		scanElementConditions(tc.src, func(int, string) { count++ })
		if (count > 0) != tc.want {
			t.Errorf("命中 %d 次，预期命中 %t，模板 %s", count, tc.want, tc.src)
		}
	}
}
