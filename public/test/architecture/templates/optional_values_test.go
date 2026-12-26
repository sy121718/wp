package templates

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 只匹配无副作用的字段路径。裸变量可能尚未定义，集合操作仍会报告变量拼写错误。
const optionalPath = `(?:[A-Za-z_]\w*)?(?:\.[A-Za-z_]\w*)+`

var (
	optionalComment    = regexp.MustCompile(`(?s)\{\*.*?\*\}|<!--.*?-->`)
	optionalExpression = regexp.MustCompile(`(?s)\{\{.*?\}\}|(?:\s(?:x-[\w-]+|:[\w-]+)\s*=\s*)(?:"[^"]*"|'[^']*')`)
	redundantSlice     = regexp.MustCompile(`\blen\s*\(\s*` + optionalPath + `\s*\?\?\s*slice\s*\(\s*\)\s*\)`)
	// 仅限制直接取值或赋值。请求变量与不同类型上下文之间的嵌套回退可能需要探测字段。
	redundantDefault = regexp.MustCompile(`(?:\{\{-?|:=|=\s*["'])\s*isset\s*\(\s*(` + optionalPath + `)\s*\)\s*\?\s*(` + optionalPath + `)\s*:`)
	// == 0 时需要区分缺失和已提供的空集合，不能删掉存在性判断。
	redundantLength = regexp.MustCompile(`\bisset\s*\(\s*(` + optionalPath + `)\s*\)\s*&&\s*len\s*\(\s*(` + optionalPath + `)\s*\)\s*(?:>\s*0|!=\s*0|>=\s*1)\b`)
)

func redundantOptionalValues(src string) []string {
	var bad []string
	for _, expr := range optionalExpression.FindAllString(optionalComment.ReplaceAllString(src, ""), -1) {
		bad = append(bad, redundantSlice.FindAllString(expr, -1)...)
		for _, rule := range []*regexp.Regexp{redundantDefault, redundantLength} {
			for _, match := range rule.FindAllStringSubmatch(expr, -1) {
				if match[1] == match[2] {
					bad = append(bad, match[0])
				}
			}
		}
	}
	return bad
}

func TestOptionalValueRules(t *testing.T) {
	for src, want := range map[string]bool{
		`{{len(.Rows ?? slice())}}`:                      true,
		`<i x-if="len(row.Extras.Rows ?? slice()) > 0">`: true,
		`{{ title := isset(.Title) ? .Title : "" }}`:     true,
		`<input :value='isset(row.ID) ? row.ID : ""'>`:   true,
		`{{if isset(.Rows) && len(.Rows) > 0}}`:          true,
		`<i x-if='isset(r.Rows) && len(r.Rows) != 0'>`:   true,
		`{{isset(.ID) ? .Name : ""}}`:                    false,
		`{{if isset(.Rows) && len(.Other) > 0}}`:         false,
		`{{if isset(.Rows) && len(.Rows) == 0}}`:         false,
		`{{value ?? (isset(.Value) ? .Value : "")}}`:     false,
		`{{len(.Rows ?? .Defaults)}}`:                    false,
		`{{len(optional ?? slice())}}`:                   false,
		`{* {{len(.Rows ?? slice())}} *}`:                false,
		`<div x-if="isset(.Count)">`:                     false,
	} {
		if got := redundantOptionalValues(src); (len(got) != 0) != want {
			t.Errorf("%s 命中 %q，期望命中 %t", src, got, want)
		}
	}
}

func TestTemplatesAvoidRedundantOptionalValues(t *testing.T) {
	source, err := newUICompositeFS(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range source.Keys() {
		if !strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".jet") {
			continue
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range redundantOptionalValues(string(data)) {
			t.Errorf("%s 存在冗余缺省判断 %q，请直接用 len 或 ??", name, match)
		}
	}
}
