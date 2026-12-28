package templates

import (
	funnelmodel "go_wp/internal/module/funnel/model"
	funnelservice "go_wp/internal/module/funnel/service"
	loyaltymodel "go_wp/internal/module/loyalty/model"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	orderdto "go_wp/internal/module/order/dto"
	submodel "go_wp/internal/module/subscription/model"
	subservice "go_wp/internal/module/subscription/service"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func TestGrowthFormsCreateAndEdit(t *testing.T) {
	for _, tc := range []struct {
		module, action string
		data           any
		fields         map[string]string
	}{
		{"funnel", "/admin/funnels/save", funnelservice.View{
			ProjectID: "p", SiteID: "s",
			Campaigns: []funnelservice.Campaign{{Campaign: funnelmodel.Campaign{ID: "existing", ProjectID: "p", SiteID: "s", Name: "活动", Version: 3}, Variants: &funnelservice.CampaignVersion{MainVariantID: "a", BumpVariantID: "b", PostVariantID: "c"}}},
		}, map[string]string{"mainVariantId": "a", "bumpVariantId": "b", "postVariantId": "c"}},
		{"subscription", "/admin/subscriptions/plans/save", subservice.View{
			ProjectID: "p", SiteID: "s", Plans: []submodel.Plan{{ID: "existing", ProjectID: "p", SiteID: "s", Name: "计划", Version: 3, VariantID: "d", IntervalCount: 2, IntervalUnit: "week"}},
		}, map[string]string{"variantId": "d", "intervalCount": "2"}},
	} {
		t.Run(tc.module, func(t *testing.T) {
			root := defectDOM(t, "admin/"+tc.module+"/index.html", defectPageData(tc.data))
			forms := peAll(root, func(n *html.Node) bool { return n.Data == "form" && peAttr(n, "action") == tc.action })
			if tc.module == "subscription" {
				if len(forms) != 1 || len(peAll(root, func(n *html.Node) bool {
					return peAttr(n, "data-drawer-src") != "" && strings.Contains(peAttr(n, "data-drawer-src"), "/admin/subscriptions/plans/edit?")
				})) != 1 {
					t.Fatal("订阅计划列表只渲染新建表单和远程编辑入口")
				}
				drawer := defectDOM(t, "admin/subscription/drawers/plan_edit.html", defectPageData(tc.data.(subservice.View).Plans[0]))
				forms = append(forms, peAll(drawer, func(n *html.Node) bool { return n.Data == "form" && peAttr(n, "action") == tc.action })...)
			}
			if len(forms) != 2 {
				t.Fatalf("新建与编辑表单数 %d", len(forms))
			}
			ids := map[string]bool{}
			for i, form := range forms {
				id := peAttr(form, "id")
				if id == "" || ids[id] {
					t.Fatalf("表单编号为空或重复 %q", id)
				}
				ids[id] = true
				values := map[string]string{}
				for _, n := range peAll(form, func(n *html.Node) bool { return n.Data == "input" || n.Data == "select" }) {
					if id := peAttr(n, "id"); id != "" {
						if ids[id] {
							t.Errorf("重复控件编号 %q", id)
						}
						ids[id] = true
					}
					name := peAttr(n, "name")
					values[name] = peAttr(n, "value")
					if name == "enabled" && peHasAttr(n, "checked") != (i == 0) {
						t.Error("新建默认启用，编辑保留停用状态")
					}
				}
				if values["projectId"] != "p" || values["siteId"] != "s" || values["enabled"] != "true" {
					t.Fatalf("工程、站点或启用字段有误：%v", values)
				}
				if i == 0 {
					if _, ok := values["id"]; ok {
						t.Error("新建不能提交已有编号")
					}
					continue
				}
				if values["id"] != "existing" || values["version"] != "3" {
					t.Fatalf("缺少版本约束：%v", values)
				}
				for key, want := range tc.fields {
					if values[key] != want {
						t.Errorf("%s 得到 %q，期望 %q", key, values[key], want)
					}
				}
			}
		})
	}
}

func TestTradeActionSaveUsesAuthorizedForm(t *testing.T) {
	for _, tc := range []struct {
		path, action, label string
		data                any
	}{
		{"funnel/index", "/admin/funnels/save", "保存", funnelservice.View{ProjectID: "p", SiteID: "s"}},
		{"subscription/index", "/admin/subscriptions/plans/save", "保存", subservice.View{ProjectID: "p", SiteID: "s"}},
		{"loyalty/loyalty", "/admin/loyalty/settings", "保存规则", loyaltyservice.Workspace{ProjectID: "p", SiteID: "s", Policy: &loyaltymodel.Policy{}}},
		{"order/taxes", "/admin/order-taxes/save", "保存", orderdto.TaxAdminResp{Taxes: &orderdto.TaxRulesResp{ProjectID: "p"}}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			data := defectPageData(tc.data)
			// 只给当前表单的 POST 路由授权。
			data["canAccess"] = func(path string, methods ...string) bool {
				return path == tc.action && len(methods) == 1 && methods[0] == "POST"
			}
			renderForm := func() []*html.Node {
				root := defectDOM(t, "admin/"+tc.path+".html", data)
				return peAll(root, func(n *html.Node) bool { return n.Data == "form" && peAttr(n, "action") == tc.action })
			}
			forms := renderForm()
			if len(forms) != 1 || !peHasAttr(forms[0], "data-write-reload") {
				t.Fatal("应有一个保存后重载的授权表单")
			}
			buttons := peAll(forms[0], func(n *html.Node) bool { return n.Data == "button" && peAttr(n, "type") == "submit" })
			if len(buttons) != 1 || !peClass(buttons[0], "btn-primary") || peAttr(buttons[0], "data-shortcut") != "ctrl+s" || !peHasAttr(buttons[0], "data-requires-js") || !peHasAttr(buttons[0], "hidden") || !peHasAttr(buttons[0], "disabled") || peText(buttons[0]) != tc.label {
				t.Error("保存按钮应保留原样式、文案、快捷键和脚本就绪保护")
			}
			data["canAccess"] = func(string, ...string) bool { return false }
			if len(renderForm()) != 0 {
				t.Error("无写权限时不应输出保存表单")
			}
		})
	}
}
