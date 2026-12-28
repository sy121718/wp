package templates

import (
	funnelmodel "go_wp/internal/module/funnel/model"
	funnelservice "go_wp/internal/module/funnel/service"
	orderdto "go_wp/internal/module/order/dto"
	submodel "go_wp/internal/module/subscription/model"
	subservice "go_wp/internal/module/subscription/service"
	view "go_wp/pkg/view"
	"golang.org/x/net/html"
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
			Campaigns: []funnelmodel.Campaign{{ID: "existing", ProjectID: "p", SiteID: "s", Name: "活动", Version: 3}},
			Versions:  map[string]funnelservice.CampaignVersion{"existing": {MainVariantID: "a", BumpVariantID: "b", PostVariantID: "c"}},
		}, map[string]string{"mainVariantId": "a", "bumpVariantId": "b", "postVariantId": "c"}},
		{"subscription", "/admin/subscriptions/plans/save", subservice.View{
			ProjectID: "p", SiteID: "s", Plans: []submodel.Plan{{ID: "existing", ProjectID: "p", SiteID: "s", Name: "计划", Version: 3, VariantID: "d", IntervalCount: 2, IntervalUnit: "week"}},
		}, map[string]string{"variantId": "d", "intervalCount": "2"}},
	} {
		t.Run(tc.module, func(t *testing.T) {
			root := defectDOM(t, "admin/"+tc.module+"/index.html", defectPageData(tc.data))
			forms := peAll(root, func(n *html.Node) bool { return n.Data == "form" && peAttr(n, "action") == tc.action })
			if len(forms) != 2 {
				t.Fatalf("新建与编辑表单数 %d", len(forms))
			}
			ids := map[string]bool{}
			for i, form := range forms {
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
		path, action string
		data         any
	}{
		{"funnel/index", "/admin/funnels/save", funnelservice.View{ProjectID: "p", SiteID: "s"}},
		{"subscription/index", "/admin/subscriptions/plans/save", subservice.View{ProjectID: "p", SiteID: "s"}},
		{"order/taxes", "/admin/order-taxes/save", orderdto.TaxAdminResp{Taxes: &orderdto.TaxRulesResp{ProjectID: "p"}}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			data := defectPageData(tc.data)
			// 仅由 x-action 获得当前 POST 授权，按钮不再独立查询。
			data["canAccess"] = func(path string, methods ...string) bool { return false }
			renderForm := func() []*html.Node {
				root := defectDOM(t, "admin/"+tc.path+".html", data)
				return peAll(root, func(n *html.Node) bool { return n.Data == "form" && peAttr(n, "action") == tc.action })
			}
			forms := renderForm()
			if len(forms) != 1 || !peHasAttr(forms[0], "data-write-reload") {
				t.Fatal("应有一个保存后重载的授权表单")
			}
			buttons := peAll(forms[0], func(n *html.Node) bool { return n.Data == "button" && peAttr(n, "type") == "submit" })
			if len(buttons) != 1 || !peClass(buttons[0], "btn-primary") || peAttr(buttons[0], "data-shortcut") != "ctrl+s" || !peHasAttr(buttons[0], "data-requires-js") || !peHasAttr(buttons[0], "hidden") || !peHasAttr(buttons[0], "disabled") || peText(buttons[0]) != "保存" {
				t.Error("保存按钮应保留原样式、文案、快捷键和脚本就绪保护")
			}
			data["resource"] = func(string, string) *view.Resource { return nil }
			if len(renderForm()) != 0 {
				t.Error("无写权限时不应输出保存表单")
			}
		})
	}
}
