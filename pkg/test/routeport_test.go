package test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go_wp/pkg/web"
)

func TestRoutePortActionNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo_router.go")
	if err := os.WriteFile(path, []byte(`package routes
func setup() {
 g.Action().POST("/save",h.Save).Name("admin.save")
 pages.Scene("demo").POST("/delete",h.Delete).Action().Name("admin.delete")
}
 `), 0600); err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	if err := registerNamedRoutesFromFile(r, "/admin", path); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin.save", "admin.delete"} {
		if !slices.Contains(r.RouteNames(), name) {
			t.Errorf("未识别 %s", name)
		}
	}
}

func TestRoutePortChainedNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routes.go")
	if err := os.WriteFile(path, []byte(`package routes
func setup() {
 // pages.GET("/comment",h.List).Name("comment")
 pages.GET("/unnamed", h.List).Page(TemplateConst)
 pages.GET("/full", mw.Check(")"), h.List).Page(TemplateConst).Scene(scene).Name("full")
 g.Scene("group").GET("/fragment", h.Drawer).Fragment("a)b").Name("part")
 pages.Group("group/").Group("/child").Page().GET("/list", h.List).Use(mw.Check()).Name("group")
 adminPages.GET("/plain", h.Show).Page().Name("plain")
 x.AdminPages.Fragment().GET("/partial", h.Show).Name("partial")
 g.POST("/update", h.Update).Action().Name("save")
 pages.GET("/raw", h.Raw).Stream().Name("raw")
 pages.GET("/data", h.Data).JSON().OnSuccess("queryOK").Name("data")
 adminPages.SuccessFragment().POST("/cancel",h.Cancel).OnSuccess(key, "已取消").Name("cancel")
 pages.GET("/long", func(){ println(")") }).
    Scene("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx").
    Fragment(tpl.Name).Name("long")
 workbenchPages.GET("/other", h.List).Page().Name("other")
 previews := pages.Group("", web.NoStore)
 previews.Stream().GET("/frame", h.Frame).Name("preview")
 nested := previews.Group("/reports").JSON()
 nested.GET("/details", h.Detail).Name("nested")
 nested.GET("", h.List).Name("index")
 nested.GET(dynamicPath, h.Other).Name("dynamic")
 {
  previews := workbenchPages.Group("/private")
  previews.GET("/secret", h.Private).Name("private")
 }
 previews.GET("/after", h.Other).Name("after")
 pages.GET("/noName", h.List).Fragment()
 something.Name("unrelated")
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	if err := registerNamedRoutesFromFile(r, "/admin", path); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"full": "/full", "part": "/fragment", "group": "/group/child/list", "plain": "/plain", "partial": "/partial", "save": "/update", "raw": "/raw", "data": "/data", "cancel": "/cancel", "long": "/long", "preview": "/frame", "nested": "/reports/details", "after": "/after", "index": "/reports"}
	if len(r.RouteNames()) != len(want) {
		t.Errorf("识别了 %v", r.RouteNames())
	}
	for name, path := range want {
		if got, err := r.URL(name); err != nil || got != "/admin"+path {
			t.Errorf("%s => %q, %v", name, got, err)
		}
	}
}
