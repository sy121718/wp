package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkGroupedRespond(t *testing.T, mounts string, templates map[string]string) (*pageFieldReport, error) {
	t.Helper()
	dir, roots := writeFixtureModule(t, templates)
	for name, src := range map[string]string{
		"go.mod": "module go_wp\n\ngo 1.27.0\n",
		"pkg/web/web.go": `package web
type Ctx struct{}
func (*Ctx) Respond(any,error){}
type Router struct{}
func (*Router) Group(string) *Router{return nil}
func (*Router) Scene(string) *Router{return nil}
func (*Router) GET(string,...any) *RouteHandle{return nil}
func (*Router) POST(string,...any) *RouteHandle{return nil}
func (*Router) Fragment() *Router{return nil}
func (*Router) Action() *Router{return nil}
func (*Router) JSON() *Router{return nil}
type RouteHandle struct{}
func (*RouteHandle) Page(...string) *RouteHandle{return nil}
func (*RouteHandle) Fragment(...string) *RouteHandle{return nil}
func (*RouteHandle) Action() *RouteHandle{return nil}
func (*RouteHandle) JSON() *RouteHandle{return nil}
func (*RouteHandle) Name(string) *RouteHandle{return nil}`,
		"pkg/platform/platform.go": `package platform
import "go_wp/pkg/web"
type Platform struct{ API, BaseAPI, Router, AdminPages *web.Router }`,
		"page/handler.go": `package page
import ("go_wp/pkg/web"; plat "go_wp/pkg/platform")
type Handle struct{}
func read() (*OrdersData,error){ return nil,nil }
func (*Handle) Detail(c *web.Ctx){ c.Respond(read()) }
func (*Handle) Reply(c *web.Ctx){ c.Respond(read()) }
func (*Handle) Other(c *web.Ctx){ c.Respond(read()) }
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
	return checkPageFields(opt)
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

func TestRespondGroupSkipsBlocksMultipleTemplatesAndJSON(t *testing.T) {
	report, err := checkGroupedRespond(t, `
g := p.BaseAPI.Group("chat")
g.GET("a",h.Detail).Fragment("a.html")
g.POST("b",h.Detail).Fragment("b.html")
g.GET("part",h.Reply).Fragment()
g.JSON().GET("other",h.Other)
`, map[string]string{
		"a.html": "{{.MissingA}}", "b.html": "{{.MissingB}}",
		"part.html":           "{* @route GET /api/chat/part block=body *}\n{{.Outside}}",
		"api/chat/other.html": "{{.MissingJSON}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.MappedTemplates != 0 || len(report.Warnings) != 0 {
		t.Fatalf("错误套用整页字段：%+v", report)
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
	// Detail 仅 JSON，Reply 同时用于 HTML，Other 无法证明是 JSON。
	if report.CallSites != 2 || report.MappedTemplates != 1 || report.UncoveredCalls != 1 || report.CheckedFields != 1 {
		t.Fatalf("JSON 归属不准确：%+v", report)
	}
}

func TestRespondActionIsNotHTML(t *testing.T) {
	report, err := checkGroupedRespond(t, `
 p.API.Action().POST("/save",h.Detail)
 p.API.POST("/reply",h.Reply).Action()
 p.API.POST("/mixed",h.Other).Action()
 p.API.GET("/mixed",h.Other).Fragment("other.html")
 `, map[string]string{"other.html": "{{.Orders}}"})
	if err != nil {
		t.Fatal(err)
	}
	if report.CallSites != 1 || report.MappedTemplates != 1 || report.UncoveredCalls != 0 {
		t.Fatalf("操作协议与片段归属错误: %+v", report)
	}
}
