package viewtest

import (
	"go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"testing"

	"go_wp/internal/builder/publish"
	navdto "go_wp/internal/module/navigation/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/form"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

const selectOrigin = "data-select-source-probe"

func TestNavigationAndCoreFormUseSharedSelect(t *testing.T) {
	const projectID = "68aa3641-64aa-4000-a000-000000000001"
	nav := form.FormField{Name: "target", Label: "Open link in", Value: "blank", Options: []form.FormOption{
		{Value: "self", Label: "This tab"}, {Value: "blank", Label: "A new tab"},
	}}
	i18n.InjectForTest(map[string]map[string]string{
		"navFieldTarget": {"en-US": nav.Label},
		"navTargetSelf":  {"en-US": nav.Options[0].Label},
		"navTargetBlank": {"en-US": nav.Options[1].Label},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	site := form.FormField{Type: form.FieldSelect, Name: "course", Label: "Workshop topic", Value: `C++ "STL"`, Required: true, Options: []form.FormOption{
		{Value: "go", Label: "Go basics"}, {Value: `C++ "STL"`, Label: "C++: vector<T> & algorithms"},
	}}
	props, err := json.Marshal(form.Props{Fields: []form.FormField{site}})
	if err != nil {
		t.Fatal(err)
	}
	page := &builder.Page{Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}}, Root: []*core.Node{{ID: "workshop", Type: form.Type, Props: props}}}

	check := func(t *testing.T, admin web.Renderer, components *jet.Set, marked bool) {
		t.Run("navigation", func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := webtest.Context(nil, rec)
			c.SetRenderer(admin)
			c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/navigations/edit", nil))
			c.Request().Header.Set("Accept-Language", "en-US")
			viewjet.AttachScope(c)
			if err := c.View("admin/navigation/navigation_edit.html", view.PreparePage(c, view.MapOf(&navdto.NavigationEditPageResp{
				Echo: navdto.NavigationEditEcho{
					ID: "68aa3641-64aa-4000-a000-000000000002", ProjectID: projectID, Kind: "header", Title: "Guide", Path: "/guide", Target: nav.Value, UpdatedAt: "2026-11-19T12:00:00Z",
				},
			}))).Render(c); err != nil {
				t.Fatalf("导航编辑片段未渲染：%v", err)
			}
			if len(c.Errors()) != 0 || rec.Code != http.StatusOK {
				t.Fatalf("导航编辑片段未渲染：%d %v", rec.Code, c.Errors())
			}
			assertSelectDOM(t, rec.Body.String(), nav, true, marked)
		})
		for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
			t.Run(string(mode), func(t *testing.T) {
				m := publish.Manifest{SourceType: publish.SourceTypePage, SourceID: "68aa3641-64aa-4000-a000-000000000003", CanonicalPath: "/workshop", Lang: "en-US"}
				opts := append(pipeline.ClientAssetOptions(), builder.WithComponentSet(components), builder.WithCompileMode(mode),
					builder.WithProjectID(projectID), builder.WithLanguage(m.Lang), builder.WithCurrentPath(m.CanonicalPath), builder.WithFormRecorder(m.FormRecorder()))
				p, err := builder.Compile(page, opts...)
				if err != nil {
					t.Fatal(err)
				}
				doc, err := builder.RenderDocument(p)
				if err != nil {
					t.Fatal(err)
				}
				assertSelectDOM(t, doc, site, false, marked)
			})
		}
	}

	t.Run("release", func(t *testing.T) {
		set, err := templates.NewEmbeddedComponentSet()
		if err != nil {
			t.Fatal(err)
		}
		check(t, templates.NewJetHTMLRender("", false), set, false)
	})
	t.Run("shared-source", func(t *testing.T) {
		// 只给公共源中的控件和选项加标记；任一调用方若改为复制标签，即便正常 DOM 相同，也会在这里失去标记。
		shared := ui.TemplatesFS()
		src, err := fs.ReadFile(shared, ui.SelectTemplate)
		if err != nil {
			t.Fatal(err)
		}
		overlay := jet.NewInMemLoader()
		overlay.Set(ui.SelectTemplate, strings.NewReplacer("<select", "<select "+selectOrigin, "<option", "<option "+selectOrigin).Replace(string(src)))
		controls := fsTemplateLoader{fs: shared}
		const dir = "../../../internal/templates"
		loader := multi.NewLoader(overlay, controls, jet.NewOSFileSystemLoader("../../../pkg/builder/components/form"),
			jet.NewOSFileSystemLoader(dir), jet.NewOSFileSystemLoader(dir+"/components"))
		set := viewjet.NewJetSetFromLoader(loader)
		check(t, templates.NewJetHTMLRenderWithSet(set), set, true)
	})
}

