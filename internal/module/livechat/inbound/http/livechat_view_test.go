package livechathttp

import (
	"testing"

	"go_wp/internal/templates"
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
