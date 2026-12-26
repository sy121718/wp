package viewtest

import (
	"go_wp/pkg/web/webtest"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/form"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

func TestFormAndSiteSettingsRenderSharedTextarea(t *testing.T) {
	const source, app = "ui/textarea.jet", "../../../internal/templates"
	const value = "\n第一行 \"甲\" &amp;\n  {{未执行}} </textarea>\n"
	const hint = `请输入 "留言" & 备注`
	src, err := fs.ReadFile(ui.TemplatesFS(), source)
	if err != nil {
		t.Fatal(err)
	}
	// 仅标记公共源；任一宿主改回手写标签，即使其余 HTML 完全相同也会失败。
	overlay := jet.NewInMemLoader()
	overlay.Set(source, strings.Replace(string(src), "<textarea ", "<textarea data-origin-probe ", 1))
	loader := multi.NewLoader(overlay, jet.NewOSFileSystemLoader("../../../pkg/view/ui/templates"), jet.NewOSFileSystemLoader(app),
		jet.NewOSFileSystemLoader(app+"/components"), jet.NewOSFileSystemLoader("../../../pkg/builder/components/form"))
	set := viewjet.NewJetSetFromLoader(loader, false, []string{"", ".html", ".jet"})

	check := func(t *testing.T, markup string, want map[string]string) {
		t.Helper()
		tree, err := html.Parse(strings.NewReader(markup))
		if err != nil {
			t.Fatal(err)
		}
		want["data-origin-probe"] = ""
		var labels, fields int
		for n := range tree.Descendants() {
			switch n.DataAtom {
			case atom.Label:
				if selectAttrs(n)["for"] == want["id"] {
					labels++
				}
			case atom.Textarea:
				a := selectAttrs(n)
				if a["name"] != want["name"] {
					continue
				}
				fields++
				if !maps.Equal(a, want) {
					t.Errorf("控件属性 = %v，期望 %v", a, want)
				}
				if text := n.FirstChild; text == nil || text.Type != html.TextNode || text.NextSibling != nil || text.Data != value {
					t.Errorf("控件应逐字回填原文（含首尾换行），实际 %v", text)
				}
			}
		}
		if fields != 1 || labels != 1 {
			t.Errorf("%s 应有唯一控件与关联标签，实际 %d / %d", want["name"], fields, labels)
		}
	}
	t.Run("site", func(t *testing.T) {
		props, err := json.Marshal(form.Props{Fields: []form.FormField{{Type: form.FieldTextarea, Name: "note", Label: "留言", Value: value, Placeholder: hint, Required: true, MinLength: 2, MaxLength: 80}}})
		if err != nil {
			t.Fatal(err)
		}
		page := &builder.Page{Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}}, Root: []*core.Node{{ID: "contact", Type: form.Type, Props: props}}}
		p, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview))
		if err != nil {
			t.Fatal(err)
		}
		check(t, p.HTML, map[string]string{"id": "sky-form-contact-note", "name": "note", "placeholder": hint, "required": "", "minlength": "2", "maxlength": "80"})
	})
	t.Run("settings", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c := webtest.Context(nil, rec)
		c.SetRenderer(viewjet.NewJetHTMLRenderWithSet(set))
		c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/settings", nil))
		viewjet.AttachScope(c)
		if err := c.View("admin/project/settings.html", view.PreparePage(c, view.MapOf(&projectdto.SiteSettingsPageResp{Selected: "p1", Projects: []projectdto.ProjectResp{{ID: "p1"}}, SiteDesc: value}))).Render(c); err != nil {
			t.Fatalf("站点设置页渲染失败：%v", err)
		}
		if len(c.Errors()) != 0 || rec.Code != http.StatusOK {
			t.Fatalf("站点设置页渲染失败：%d %v", rec.Code, c.Errors())
		}
		check(t, rec.Body.String(), map[string]string{"id": "set-site-desc", "name": "siteDesc", "placeholder": "一句话描述站点", "class": "form-textarea", "rows": "2"})
	})
}
