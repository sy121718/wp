package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func groupedRespondOptions(t *testing.T, mounts string, templates map[string]string) pageCheckOptions {
	t.Helper()
	dir, roots := writeFixtureModule(t, templates)
	for name, src := range map[string]string{
		"go.mod": "module go_wp\n\ngo 1.27.0\n",
		"pkg/web/web.go": `package web
type Ctx struct{}
func (*Ctx) Respond(any,error){}
type Router struct{}
func Chain(_ []any,h any)[]any{return []any{h}}
func (*Router) Group(string) *Router{return nil}
func (*Router) Scene(string) *Router{return nil}
func (*Router) GET(string,...any) *RouteHandle{return nil}
func (*Router) POST(string,...any) *RouteHandle{return nil}
func (*Router) Page() *Router{return nil}
func (*Router) Fragment() *Router{return nil}
func (*Router) SuccessFragment() *Router{return nil}
func (*RouteHandle) OnSuccess(string,...string) *RouteHandle{return nil}
func (*Router) Action() *Router{return nil}
func (*Router) JSON() *Router{return nil}
type RouteHandle struct{}
func (*RouteHandle) Page(...string) *RouteHandle{return nil}
func (*RouteHandle) Fragment(...string) *RouteHandle{return nil}
func (*RouteHandle) Action() *RouteHandle{return nil}
func (*RouteHandle) JSON() *RouteHandle{return nil}
type APIMeta struct{}
func (*RouteHandle) OpenAPI(APIMeta)*RouteHandle{return nil}
func (*RouteHandle) Name(string) *RouteHandle{return nil}`,
		"pkg/platform/platform.go": `package platform
import "go_wp/pkg/web"
type Platform struct{ API, BaseAPI, Router, AdminPages, WorkbenchPages, OpenAPI, OpenAPIRoot *web.Router }`,
		"page/handler.go": `package page
import ("go_wp/pkg/web"; plat "go_wp/pkg/platform")
type Handle struct{}
func fail() error {panic("fixture")}
func read() (*OrdersData,error){ return nil,nil }
func (*Handle) Detail(c *web.Ctx) (any, error) { return read() }
func (*Handle) Reply(c *web.Ctx) (any, error)  { return read() }
func (*Handle) Other(c *web.Ctx) (any, error)  { return read() }
func (*Handle) Data(c *web.Ctx)(any,error) {
 ignored:=func()(any,error){return map[string]any{},nil}
 _=ignored
 if c==nil{return nil,fail()}
 return read()
}
func (*Handle) Data2(c *web.Ctx)(interface{},error) {
 data,err:=read()
 if err!=nil{return nil,err}
 return data,nil
}
func (*Handle) Write(c *web.Ctx) error {return nil}
func mount(p *plat.Platform, h *Handle, prefix string) {
` + mounts + `
}`,
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
	}
	opt := fixtureOptions(dir, roots)
	opt.Renders = defaultRenderShapes()
	return opt
}

func checkGroupedRespond(t *testing.T, mounts string, templates map[string]string) (*pageFieldReport, error) {
	t.Helper()
	return checkPageFields(groupedRespondOptions(t, mounts, templates))
}

