package jettest_test

import (
	"io"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/view/jet/jettest"
)

type label struct{ Text string }
type row struct{ Label *label }
type rowsView struct {
	Label label
	Rows  []row
	Open  map[string]any
}

func TestFieldChecksWalkUnexecutedExpressions(t *testing.T) {
	for _, tc := range []struct{ name, source, field string }{
		{"嵌套字段", `{{ if false }}{{ .Label.Typo }}{{ end }}`, ".Label.Typo"},
		{"空列表别名", `{{ range _, r := .Rows }}{{ r.Label.Typo }}{{ end }}`, "r.Label.Typo"},
		{"换点的循环", `{{ range i := .Rows }}{{ .Label.Typo }}{{ end }}`, ".Label.Typo"},
		{"局部别名与 isset", `{{ item := .Label }}{{ isset(item.Typo) }}`, "item.Typo"},
		{"静态下标", `{{ if false }}{{ .Rows[0].Label.Typo }}{{ end }}`, ".Rows[0].Label.Typo"},
		{"管道参数", `{{ if false }}{{ .Label.Text | f(_, .Label.Typo) }}{{ end }}`, ".Label.Typo"},
		{"yield 实参", `{{ if false }}{{ yield panel(value=.Label.Typo) }}{{ end }}`, ".Label.Typo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loader := jet.NewInMemLoader()
			loader.Set("rows.jet", "记录\n"+tc.source)
			set := jet.NewSet(loader)
			tpl, err := set.GetTemplate("rows.jet")
			if err != nil {
				t.Fatal(err)
			}
			if err := tpl.Execute(io.Discard, nil, rowsView{}); err != nil {
				t.Fatalf("没有执行到错误字段，运行期不应失败：%v", err)
			}
			err = jettest.New(set).Check("rows.jet", jettest.GoValue(rowsView{}))
			if err == nil || !strings.Contains(err.Error(), "rows.jet:2:") || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("缺少字段和位置 %s：%v", tc.field, err)
			}
		})
	}
}

func TestStaticIncludeChecksEveryContextAndTerminatesRecursion(t *testing.T) {
	loader := jet.NewInMemLoader()
	loader.Set("list/main.jet", `{{ if false }}{{ include "item" .Good }}{{ include "item" .Bad }}{{ end }}`)
	loader.Set("list/item.jet", "{{ .Text }}\n{{ range _, child := .Children }}{{ include \"item\" child }}{{ end }}")
	type good struct {
		Text     string
		Children []*good
	}
	type bad struct{ Children []good }
	set := jet.NewSet(loader, jet.DevelopmentMode(true))
	checker := jettest.New(set)
	data := struct {
		Good good
		Bad  bad
	}{}
	err := checker.Check("list/main.jet", jettest.GoValue(data))
	if err == nil || !strings.Contains(err.Error(), "list/item.jet:1:") || !strings.Contains(err.Error(), "bad") {
		t.Fatalf("递归 include 应终止，并且不同点上下文不能跳过：%v", err)
	}
	if !checker.Parsed["/list/item.jet"] || checker.Checked["/list/item.jet"] == 0 {
		t.Fatal("同一 include 的正确上下文也必须被检查")
	}
}

func TestLoopScopeAndDynamicMapDoNotTreatOuterFieldsAsElementFields(t *testing.T) {
	loader := jet.NewInMemLoader()
	loader.Set("rows.jet", `{{ range i := .Rows }}{{ .Label.Text }}{{ else }}{{ .Label.Text }}{{ end }}
{{ range _, item := .Rows }}{{ item.Label.Text }}{{ .Label.Text }}{{ end }}
{{ range .Rows }}{{ .Label.Text }}{{ end }}
{{ if isset(.Open.UsesOptionalTheme) }}{{ .Open.UsesOptionalTheme.Value }}{{ end }}`)
	set := jet.NewSet(loader)
	checker := jettest.New(set)
	if err := checker.Check("rows.jet", jettest.GoValue(rowsView{})); err != nil {
		t.Fatal(err)
	}
	if len(checker.Dynamic["/rows.jet"]) == 0 || checker.Checked["/rows.jet"] == 0 {
		t.Fatal("合法的可选键应记为动态边界，不应冒充已确认字段")
	}
}
