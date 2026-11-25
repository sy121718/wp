package builder

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/view/jet/jettest"
)

func TestHeadingTemplateStaticFieldContract(t *testing.T) {
	const path = "pkg/builder/components/heading/heading.jet"
	page := frontendPage(t, `[{"id":"heading","type":"core.heading","props":{"text":"标题"}}]`)
	view, err := NodeViewOf(page.Root[0], true, fieldContractContext())
	if err != nil || view == nil || view.Template != "heading" {
		t.Fatalf("未得到生产标题视图：%+v，err=%v", view, err)
	}
	original, ok := core.OwnedTemplate(view.Template)
	if !ok {
		t.Fatal("标题模板未登记")
	}
	parse := func(t *testing.T, source string) (*jet.Template, *jettest.Checker) {
		t.Helper()
		loader := jet.NewInMemLoader()
		loader.Set(path, source)
		set := jet.NewSet(loader)
		tpl, err := set.GetTemplate(path)
		if err != nil {
			t.Fatalf("模板必须能被 Jet 解析：%v", err)
		}
		return tpl, jettest.New(set)
	}
	ctx := jettest.GoValue(view, "V")
	_, checker := parse(t, original)
	if err := checker.Check(path, ctx); err != nil {
		t.Fatal(err)
	}
	if checker.Checked["/"+path] == 0 {
		t.Fatal("标题入口未检查任何字段")
	}

	prefix := strings.TrimRight(original, "\n") + "\n"
	location := fmt.Sprintf("%s:%d:", path, strings.Count(prefix, "\n")+1)
	const field = ".V.NoSuchField"
	for _, tc := range []struct {
		name      string
		source    string
		failsExec bool
	}{
		{"直接输出", "{{ " + field + " }}", true},
		{"isset 缺字段", "{{ if !isset(" + field + ") }}缺省{{ end }}", false},
		{"未执行的 if", "{{ if false }}{{ " + field + " }}{{ end }}", false},
		{"未执行的 else", "{{ if true }}标题{{ else }}{{ " + field + " }}{{ end }}", false},
		{"三目未选分支", "{{ true ? .V.Text : " + field + " }}", false},
		{"双变量 range 的数据源", "{{ if false }}{{ range _, seg := " + field + " }}{{ seg }}{{ end }}{{ end }}", false},
		{"双变量 range 的空循环", "{{ range _, seg := .V.Segments }}{{ " + field + " }}{{ end }}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl, checker := parse(t, prefix+tc.source)
			if err := tpl.Execute(io.Discard, nil, view); (err != nil) != tc.failsExec {
				t.Fatalf("运行期是否报错应为 %t，实际 %v", tc.failsExec, err)
			}
			if err := checker.Check(path, ctx); err == nil || !strings.Contains(err.Error(), location) || !strings.Contains(err.Error(), field) {
				t.Fatalf("静态检查应定位到 %s %s，实际 %v", location, field, err)
			}
		})
	}
	// 单变量 range 取索引，同时令点切为元素；空循环的 else 则仍能读标题。
	_, checker = parse(t, prefix+"{{ range i := .V.Segments }}{{ i }}{{ . }}{{ else }}{{ .V.Text }}{{ end }}")
	if err := checker.Check(path, ctx); err != nil {
		t.Fatalf("合法的循环与外层点上下文不应误报：%v", err)
	}
}
