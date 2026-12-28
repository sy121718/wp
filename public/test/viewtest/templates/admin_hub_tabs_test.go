package templates

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestAdminRouteTabsKeepPermissionsAndCurrentLink(t *testing.T) {
	for _, tc := range []struct {
		file, call, grant, href, label string
		links                          int
	}{
		{"system/components/audit_tabs", `auditTabs(act="settings")`, "/admin/system/audit-logs", "/admin/system/audit-logs?tab=settings", "设置变更", 2},
		{"system/components/system_tabs", `systemTabs(act="google")`, "/api/sysconfig/get", "/admin/system/google", "Google 授权", 4},
		{"inventory/components/inventory_settings_tabs", `inventorySettingsTabs(act="reasons", proj="p+1")`, "/api/inventory/reason/list", "/admin/inventory/reasons?project=p%2B1", "变动原因字典", 1},
		{"traffic/components/seo_opps_tabs", `seoOppsTabs(act="keywords", proj="p+1")`, "/admin/traffic/keywords", "/admin/traffic/keywords?project=p%2B1", "关键词与机会", 1},
		{"knowledge/components/nav", `knowledgeNav(active="docs", project="p+1")`, "", "/admin/knowledge?project=p%2B1", "文档库", 3},
	} {
		t.Run(tc.file, func(t *testing.T) {
			tpl, err := groupDSet(t).Parse("tab_host", `{{import "admin/`+tc.file+`.html"}}{{yield `+tc.call+`}}`)
			if err != nil {
				t.Fatal(err)
			}
			vars := groupDRenderScope().VarMap()
			vars.Set("canAccess", func(rawURL, method string) bool {
				path, _, _ := strings.Cut(rawURL, "?")
				switch path {
				case "/admin/system", "/admin/system/google", "/admin/system/dataforseo", "/admin/system/extensions":
					path = "/api/sysconfig/get"
				case "/admin/inventory/reasons":
					path = "/api/inventory/reason/list"
				}
				return method == "GET" && path == tc.grant
			})
			var buf strings.Builder
			if err := tpl.Execute(&buf, vars, nil); err != nil {
				t.Fatal(err)
			}
			root, err := html.Parse(strings.NewReader(buf.String()))
			if err != nil {
				t.Fatal(err)
			}
			links := peAll(root, func(n *html.Node) bool { return peEl(n, "a") })
			if len(links) != tc.links {
				t.Fatalf("期望 %d 个授权链接，实际 %s", tc.links, buf.String())
			}
			current := 0
			for _, link := range links {
				active := peAttr(link, "href") == tc.href
				if active {
					current++
				}
				if active && strings.TrimSpace(peText(link)) != tc.label || (peAttr(link, "aria-current") == "page") != active || (peClass(link, "is-active") || peClass(link, "btn-primary")) != active {
					t.Fatalf("链接正文或选中状态错误：%s", buf.String())
				}
			}
			if current != 1 {
				t.Fatalf("缺少唯一当前项 %q：%s", tc.href, buf.String())
			}
		})
	}
}