func TestRouteDeclarationsOutsideSelectedTemplates(t *testing.T) {
	opt := groupedRespondOptions(t, `
 p.AdminPages.GET("/system",h.Data)
 p.AdminPages.GET("/other",h.Data2)
`, map[string]string{
		"system.html": "{{.UnrelatedComponent}}",
		"other.html":  "{* @route GET /admin/other *}\n{{.MissingOther}}",
	})
	app := filepath.Join(opt.Dir, "internal", "templates")
	if err := os.MkdirAll(app, 0755); err != nil {
		t.Fatal(err)
	}
	writeApp := func(header string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(app, "system.html"), []byte(header+"\n{{.MissingSystem}}"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeApp("{* @route GET /admin/system *}")
	report, err := checkPageFields(opt)
	if err != nil || report.MappedTemplates != 1 || len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "MissingOther") {
		t.Fatalf("跨目录声明应只用于校验绑定，不能误查同名组件或漏掉本目录字段：%+v %v", report, err)
	}
	appOpt := opt
	appOpt.Roots = []string{app, opt.Roots[0]}
	report, err = checkPageFields(appOpt)
	if err != nil || report.MappedTemplates != 2 || len(report.Warnings) != 2 || !strings.Contains(strings.Join(report.Warnings, "\n"), "MissingSystem") {
		t.Fatalf("显式包含应用根时应只扫描一次并检查字段：%+v %v", report, err)
	}
	writeApp("{* @route GET /admin/other *}")
	if _, err := checkPageFields(opt); err == nil || !strings.Contains(err.Error(), "重复声明 GET /admin/other") {
		t.Fatalf("跨目录重复声明未被拒绝：%v", err)
	}
	writeApp("")
	if _, err := checkPageFields(opt); err == nil || !strings.Contains(err.Error(), "GET /admin/system 数据处理器缺少视图声明") {
		t.Fatalf("缺少真实声明未被拒绝：%v", err)
	}
}

func TestRespondPlatformGroupsAndMethods(t *testing.T) {
	report, err := checkGroupedRespond(t, `
const chat = "livechat/"
const reply = "/reply"
g := p.API.Group(chat).Scene("livechat")
var detail = g.Group("/conversations")
detail.GET("detail", nil, h.Detail).Fragment()
g.Fragment().POST(reply, h.Reply)
p.AdminPages.Group("stats").GET("",h.Other).Page()
`, map[string]string{
		"detail.html":      "{* @route GET /api/livechat/conversations/detail *}\n{{.MissingDetail}}",
		"reply.html":       "{* @route POST /api/livechat/reply *}\n{{.MissingReply}}",
		"wrong.html":       "{* @route GET /api/livechat/reply *}\n{{.WrongMethod}}",
		"admin/stats.html": "{{.Orders}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if report.MappedTemplates != 3 || len(report.Warnings) != 2 || !strings.Contains(warnings, "MissingDetail") || !strings.Contains(warnings, "MissingReply") {
		t.Fatalf("路由组或请求方法未按挂载路径映射：%+v", report)
	}
}

func TestRespondGroupDoesNotGuessDynamicPrefixOrOtherTypes(t *testing.T) {
	report, err := checkGroupedRespond(t, `
p.API.Group(prefix).GET("/detail",h.Detail).Fragment().Name("admin.detail")
g := p.API.Group("chat")
if prefix != "" { g = p.API.Group("other") }
g.POST("/reply",h.Reply).Fragment()
fake := struct{API *web.Router}{}
fake.API.Group("chat").GET("/detail",h.Other).Fragment()
`, map[string]string{
		"detail.html": "{* @route GET /detail *}\n{* @route GET /admin/detail *}\n{* @route GET /api/chat/detail *}\n{{.Missing}}",
		"reply.html":  "{* @route POST /reply *}\n{* @route POST /api/chat/reply *}\n{{.Missing}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.MappedTemplates != 0 || report.UncoveredCalls != 3 || len(report.Skipped) != 3 {
		t.Fatalf("动态前缀应明确跳过：%+v", report)
	}
}

func TestRespondGroupChecksBlocksAndMultipleTemplatesWithoutJSON(t *testing.T) {
	report, err := checkGroupedRespond(t, `
g := p.BaseAPI.Group("chat")
g.GET("a",h.Detail).Fragment("a.html")
g.POST("b",h.Detail).Fragment("b.html")
g.GET("part",h.Reply).Fragment()
g.JSON().GET("other",h.Other)
`, map[string]string{
		"a.html": "{{.MissingA}}", "b.html": "{{.MissingB}}",
		"part.html":           "{* @route GET /api/chat/part block=body *}\n{{.Outside}}{{block body()}}{{.MissingInside}}{{end}}",
		"api/chat/other.html": "{{.MissingJSON}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if report.MappedTemplates != 3 || len(report.Warnings) != 3 || !strings.Contains(warnings, "MissingA") || !strings.Contains(warnings, "MissingB") || !strings.Contains(warnings, "MissingInside") || strings.Contains(warnings, "Outside") || strings.Contains(warnings, "MissingJSON") {
		t.Fatalf("多个视图或局部块未独立校验：%+v", report)
	}
}

func TestRespondGroupRejectsConflictingDeclarations(t *testing.T) {
	for _, route := range []string{
		`p.API.GET("/detail",h.Detail).Fragment("different.html")`,
		`p.API.JSON().GET("/detail",h.Detail)`,
		`p.API.GET("/detail",h.Detail).JSON()`,
		`p.API.GET("/detail",h.Detail).Action()`,
		`p.API.Action().GET("/detail",h.Detail)`,
	} {
		_, err := checkGroupedRespond(t, route, map[string]string{"detail.html": "{* @route GET /api/detail *}\n{{.Orders}}"})
		if err == nil || !strings.Contains(err.Error(), "GET /api/detail") {
			t.Errorf("%s 未报告声明冲突：%v", route, err)
		}
	}
}

func TestRespondGroupCountsOnlyProvenJSONOutsideUI(t *testing.T) {
	report, err := checkGroupedRespond(t, `
g := p.API.Group(prefix)
g.JSON().GET("detail", h.Detail)
g.POST("reply", h.Reply).JSON()
p.BaseAPI.GET("/reply",h.Reply).Fragment("reply.html")
`, map[string]string{"reply.html": "{{.Orders}}"})
	if err != nil {
		t.Fatal(err)
	}
	// Detail 仅 JSON；Reply 同时用于 HTML 且有一处绑定模板。
	if report.CallSites != 1 || report.MappedTemplates != 1 || report.CheckedFields != 1 {
		t.Fatalf("JSON 归属不准确：%+v", report)
	}
}

func TestRespondActionIsNotHTML(t *testing.T) {
	report, err := checkGroupedRespond(t, `
 p.API.Action().POST("/save",h.Write)
 p.API.POST("/reply",h.Write).Action()
 p.API.POST("/mixed",h.Write).Action()
 p.API.GET("/mixed",h.Other).Fragment("other.html")
 `, map[string]string{"other.html": "{{.Orders}}"})
	if err != nil {
		t.Fatal(err)
	}
	if report.CallSites != 1 || report.MappedTemplates != 1 || report.UncoveredCalls != 0 {
		t.Fatalf("操作协议与片段归属错误: %+v", report)
	}
}

func TestDirectReturnsUseServiceResult(t *testing.T) {
	report, err := checkGroupedRespond(t, `
 p.AdminPages.GET("/list",h.Data)
 p.AdminPages.GET("/drawer",h.Data2).Fragment("drawer.html")
 p.API.JSON().GET("/list",h.Data)
 p.AdminPages.POST("/save",h.Write)
 p.AdminPages.SuccessFragment().POST("/notice",h.Write).OnSuccess("done")
 `, map[string]string{
		"list.html":   "{* @route GET /admin/list *}\n{{.Orders}}{{.MissingList}}",
		"drawer.html": "{{.MissingDrawer}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if report.MappedTemplates != 2 || len(report.Warnings) != 2 || !strings.Contains(warnings, "MissingList") || !strings.Contains(warnings, "MissingDrawer") {
		t.Fatalf("未检查业务结果实际类型: %+v", report)
	}
}
func TestDirectReturnsRejectActionTemplate(t *testing.T) {
	_, err := checkGroupedRespond(t, `p.AdminPages.Page().POST("/save",h.Write)`, map[string]string{"bad.html": "{* @route POST /admin/save *}\n{{.Orders}}"})
	if err == nil || !strings.Contains(err.Error(), "POST /admin/save") {
		t.Fatalf("错误签名被当成 HTML: %v", err)
	}
}
func TestDirectReturnsInferFragmentBlock(t *testing.T) {
	_, err := checkGroupedRespond(t, `p.AdminPages.Page().GET("/rows",h.Data)`, map[string]string{"rows.html": "{* @route GET /admin/rows block=rows *}\n{{block rows()}}{{.Orders}}{{end}}"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBareTemplateRequiresFragment(t *testing.T) {
	files := map[string]string{"rows.html": "{* @route GET /admin/rows bare *}\n{{.Orders}}"}
	if _, err := checkGroupedRespond(t, `p.AdminPages.Page().GET("/rows",h.Data)`, files); err != nil {
		t.Fatal(err)
	}
	if _, err := checkGroupedRespond(t, `p.AdminPages.GET("/rows",h.Data).Page()`, files); err == nil || !strings.Contains(err.Error(), "bare") {
		t.Fatalf("显式 Page 与 bare 不应同时生效: %v", err)
	}
}

func TestDirectReturnsCheckStaticBindingOnly(t *testing.T) {
	_, err := checkGroupedRespond(t, `p.AdminPages.GET("/missing",h.Data)`, nil)
	if err == nil || !strings.Contains(err.Error(), "GET /admin/missing") {
		t.Fatalf("未拒绝缺少绑定的数据路由: %v", err)
	}
	_, err = checkGroupedRespond(t, `
 p.AdminPages.Group(prefix).GET("/unknown",h.Data)
 p.OpenAPI.GET("/records",h.Data2)
 `, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = checkGroupedRespond(t, `p.AdminPages.GET("/rows",h.Data).Page()`, map[string]string{"rows.html": "{* @route GET /admin/rows block=rows *}\n{{block rows()}}{{.Orders}}{{end}}"})
	if err == nil || !strings.Contains(err.Error(), "block") {
		t.Fatalf("显式 Page 与 block 不应同时生效: %v", err)
	}
}

func TestSuccessFragmentRejectsData(t *testing.T) {
	_, err := checkGroupedRespond(t, `p.AdminPages.SuccessFragment().POST("/wrong",h.Data)`, map[string]string{"other.html": "{{.Orders}}"})
	if err == nil || !strings.Contains(err.Error(), "公共成功片段") {
		t.Fatalf("错误签名未被拒绝: %v", err)
	}
}

func TestScenePreservesBoundRoute(t *testing.T) {
	report, err := checkGroupedRespond(t, `
g := p.AdminPages.Group("catalog")
g = g.Scene("product")
g.GET("/detail",h.Detail).Name("admin.catalog.detail")
`, map[string]string{"detail.html": "{* @route GET /admin/catalog/detail *}\n{{.MissingDetail}}"})
	if err != nil || report.MappedTemplates != 1 || len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "MissingDetail") {
		t.Fatalf("Scene 后应保留真实前缀并报告缺失字段：%+v，%v", report, err)
	}
}

func TestRouterHelperArgumentsAcrossPackages(t *testing.T) {
	opt := groupedRespondOptions(t, `
}
func Register(api,admin,work *web.Router,h *Handle){
	api.Group("orders").GET("data",h.Data).OpenAPI(web.APIMeta{})
	nested(h,admin.Group("orders"))
	nested(h,work.Group("workbench"))
}
func nested(h *Handle,r *web.Router){
	g:=r.Scene("orders")
	g.GET("detail",h.Detail).Name("admin.detail")
`, map[string]string{
		"admin.html": "{* @route GET /admin/orders/detail *}\n{{.MissingAdmin}}",
		"work.html":  "{* @route GET /workbench/detail *}\n{{.MissingWork}}",
	})
	mount := `package render
import ("go_wp/page";"go_wp/pkg/platform")
func setup(p *platform.Platform,h *page.Handle){
	a:=p.AdminPages
	page.Register(p.OpenAPI,a,p.WorkbenchPages,h)
}`
	if err := os.WriteFile(filepath.Join(opt.Dir, "render", "mount.go"), []byte(mount), 0644); err != nil {
		t.Fatal(err)
	}
	report, err := checkPageFields(opt)
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if report.UncoveredCalls != 0 || report.MappedTemplates != 2 || len(report.Warnings) != 2 || !strings.Contains(warnings, "MissingWork") || !strings.Contains(warnings, "MissingAdmin") {
		t.Fatalf("应沿实参检查两个 HTML 挂载点，并排除 OpenAPI JSON：%+v", report)
	}
}

func TestRouterHelperConflictsAndMetadata(t *testing.T) {
	for _, tc := range []struct{ mount, path string }{
		{`setup(p.OpenAPIRoot,h)`, "GET /api/v1/data"},
		{`setup(p.AdminPages,h)`, "GET /admin/data"},
		{`setup(p.OpenAPI,h);setup(p.WorkbenchPages,h)`, "GET /data"},
	} {
		_, err := checkGroupedRespond(t, tc.mount+`
}
func setup(r *web.Router,h *Handle){
	r.GET("/data",h.Data).OpenAPI(web.APIMeta{})
`, nil)
		if err == nil || !strings.Contains(err.Error(), tc.path) || !strings.Contains(err.Error(), "缺少视图声明") {
			t.Fatalf("OpenAPI 元数据不能代替 JSON 协议，缺失挂载 %s: %v", tc.path, err)
		}
	}
	_, err := checkGroupedRespond(t, `setup(p.OpenAPI,h)
}
func setup(g *web.Router,h *Handle){g.GET("/data",h.Data)`, map[string]string{"bad.html": "{* @route GET /api/v1/data *}\n{{.Orders}}"})
	if err == nil || !strings.Contains(err.Error(), "GET /api/v1/data 不是 HTML 路由") {
		t.Fatalf("辅助函数遗漏 JSON 与模板冲突 %v", err)
	}
}

func TestRouterHelperDoesNotGuessDynamicOrRecursiveArguments(t *testing.T) {
	report, err := checkGroupedRespond(t, `
	recursive(p.AdminPages.Group(prefix),h)
}
func recursive(g *web.Router,h *Handle){
	if h==nil{recursive(g.Group("branch"),h)}
	g.GET("/detail",h.Detail).Name("admin.detail")
`, map[string]string{"bad.html": "{* @route GET /admin/detail *}\n{{.Missing}}"})
	if err != nil || report.MappedTemplates != 0 || report.UncoveredCalls != 1 {
		t.Fatalf("动态来源或递归调用不应按名称猜测：%+v %v", report, err)
	}
}

func TestInlineRouteHandlerDoesNotBindNestedCallbacks(t *testing.T) {
	report, err := checkGroupedRespond(t, `
	p.AdminPages.GET("/inline",func(c *web.Ctx)(any,error){
		ignored:=func(*web.Ctx)(any,error){return map[string]any{"unrelated":true},nil}
		_ = ignored
		if c==nil{return nil,fail()}
		return read()
	})
	p.OpenAPI.GET("/data",func(*web.Ctx)(any,error){return read()})
	p.AdminPages.GET(prefix,func(*web.Ctx)(any,error){return read()})
	p.BaseAPI.Fragment().GET("/chain",web.Chain(nil,func(*web.Ctx)(any,error){return read()})...).Fragment("chain.html")
	`, map[string]string{
		"inline.html": "{* @route GET /admin/inline *}\n{{.Orders}}{{.MissingInline}}",
		"chain.html":  "{{.MissingChain}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if report.CallSites != 3 || report.MappedTemplates != 2 || report.NonViews != 1 || report.UncoveredCalls != 1 || len(report.Warnings) != 2 || !strings.Contains(warnings, "MissingInline") || !strings.Contains(warnings, "MissingChain") {
		t.Fatalf("内联注册、动态路径和普通回调未正确区分：%+v", report)
	}
}

func TestUnknownTypedRouteHandlersAreReported(t *testing.T) {
	report, err := checkGroupedRespond(t, `
	factory:=func()func(*web.Ctx)(any,error){return h.Data}
	p.AdminPages.GET("/factory",factory()).Page("list.html")
	p.OpenAPI.GET("/json",factory())
	var unknown func(*web.Ctx)(any,error)
	p.AdminPages.GET(prefix,unknown)
	var opaque any
	p.AdminPages.GET("/opaque",opaque)
	`, map[string]string{"list.html": "{{.Missing}}"})
	if err != nil {
		t.Fatal(err)
	}
	if report.CallSites != 2 || report.UncoveredCalls != 2 || report.NonViews != 1 || report.MappedTemplates != 0 || len(report.Skipped) != 2 || !strings.Contains(strings.Join(report.Skipped, "\n"), "GET /admin/factory") {
		t.Fatalf("动态处理器必须按已知签名统计且不猜测模板数据：%+v", report)
	}
}

func TestInlineAndDynamicHandlersRespectRouteProtocols(t *testing.T) {
	for _, mount := range []string{
		`p.AdminPages.GET("/missing",func(*web.Ctx)(any,error){return read()})`,
		`p.AdminPages.SuccessFragment().Fragment().GET("/wrong",h.Data)`,
		`p.AdminPages.SuccessFragment().JSON().GET("/data",h.Data)`,
		`p.OpenAPI.GET("/action",func(*web.Ctx) error{return nil}).Action()`,
		`var data func(*web.Ctx)(any,error);p.API.Action().POST("/wrong",data)`,
		`p.OpenAPI.GET("/wrong",func(*web.Ctx)(any,error){return read()})`,
	} {
		_, err := checkGroupedRespond(t, mount, map[string]string{"wrong.html": "{* @route GET /api/v1/wrong *}\n{* @route GET /admin/wrong *}\n{{.Orders}}"})
		if err == nil {
			t.Errorf("遗漏协议或声明冲突 %s", mount)
		}
	}
}

func TestSharedHandlerFactory(t *testing.T) {
	r, err := checkGroupedRespond(t, `
 p.AdminPages.GET("/a",h.form("a")).Page("a.html")
 p.AdminPages.GET("/b",h.form("b")).Page("b.html")
 p.AdminPages.GET("/c",h.choose(prefix)).Page("c.html")
 }
 func (*Handle) form(action string) func(*web.Ctx)(any,error){
 return func(*web.Ctx)(any,error){return read()}
 }
 func (h *Handle) choose(s string) func(*web.Ctx)(any,error){
 if s=="" {return h.Data}
 return func(*web.Ctx)(any,error){return read()}
 `, map[string]string{"a.html": "{{.MissingA}}", "b.html": "{{.MissingB}}", "c.html": "{{.Unknown}}"})
	if err != nil || r.MappedTemplates != 2 || r.UncoveredCalls != 1 || len(r.Warnings) != 2 {
		t.Fatalf("同一闭包应检查两个模板，多分支工厂仍需报告：%+v %v", r, err)
	}
}

func TestImportedRouteBlock(t *testing.T) {
	r, err := checkGroupedRespond(t, `p.AdminPages.GET("/rows",h.Data)`, map[string]string{
		"rows.html":   "{* @route GET /admin/rows block=rows *}\n{{import \"shared.html\"}}{{.Unrelated}}",
		"shared.html": "{{block rows()}}{{.MissingInRows}}{{end}}",
	})
	if err != nil || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "shared.html:1") || !strings.Contains(r.Warnings[0], "MissingInRows") {
		t.Fatalf("应按引擎实际选中的块检查：%+v %v", r, err)
	}
}

func TestEmptyAndUnknownSuccessfulReturns(t *testing.T) {
	r, err := checkGroupedRespond(t, `
 p.AdminPages.GET("/named",func(c *web.Ctx)(data any,err error){data=OrdersData{};return}).Page("list.html")
 p.AdminPages.GET("/empty",func(c *web.Ctx)(any,error){return nil,nil}).Page("list.html")
 `, map[string]string{"list.html": "{{.Orders}}"})
	if err != nil || r.UncoveredCalls != 1 || r.CallSites != 2 || r.MappedTemplates != 1 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], ".Orders") {
		t.Fatalf("显式空数据应校验缺失字段，裸返回应报告未归属：%+v %v", r, err)
	}
}

func TestOnlyFrameworkForwardsAreExcluded(t *testing.T) {
	opt := groupedRespondOptions(t, "", map[string]string{"list.html": "{{.Missing}}"})
	writeExtraFile(t, opt.Dir, "pkg/web/view.go", `package web
 func(c *Ctx) View(tpl string,data ...any){}
 func(c *Ctx) Fragment(tpl string,data ...any){c.View(tpl,data...)}
 func(c *Ctx) Other(tpl string,data any){c.View(tpl,data)}
 func(c *Ctx) List(){(*Ctx).View(c,"list.html",structData{})}
 type structData struct{}
 `)
	opt.Renders = defaultRenderShapes()
	r, err := checkPageFields(opt)
	if err != nil || r.UncoveredCalls != 1 || r.Forwarded != 1 || len(r.Warnings) != 1 {
		t.Fatalf("普通方法或方法表达式被跳过：%+v %v", r, err)
	}
}
