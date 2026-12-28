package templates

import (
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

func TestProjectFilterModes(t *testing.T) {
	set := jet.NewSet(newAdminLoader(t), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tpl, err := set.Parse("admin/project-filter-probe.html", `{{import "/admin/partials/project_filter.html"}}
 {{yield projectFilter(id="visible", projects=., selected="p2")}}
 {{yield projectFilter(id="auto", projects=., selected="", label="工程", srOnly=true, auto=true, emptyLabel="全部工程")}}`)
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_ string, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, []struct{ ID, Name string }{{"p1", "<商城>"}, {"p2", "企业"}}); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, part := range []string{`<label for="visible">站点工程</label>`, `<label class="sr-only" for="auto">工程</label>`, `value="p2" selected`, `value="" selected`, `&lt;商城&gt;`} {
		if !strings.Contains(got, part) {
			t.Fatalf("缺少 %s，实际 %s", part, got)
		}
	}
	if strings.Count(got, "data-auto-submit") != 1 || strings.Count(got, "selected") != 2 || strings.Count(got, "全部工程") != 1 {
		t.Fatalf("选中项或自动提交错误 %s", got)
	}
}
