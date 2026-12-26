package templates

import (
	maildto "go_wp/internal/module/mail/dto"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func renderWithRoutes(t *testing.T, path, tpl string, routes map[string]string, data map[string]any, can func(string, ...string) bool, res func(string, string) *pageview.Resource) string {
	t.Helper()
	r := web.New(nil)
	r.SetRenderer(NewJetHTMLRender(".", true))
	r.Use(func(c *web.Ctx) { viewjet.AttachScope(c); c.Next() })
	for name, pat := range routes {
		r.GET(pat, func(c *web.Ctx) {}).Name(name)
	}
	old, strict := viewjet.RoutePort()
	t.Cleanup(func() { viewjet.SetRoutePort(old, strict) })
	viewjet.SetRoutePort(r.URL, false)

	d := map[string]any{
		"lang":          "zh-CN",
		"t":             TranslateFunc("zh-CN"),
		"langs":         LanguageOptions("zh-CN"),
		"lang_redirect": path,
		"req_path":      path,
		"csrf_token":    "tok-review",
		"canAccess":     can,
		"resource":      res,
	}
	for k, v := range data {
		d[k] = v
	}
	r.GET("/__probe__", func(c *web.Ctx) {
		c.HTML(http.StatusOK, tpl, d)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__probe__", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s 渲染失败: status=%d body=%s", tpl, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

var formTagRe = regexp.MustCompile(`(?s)<form\b([^>]*)>(.*?)</form>`)

func findFormByID(t *testing.T, html, id string) (attrs, body string) {
	t.Helper()
	wantID := `id="` + id + `"`
	for _, m := range formTagRe.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[1], wantID) {
			return m[1], m[2]
		}
	}
	t.Fatalf("未找到表单 id=%q", id)
	return "", ""
}

func findFormByAction(t *testing.T, html, action string) (attrs, body string) {
	t.Helper()
	wantAct := `action="` + action + `"`
	for _, m := range formTagRe.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[1], wantAct) {
			return m[1], m[2]
		}
	}
	t.Fatalf("未找到表单 action=%q", action)
	return "", ""
}

func assertUniqueFormIDs(t *testing.T, html string) {
	t.Helper()
	idRe := regexp.MustCompile(`\bid="([^"]+)"`)
	seen := map[string]int{}
	for _, m := range formTagRe.FindAllStringSubmatch(html, -1) {
		if im := idRe.FindStringSubmatch(m[1]); im != nil {
			seen[im[1]]++
		}
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("表单 id=%q 重复出现 %d 次", id, n)
		}
	}
}

func assertExactSingleNodes(t *testing.T, label, body string) {
	t.Helper()
	resN := strings.Count(body, "data-write-result")
	stN := strings.Count(body, "data-write-status")
	if resN != 1 || stN != 1 {
		t.Errorf("%s 应恰有 1 个 data-write-result 与 1 个 data-write-status，实际 result=%d status=%d；片段=%s", label, resN, stN, body)
	}
}

