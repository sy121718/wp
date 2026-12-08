package l10nservice

import "testing"

// TestEntityTitleAndPathFallsBackToRouteForPages：页面实体没有 title 槽位，
// 标题要退到 route（再退 slug），否则翻译中心会把页面显示成裸 UUID。
func TestEntityTitleAndPathFallsBackToRouteForPages(t *testing.T) {
	cases := []struct {
		name       string
		slots      []SlotView
		wantTitle  string
		wantPathIs string
	}{
		{
			name: "title 优先",
			slots: []SlotView{
				{Path: "route", Source: "about-us", Kind: "plain"},
				{Path: "title", Source: "关于我们", Kind: "plain"},
				{Path: "slug", Source: "about"},
			},
			wantTitle:  "关于我们",
			wantPathIs: "/about",
		},
		{
			name: "页面实体退到 route",
			slots: []SlotView{
				{Path: "route", Source: "/about-us/", Kind: "plain"},
				{Path: "slug", Source: "about", Kind: "slug"},
			},
			wantTitle:  "/about-us/",
			wantPathIs: "/about",
		},
		{
			name: "没有 slug 时路径退到 route",
			slots: []SlotView{
				{Path: "route", Source: "landing", Kind: "plain"},
			},
			wantTitle:  "landing",
			wantPathIs: "/landing",
		},
		{
			name: "页面只有 route/slug 时标题退到路径片段，不显示裸 UUID",
			slots: []SlotView{
				{Path: "route/slug", Source: "about-us", Kind: "slug"},
			},
			wantTitle:  "about-us",
			wantPathIs: "/about-us",
		},
		{
			name: "页面 SEO 标题优先于 route/slug",
			slots: []SlotView{
				{Path: "settings/seo/title", Source: "关于我们", Kind: "plain"},
				{Path: "route/slug", Source: "about-us", Kind: "slug"},
			},
			wantTitle:  "关于我们",
			wantPathIs: "/about-us",
		},
		{
			name:       "都没有则留空，交由调用方退回 id",
			slots:      []SlotView{{Path: "body", Source: "<p>x</p>"}},
			wantTitle:  "",
			wantPathIs: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			title, path := entityTitleAndPath(tc.slots)
			if title != tc.wantTitle {
				t.Errorf("标题 = %q，期望 %q", title, tc.wantTitle)
			}
			if path != tc.wantPathIs {
				t.Errorf("路径 = %q，期望 %q", path, tc.wantPathIs)
			}
		})
	}
}