// fsTemplateLoader 把 fs.FS 包成 Jet Loader：测试里只服务公共 UI 模板源。
type fsTemplateLoader struct{ fs fs.FS }

func (l fsTemplateLoader) Open(name string) (io.ReadCloser, error) {
	return l.fs.Open(strings.TrimPrefix(path.Clean("/"+name), "/"))
}

func (l fsTemplateLoader) Exists(name string) bool {
	st, err := fs.Stat(l.fs, strings.TrimPrefix(path.Clean("/"+name), "/"))
	return err == nil && !st.IsDir()
}

func assertSelectDOM(t *testing.T, markup string, want form.FormField, admin, marked bool) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	var controls []*html.Node
	labels := map[string]string{}
	var targetErrors int
	for n := range doc.Descendants() {
		switch n.DataAtom {
		case atom.Label:
			labels[selectAttrs(n)["for"]] = selectText(n)
		case atom.P:
			if a := selectAttrs(n); a["id"] == "nav-edit-target-error" && a["role"] == "alert" {
				targetErrors++
			}
		case atom.Select:
			if selectAttrs(n)["name"] == want.Name {
				controls = append(controls, n)
			}
		}
	}
	if len(controls) != 1 {
		t.Fatalf("应有一个 name=%q 的原生下拉，实际 %d 个", want.Name, len(controls))
	}
	a := selectAttrs(controls[0])
	if a["id"] == "" || labels[a["id"]] != want.Label || !slices.Contains(strings.Fields(a["class"]), "form-select") {
		t.Errorf("%s 的标签关联或控件样式不符：属性 %v，标签 %q", want.Name, a, labels[a["id"]])
	}
	if admin && (a["id"] != "nav-edit-target" || targetErrors != 1) {
		t.Errorf("导航打开方式应有固定控件 ID 和唯一错误区，实际 %q / %d", a["id"], targetErrors)
	}
	for key, expected := range map[string]bool{"data-ui-select": true, "required": want.Required, "disabled": false, selectOrigin: marked} {
		if _, has := a[key]; has != expected {
			t.Errorf("%s 的属性 %s 存在=%t，期望 %t", want.Name, key, has, expected)
		}
	}
	var options []form.FormOption
	for n := range controls[0].Descendants() {
		if n.DataAtom != atom.Option {
			continue
		}
		a := selectAttrs(n)
		_, selected := a["selected"]
		_, disabled := a["disabled"]
		_, fromSource := a[selectOrigin]
		if selected != (a["value"] == want.Value) || disabled || fromSource != marked {
			t.Errorf("%s 的选项状态或来源不符：%v", want.Name, a)
		}
		options = append(options, form.FormOption{Value: a["value"], Label: selectText(n)})
	}
	if !slices.Equal(options, want.Options) {
		t.Errorf("%s 的提交值与选项文案应按顺序还原：实际 %#v，期望 %#v", want.Name, options, want.Options)
	}
}

func selectAttrs(n *html.Node) map[string]string {
	a := make(map[string]string, len(n.Attr))
	for _, attr := range n.Attr {
		a[attr.Key] = attr.Val
	}
	return a
}

func selectText(n *html.Node) string {
	var out strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			out.WriteString(d.Data)
		}
	}
	return strings.TrimSpace(out.String())
}