// 1) 普通可见 x-action 表单：恰有 1 个结果节点和 1 个状态节点；
// 2) 隐藏外置按钮表单：必须带 hidden-form，避免 request.ts statusOf / native-form.ts report 把错误写到表尾；
// 3) 危险删除确认：inventory_reasons.html 的 reason-del-* 必须保留 data-confirm-danger。
func TestReviewXActionAndHiddenFormsDOM(t *testing.T) {
	allowAll := func(string, ...string) bool { return true }
	resAll := func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} }

	t.Run("imbot_bots_hidden_forms", func(t *testing.T) {
		out := renderWithRoutes(t, "/admin/imbot/bots", "admin/imbot/bots.html", map[string]string{
			"admin.imbot.bots":       "/admin/imbot/bots",
			"admin.imbot.botNew":     "/admin/imbot/bots/new",
			"admin.imbot.botEdit":    "/admin/imbot/bots/edit",
			"admin.imbot.botTest":    "/admin/imbot/bots/test",
			"admin.imbot.botCaps":    "/admin/imbot/bots/capabilities",
			"admin.imbot.bindPicker": "/admin/imbot/bindings/picker",
		}, map[string]any{

			"Bots": []map[string]any{{
				"ID": "b1", "Name": "飞书助手", "Platform": "feishu", "AppID": "cli_1",
				"ConnState": "connected", "ConnError": "", "Status": 1, "Remark": "",
				"CanTest": true, "CanInspect": true, "CanBindDirect": true, "NextStatus": 0,
				"UpdatedAt": time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local),
			}},
			"Bindings": []map[string]any{{
				"ID": "bd1", "AdminName": "管理员", "AdminUserID": uint64(1), "CanUnbind": true,
				"BotName": "飞书助手", "BotPlatform": "feishu", "ExternalUserID": "ou_1",
				"ExternalName": "张三", "CreatedAt": time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local),
			}, {
				"ID": "bd2", "AdminName": "其他管理员", "AdminUserID": uint64(2), "CanUnbind": false,
				"BotName": "飞书助手", "BotPlatform": "feishu", "ExternalUserID": "ou_2",
				"ExternalName": "李四", "CreatedAt": time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local),
			}},
		}, allowAll, resAll)
		assertUniqueFormIDs(t, out)
		if strings.Contains(out, "bind-del-bd2") {
			t.Error("不允许解绑的记录出现解绑入口或表单")
		}
		for _, id := range []string{"bot-status-b1", "bot-del-b1", "bind-del-bd1"} {
			attrs, body := findFormByID(t, out, id)
			if !strings.Contains(attrs, "hidden-form") {
				t.Errorf("%s 缺少 hidden-form 类，错误将落到隐藏表尾而非 toast/宿主: %s", id, attrs)
			}
			if !strings.Contains(body, `name="csrf_token"`) {
				t.Errorf("%s 缺少 csrf_token", id)
			}
			if resN := strings.Count(body, "data-write-result"); resN != 1 {
				t.Errorf("%s data-write-result 数量=%d，应为 1；片段=%s", id, resN, body)
			}
			if stN := strings.Count(body, "data-write-status"); stN > 1 {
				t.Errorf("%s 重复渲染 data-write-status（数量=%d）；片段=%s", id, stN, body)
			}
		}
	})

	t.Run("knowledge_inline_x_action_single_nodes", func(t *testing.T) {
		out := renderWithRoutes(t, "/admin/knowledge", "admin/knowledge/index.html", map[string]string{
			"admin.knowledge.index": "/admin/knowledge",
		}, map[string]any{
			"Selected": "p1",
			"Projects": []map[string]any{{"ID": "p1", "Name": "官网"}},
			"Documents": []map[string]any{{
				"ID": "d1", "Title": "说明", "DocKey": "guide", "DocType": "md",
				"VersionNo": 1, "ChunkCount": 2, "UpdatedAt": "2026-12-25",
			}},
		}, allowAll, resAll)
		attrs, body := findFormByAction(t, out, "/admin/knowledge/documents/delete")
		if strings.Contains(attrs, "hidden-form") {
			t.Errorf("knowledge 内联删除表单不应为 hidden-form: %s", attrs)
		}
		assertExactSingleNodes(t, "knowledge/index.html", body)
	})

	t.Run("traffic_crawl_inline_x_action_single_nodes", func(t *testing.T) {
		out := renderWithRoutes(t, "/admin/traffic/index/crawl", "admin/traffic/components/crawl.html", map[string]string{
			"admin.seo.trafficIndexing": "/admin/traffic/indexing",
		}, map[string]any{
			"ProjectID": "p1",
			"Running":   false,
			"HasRun":    false,
			"Runs": []map[string]any{{
				"ID": 7, "StartedAt": "2026-12-25 09:00", "Status": "running", "CanCancel": true,
				"StartURL": "https://example.com", "PagesFetched": 1, "FindingsCount": 0,
			}},
		}, allowAll, resAll)
		attrs, body := findFormByAction(t, out, "/admin/traffic/index/crawl/cancel")
		if strings.Contains(attrs, "hidden-form") {
			t.Errorf("crawl 取消表单不应为 hidden-form: %s", attrs)
		}
		assertExactSingleNodes(t, "traffic/components/crawl.html", body)
	})

	t.Run("product_rating_inline_x_action_single_nodes", func(t *testing.T) {
		data := groupDData(map[string]any{"Rating": groupDProductRow().Rating})
		out, err := render(t, groupDSet(t), "admin/product/components/product_rating_panel.html", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		_, body := findFormByAction(t, out, "/api/product/rating/delete")
		assertExactSingleNodes(t, "product_rating_panel.html", body)
	})

	t.Run("sites_panel_inline_x_action_single_nodes", func(t *testing.T) {
		data := pageview.ViewMap(&projectdto.SiteManagePageResp{
			SelectedProjectID: "project-a",
			Sites: []projectdto.SiteResp{{
				ID: "site-a", ProjectID: "project-a", Name: "演示站", Status: "draft", DefaultLang: "zh-CN",
				CanActivate: true, CanSetDefault: true, CanDeleteDraft: true,
			}},
		})
		data["canAccess"] = allowAll
		data["resource"] = resAll
		out, err := render(t, groupDSet(t), "admin/project/components/sites_panel.html", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		for _, act := range []string{"/admin/sites/activate", "/admin/sites/default", "/admin/sites/delete"} {
			_, body := findFormByAction(t, out, act)
			assertExactSingleNodes(t, "sites_panel.html:"+act, body)
		}
	})

	t.Run("inventory_reasons_danger_confirm_and_hidden_form", func(t *testing.T) {
		out := renderWithRoutes(t, "/admin/inventory/reasons", "admin/inventory/inventory_reasons.html", map[string]string{
			"admin.inventory.reasons":          "/admin/inventory/reasons",
			"admin.inventory.reasonsNew":       "/admin/inventory/reasons/new",
			"admin.inventory.reasonsEdit":      "/admin/inventory/reasons/edit",
			"admin.inventory.warehouses":       "/admin/inventory/warehouses",
			"admin.inventory.settings":         "/admin/inventory/settings",
			"admin.purchase.sources":           "/admin/inventory/sources",
			"admin.purchase.purchasesSettings": "/admin/inventory/purchases/settings",
		}, map[string]any{
			"SelectedProject": "pr1",
			"LoadError":       "",
			"ListQuery":       "project=pr1",
			"Projects":        []map[string]any{{"ID": "pr1", "Name": "官网"}},
			"Reasons": []map[string]any{{
				"ID": "r1", "Code": "vip_gift", "Name": "会员赠品", "Direction": "out",
				"IsBuiltin": false, "CanEdit": true, "NextStatus": "disabled", "Status": "active", "Sort": 1,
			}},
		}, allowAll, resAll)
		assertUniqueFormIDs(t, out)
		for _, id := range []string{"reasons-bulk-status", "reasons-bulk-del"} {
			attrs, _ := findFormByID(t, out, id)
			if !strings.Contains(attrs, `data-write-include="reasons-bulk-form"`) || !strings.Contains(out, `form="`+id+`"`) {
				t.Fatalf("批量表单未绑定勾选项或按钮 %s", id)
			}
		}
		if strings.Count(out, `form="reasons-bulk-status"`) != 2 || !strings.Contains(out, `name="status" value="disabled"`) {
			t.Fatal("批量启停按钮或停用目标缺失")
		}
		attrs, body := findFormByID(t, out, "reason-del-r1")
		if !strings.Contains(attrs, "hidden-form") {
			t.Errorf("reason-del-r1 缺少 hidden-form 类: %s", attrs)
		}
		if !strings.Contains(attrs, "data-confirm-danger") {
			t.Errorf("reason-del-r1 丢失 data-confirm-danger: %s", attrs)
		}
		if !strings.Contains(attrs, `data-confirm="`) || !strings.Contains(attrs, "删除该变动原因") {
			t.Errorf("reason-del-r1 缺少原取词 data-confirm: %s", attrs)
		}
		if !strings.Contains(attrs, `action="/admin/inventory/reason/delete?project=pr1"`) {
			t.Errorf("reason-del-r1 查询参数丢失: %s", attrs)
		}
		if !strings.Contains(body, `name="csrf_token"`) || strings.Count(body, "data-write-result") != 1 || strings.Contains(body, "data-write-status") {
			t.Errorf("reason-del-r1 内部节点异常: %s", body)
		}
		if !strings.Contains(out, `form="reason-del-r1"`) {
			t.Errorf("外部删除按钮未关联 form=reason-del-r1")
		}
	})

	t.Run("mail_segments_and_membership_host_error_routing", func(t *testing.T) {
		segOut := renderWithRoutes(t, "/admin/mail/segments", "admin/mail/mail_segments.html", map[string]string{
			"admin.mail.segments":     "/admin/mail/segments",
			"admin.mail.segmentsNew":  "/admin/mail/segments/new",
			"admin.mail.segmentsForm": "/admin/mail/segments/form",
		}, map[string]any{
			"Items": []map[string]any{{"ID": "s1", "Name": "VIP", "MemberCount": 10}},
		}, allowAll, resAll)
		assertUniqueFormIDs(t, segOut)
		_, segBody := findFormByID(t, segOut, "seg-del-s1")
		if strings.Contains(segBody, "data-write-status") || strings.Contains(segBody, "data-write-result") {
			t.Errorf("seg-del-s1 不应在表单内注入隐藏 result/status（会抢占外置 #seg-write-result）: %s", segBody)
		}

		memOut := renderWithRoutes(t, "/admin/membership", "admin/membership/membership.html", map[string]string{
			"admin.membership.assignments": "/admin/membership/assignments",
			"admin.membership.tiersNew":    "/admin/membership/tiers/new",
			"admin.membership.tiersEdit":   "/admin/membership/tiers/edit",
		}, map[string]any{
			"SelectedProject": "p1",
			"Projects":        []map[string]any{{"ID": "p1", "Name": "官网"}},
			"LoadFailed":      false,
			"LoadErr":         map[string]any{"Key": "", "Fallback": ""},
			"HasTiers":        true,
			"Tiers": []map[string]any{{
				"ID": "t1", "Name": "黄金", "Remark": "", "ThresholdAmount": int64(10000),
				"SortOrder": 1, "IsDefault": false, "CanDelete": true, "HasEntitlement": false,
				"FreeShipping": false, "HasDiscount": false, "DiscountPercent": 0,
			}},
		}, allowAll, resAll)
		assertUniqueFormIDs(t, memOut)
		_, memBody := findFormByID(t, memOut, "tier-del-t1")
		if strings.Contains(memBody, "data-write-status") || strings.Contains(memBody, "data-write-result") {
			t.Errorf("tier-del-t1 不应在表单内注入隐藏 result/status（会抢占宿主错误区）: %s", memBody)
		}
	})
}

func TestCampaignListActionsMatchForms(t *testing.T) {
	routes := map[string]string{
		"admin.mail.contacts": "/admin/mail/contacts", "admin.mail.campaign": "/admin/mail/campaign", "admin.mail.campaignsNew": "/admin/mail/campaigns/new", "admin.mail.campaignPlanForm": "/admin/mail/campaign/plan-form",
	}
	items := []maildto.CampaignItem{{ID: 1, Name: "已排期", Status: "scheduled", CanCancelSchedule: true, CanDelete: true}, {ID: 2, Name: "发送中", Status: "sending"}}
	for _, tc := range []struct {
		remove, start bool
		rows          []maildto.CampaignItem
	}{{true, true, items}, {true, false, items}, {false, true, items}, {false, false, items}, {true, true, items[1:]}, {true, true, items[:0]}} {
		hasDeletable := len(tc.rows) == 2
		bulk := tc.remove && hasDeletable
		can := func(path string, _ ...string) bool {
			switch path {
			case "/api/mail/campaign/delete":
				return tc.remove
			case "/api/mail/campaign/start":
				return tc.start
			default:
				return true
			}
		}
		out := renderWithRoutes(t, "/admin/mail/campaigns", "admin/mail/mail_campaigns.html", routes, map[string]any{
			"MineOnly": false, "HasDeletable": hasDeletable, "Keyword": "", "Statuses": []string{}, "Pagination": pagination.NewPage(int64(len(tc.rows)), 1, 50),
			"Campaigns": tc.rows,
		}, can, func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} })
		for _, want := range []struct {
			id      string
			visible bool
		}{
			{"campaign-del-1", bulk}, {"campaign-cancel-1", tc.start && hasDeletable}, {"campaign-del-2", false}, {"campaign-cancel-2", false},
			{"campaign-bulk-form", bulk},
		} {
			for _, attr := range []string{"id", "form"} {
				if strings.Contains(out, attr+`="`+want.id+`"`) != want.visible {
					t.Errorf("权限 %+v，%s 的 %s 可见性应为 %v", tc, want.id, attr, want.visible)
				}
			}
		}
		if strings.Contains(out, `value="2"`) {
			t.Errorf("批量选择未隔离发送中活动：%+v", tc)
		}
	}
}
