package searchresults

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

func TestBuildViewIncludesLangAndProject(t *testing.T) {
	v := BuildView(&Props{Limit: 5}, "proj-1", "en-US")
	if v.Notice {
		t.Fatal("unexpected notice")
	}
	for _, want := range []string{"projectId=proj-1", "lang=en-US", "limit=5", "/api/site/search?"} {
		if !strings.Contains(v.BaseFragmentURL, want) {
			t.Fatalf("BaseFragmentURL %q missing %q", v.BaseFragmentURL, want)
		}
	}
}

func TestBuildViewOmitsEmptyLang(t *testing.T) {
	v := BuildView(&Props{}, "proj-1", "")
	if strings.Contains(v.BaseFragmentURL, "lang=") {
		t.Fatalf("empty lang should not appear in URL: %q", v.BaseFragmentURL)
	}
}

func TestBuildViewMissingProjectNotice(t *testing.T) {
	v := BuildView(&Props{}, "", "zh-CN")
	if !v.Notice {
		t.Fatal("missing project should set notice")
	}
}

func TestSearchWidgetRendersWithoutEvaluatedAttributes(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := set.GetTemplate("search_widget")
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	err = tpl.Execute(&output, vars, struct {
		Classes  string
		CustomID string
		V        View
	}{V: BuildView(&Props{}, "proj-1", "zh-CN")})
	if err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, want := range []string{`role="search"`, `method="get"`, `name="q"`, `data-site-view="search"`, `aria-live="polite"`, "/api/site/search?"} {
		if !strings.Contains(html, want) {
			t.Fatalf("搜索产物缺少 %q", want)
		}
	}
	for _, forbidden := range []string{"autofocus", "<dialog", "hx-", "load[", "js:", "/_fragments/"} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("搜索产物仍需动态求值: %q", forbidden)
		}
	}
}

func TestSearchWidgetModalMode(t *testing.T) {
	v := BuildView(&Props{Mode: ModeModal, TriggerLabel: "全站检索"}, "proj-1", "zh-CN")
	if !v.IsModal {
		t.Fatal("ModeModal 应开启弹窗形态")
	}
	attrs, _ := v.DeclareFeatures()
	hasModalFeat := false
	for _, a := range attrs {
		if a == "data-search-modal" {
			hasModalFeat = true
		}
	}
	if !hasModalFeat {
		t.Fatalf("弹窗形态应声明 data-search-modal，实际 %v", attrs)
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := set.GetTemplate("search_widget")
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	if err := tpl.Execute(&output, vars, struct {
		Classes  string
		CustomID string
		V        View
	}{V: v}); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, want := range []string{"data-search-open", "全站检索", `<dialog class="sky-search-modal" data-search-dialog`, `aria-haspopup="dialog"`, `type="search" autofocus`, "data-search-close"} {
		if !strings.Contains(html, want) {
			t.Fatalf("弹窗模板缺少 %q；实际：\n%s", want, html)
		}
	}

	var b core.CSSBuckets
	CompileCSS("sr", &Props{
		Mode:        ModeModal,
		InputBg:     "#f8fafc",
		BorderColor: "#cbd5e1",
		Radius:      "14px",
		BtnBg:       "#0f172a",
		BtnColor:    "#fef08a",
	}, &b)
	css := b.String()
	for _, want := range []string{".sky-search-modal::backdrop", "#f8fafc", "#cbd5e1", "14px", "#0f172a", "#fef08a"} {
		if !strings.Contains(css, want) {
			t.Fatalf("搜索弹窗样式缺少 %q；实际：\n%s", want, css)
		}
	}
}
