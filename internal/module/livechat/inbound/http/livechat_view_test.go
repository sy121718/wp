package livechathttp

import (
	"testing"

	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

func TestLivechatViewBindings(t *testing.T) {
	for _, dev := range []bool{true, false} {
		r := web.New(templates.NewJetHTMLRender("internal/templates", dev))
		h := new(Handle)
		setupLivechatPages(r.Group("/admin"), h)
		setupLivechatAdminAPI(&platform.Platform{API: r.Group("/api")}, h)
		for _, prefix := range []string{"/admin/livechat", "/api/livechat"} {
			if err := r.Group(prefix).BindViews(); err != nil {
				t.Fatal(err)
			}
		}
		const detail = "admin/livechat/components/conversation_detail.html"
		want := map[string]string{
			"GET /admin/livechat/conversations":      "admin/livechat/conversations.html",
			"GET /admin/livechat/settings":           "admin/livechat/settings.html",
			"GET /api/livechat/conversations/detail": detail,
			"POST /api/livechat/reply":               detail,
			"POST /api/livechat/takeover":            detail,
			"POST /api/livechat/release":             detail,
			"POST /api/livechat/close":               detail,
			"POST /api/livechat/dissolve-room":       detail,
		}
		for _, route := range r.Routes() {
			key := route.Method + " " + route.Path
			if got := route.View.Template; got != want[key] {
				t.Errorf("dev=%v %s 模板为 %q，期望 %q", dev, key, got, want[key])
			}
			delete(want, key)
		}
		if len(want) != 0 {
			t.Fatalf("缺少客服路由 %v", want)
		}
	}
}

func TestLivechatDetailResponsesRequireBothPermissions(t *testing.T) {
	r := web.New(nil)
	api := r.Group("/api").WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	setupLivechatAdminAPI(&platform.Platform{API: api}, new(Handle))
	for _, path := range []string{"reply", "takeover", "release", "close", "dissolve-room", "stream"} {
		method := "POST"
		if path == "stream" {
			method = "GET"
		}
		route, ok := r.LookupRoute(method, "/api/livechat/"+path)
		if !ok {
			t.Fatalf("找不到客服路由 %s", path)
		}
		target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget)
		extra, _ := route.Meta(mw.AdditionalAuthzKey).(*[]mw.AuthzTarget)
		if !ok || target.Obj != "" || extra == nil || len(*extra) != 1 || (*extra)[0].Obj != "/api/livechat/conversations/detail" || (*extra)[0].Act != "GET" {
			t.Errorf("%s 应同时核验自身权限和会话详情权限", path)
		}
	}
}
