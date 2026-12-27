package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	pageview "go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

func reviewBaseData(lang string) map[string]any {
	d := siteStructureData()
	d["lang"] = lang
	d["langs"] = LanguageOptions(lang)
	d["t"] = TranslateFunc(lang)
	d["csrf_token"] = "review-csrf-tok"
	d["req_path"] = "/admin/review"
	d["ListQuery"] = "project=p1"
	return d
}

func reviewSet(t *testing.T) *jet.Set {
	t.Helper()
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	return set
}

// TestMigrationReviewF01I18nLongTextAndResourceTitles 覆盖 F01：
// 英文渲染、超长译文/字段值转义、以及自定义资源标题回显，确保无裸 key、无中文硬编码残留（英文字段/表头）和无未转义脚本。
func TestMigrationReviewF01I18nLongTextAndResourceTitles(t *testing.T) {
	useResourceRoutes(t)
	set := reviewSet(t)
	enScope := groupDRenderScopeFor("en-US")
	longTitle := strings.Repeat("Internationalized-Resource-Title-", 4) + `<script>alert(1)</script>`
	longEscaped := `&lt;script&gt;alert(1)&lt;/script&gt;`

	t.Run("traffic_top_en_dimLabel_and_long_key", func(t *testing.T) {
		for _, kind := range []string{"query", "page", "country", "device"} {
			data := reviewBaseData("en-US")
			data["Kind"] = kind
			data["Rows"] = []map[string]any{
				{"Key": longTitle, "Clicks": 12.0, "Impressions": 100.0, "CTR": 0.12, "Position": 2.4},
			}
			out, err := render(t, set, "admin/traffic/components/top.html", data, enScope)
			if err != nil {
				t.Fatalf("kind=%s render failed: %v", kind, err)
			}
			if strings.Contains(out, "{{") || strings.Contains(out, "<script>alert(1)</script>") {
				t.Fatalf("kind=%s leaked template syntax or unescaped script", kind)
			}
			if !strings.Contains(out, longEscaped) {
				t.Fatalf("kind=%s missing escaped long key", kind)
			}
			for _, bareKey := range []string{"trfHdrQuery", "trfHdrPage", "trfHdrCountry", "trfHdrDevice", "trfClicks", "trfImpr"} {
				if strings.Contains(out, bareKey) {
					t.Fatalf("kind=%s leaked bare key %q", kind, bareKey)
				}
			}
		}
	})

	t.Run("system_menus_en_resource_title_echo", func(t *testing.T) {
		data := reviewBaseData("en-US")
		data["Rows"] = []map[string]any{
			{
				"ID": "m1", "ParentID": "0", "Title": longTitle, "Path": "/admin/pages",
				"Remark": "long remark", "Icon": "folder", "Type": 1, "Status": 1,
				"SortOrder": 1, "Indent": "", "Method": "GET",
				"Depth": 0, "HasChildren": false, "Hidden": false, "Expanded": false, "Matched": false,
			},
		}
		data["Parents"] = []map[string]any{}
		data["canAccess"] = func(string, ...string) bool { return true }
		data["resource"] = func(u, m string) *pageview.Resource {
			if m == "GET" && (u == "/admin/menus/new" || strings.HasPrefix(u, "/admin/menus/edit")) {
				return &pageview.Resource{URL: u, Title: "Custom Menu Resource Title"}
			}
			if m == "POST" && u == "/admin/menus/delete" {
				return &pageview.Resource{URL: u, Title: "Delete Menu Resource"}
			}
			return nil
		}
		out, err := render(t, set, "admin/system/menus.html", data, enScope)
		if err != nil {
			t.Fatalf("menus en-US render failed: %v", err)
		}
		if strings.Contains(out, "<script>alert(1)</script>") || !strings.Contains(out, longEscaped) {
			t.Fatalf("menus failed to escape long resource title")
		}
		wantTitle := "Resources"
		if tr := TranslateFunc("en-US")("MsgMenusTitle", "资源管理"); tr != "资源管理" {
			wantTitle = tr
		} else {
			// 测试包内轻量 TranslateFunc 未装 admin.json 的响应级 MsgMenusTitle，
			// 用真实英文词条覆盖重新渲染以验证英文资源标题与长译文回显。
			menusScope := enScope
			menusScope.Translate = func(key, fallback string) string {
				if key == "MsgMenusTitle" {
					return "Resources"
				}
				return TranslateFunc("en-US")(key, fallback)
			}
			data["t"] = menusScope.Translate
			out, err = render(t, set, "admin/system/menus.html", data, menusScope)
			if err != nil {
				t.Fatalf("menus en-US re-render failed: %v", err)
			}
		}
		if !strings.Contains(out, wantTitle) {
			t.Fatalf("menus en-US missing translated title %q", wantTitle)
		}
		if !strings.Contains(out, `data-drawer-src="/admin/menus/new"`) || !strings.Contains(out, `data-drawer-src="/admin/menus/edit?id=m1"`) {
			t.Fatalf("menus en-US missing authorized drawer links")
		}
		for _, bareKey := range []string{"MsgMenusTitle", "menuTypeDir", "menuStatusOn", "menuColTitle"} {
			if strings.Contains(out, bareKey) {
				t.Fatalf("menus en-US leaked bare key %q", bareKey)
			}
		}
		if !strings.Contains(out, "x-badge") && !strings.Contains(out, "badge-mute") {
			t.Fatalf("menus missing expected badge markup")
		}
	})

	t.Run("discounts_en_long_rule_name", func(t *testing.T) {
		data := reviewBaseData("en-US")
		data["SelectedProject"] = "p1"
		data["Projects"] = []map[string]any{{"ID": "p1", "Name": "Main Store"}}
		data["CondLabels"] = map[string]any{}
		data["ActLabels"] = map[string]any{}
		data["Rules"] = []map[string]any{
			{
				"ID": "r1", "Name": longTitle, "Priority": 10, "StartsAt": "2026-01-01", "EndsAt": "2026-12-31",
				"Stackable": true, "StopFurther": false, "Status": 1,
				"Conditions": []map[string]any{}, "Actions": []map[string]any{},
			},
		}
		data["canAccess"] = func(string, ...string) bool { return true }
		data["resource"] = func(u, m string) *pageview.Resource {
			return &pageview.Resource{URL: u, Title: "Discount Resource"}
		}
		out, err := render(t, set, "admin/order/discounts.html", data, enScope)
		if err != nil {
			t.Fatalf("discounts en-US render failed: %v", err)
		}
		if strings.Contains(out, "<script>alert(1)</script>") || !strings.Contains(out, longEscaped) {
			t.Fatalf("discounts failed to escape long rule name")
		}
		for _, bareKey := range []string{"discTitle", "discName", "discDel", "discEdit"} {
			if strings.Contains(out, bareKey) {
				t.Fatalf("discounts en-US leaked bare key %q", bareKey)
			}
		}
	})

	t.Run("ai_overview_en_stat_grid", func(t *testing.T) {
		data := reviewBaseData("en-US")
		data["Usage"] = map[string]any{
			"Sessions": 12, "Events": 345, "Tokens": int64(67890), "CachedCalls": 5,
			"HitRateReady": false, "HitRatePct": 0.0, "CompactCostPct": 0.0,
		}
		data["Filter"] = map[string]any{"From": "2026-01-01", "To": "2026-01-31"}
		data["Trend"] = map[string]any{"From": "2026-01-01", "To": "2026-01-31", "Peak": int64(0), "Series": []map[string]any{}}
		out, err := render(t, set, "admin/ai/overview.html", data, enScope)
		if err != nil {
			t.Fatalf("ai overview en-US render failed: %v", err)
		}
		for _, bareKey := range []string{"aiOverviewTitle", "aiStatSessions", "aiStatEvents", "aiStatTokens"} {
			if strings.Contains(out, bareKey) {
				t.Fatalf("ai overview en-US leaked bare key %q", bareKey)
			}
		}
		if !strings.Contains(out, "stat-grid") {
			t.Fatalf("ai overview missing stat-grid markup")
		}
	})
}

// TestMigrationReviewRenderFixtures 仅在 GOWP_REVIEW_DUMP_DIR 非空时导出真实生产 Jet 渲染结果，
// 供 internal/templates/static/js/ui/migration-review-browser.test.cjs 进行真实浏览器验收。
func TestMigrationReviewRenderFixtures(t *testing.T) {
	dumpDir := os.Getenv("GOWP_REVIEW_DUMP_DIR")
	if dumpDir == "" {
		t.Skip("GOWP_REVIEW_DUMP_DIR 未设置，仅由浏览器复验用例触发")
	}
	if err := os.MkdirAll(dumpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	useResourceRoutes(t)
	set := reviewSet(t)
	zhScope := groupDRenderScopeFor("zh-CN")
	writeFixture := func(name, tpl string, data map[string]any) {
		t.Helper()
		out, err := render(t, set, tpl, data, zhScope)
		if err != nil {
			t.Fatalf("render %s (%s) failed: %v", name, tpl, err)
		}
		if err := os.WriteFile(filepath.Join(dumpDir, name), []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. discounts.html（Action 协议）
	discData := reviewBaseData("zh-CN")
	discData["SelectedProject"] = "p1"
	discData["Projects"] = []map[string]any{{"ID": "p1", "Name": "主站点"}}
	discData["CondLabels"] = map[string]any{}
	discData["ActLabels"] = map[string]any{}
	discData["Rules"] = []map[string]any{
		{
			"ID": "rule-101", "Name": "满百减十活动", "Priority": 10,
			"StartsAt": "2026-01-01", "EndsAt": "2026-12-31",
			"Stackable": true, "StopFurther": false, "Status": 1,
			"Conditions": []map[string]any{}, "Actions": []map[string]any{},
		},
	}
	discData["canAccess"] = func(string, ...string) bool { return true }
	discData["resource"] = func(u, m string) *pageview.Resource {
		return &pageview.Resource{URL: u, Title: "折扣规则"}
	}
	writeFixture("discounts.html", "admin/order/discounts.html", discData)

	// 2. abandoned_carts.html（Fragment 协议：允许 & 无权限）
	makeCartData := func(allowCoupon, allowEmail bool) map[string]any {
		d := reviewBaseData("zh-CN")
		d["SelectedProject"] = "p1"
		d["Projects"] = []map[string]any{{"ID": "p1", "Name": "主站点"}}
		d["Status"] = ""
		d["Stats"] = map[string]any{"active": 1, "abandoned": 2, "completed": 3}
		d["Settings"] = map[string]any{
			"TrackingEnabled": true, "AbandonAfterMinutes": 60,
			"RecoveryEnabled": true, "RecoveryCouponEnabled": true,
			"RecoveryEmailEnabled": true, "RecoveryCouponType": "fixed",
			"RecoveryCouponAmount": 1000, "RecoveryCouponExpireDays": 7,
			"RecoverySteps": []map[string]any{{"Key": "reminder", "Minutes": 0, "TemplateKey": "cart_recover", "Enabled": true}, {"Key": "followup", "Minutes": 1440, "TemplateKey": "cart_recover", "Enabled": true}, {"Key": "final", "Minutes": 4320, "TemplateKey": "cart_recover", "Enabled": true}},
		}
		d["TemplateOptions"] = []map[string]any{{"Key": "cart_recover", "Label": "挽回模板"}}
		d["Pagination"] = nil
		d["Rows"] = []map[string]any{
			{
				"ID": "snap-42", "VisitorKey": "vk-abc", "Email": "buyer@example.com",
				"Status": "abandoned", "LineCount": 2, "ItemCount": 3,
				"Total": int64(19900), "Currency": "CNY", "LastActiveAt": nil,
				"RecoveryCouponCode": "", "RecoveryEmailSentAt": nil,
				"CanCreateCoupon": true, "CanSendEmail": true, "EmailRecoveryEnabled": true,
			},
		}
		d["canAccess"] = func(path string, method ...string) bool {
			if path == "/admin/cart/abandoned/coupon" {
				return allowCoupon
			}
			if path == "/admin/cart/abandoned/email" {
				return allowEmail
			}
			return true
		}
		d["resource"] = func(u, m string) *pageview.Resource {
			if u == "/admin/cart/abandoned/coupon" && !allowCoupon {
				return nil
			}
			if u == "/admin/cart/abandoned/email" && !allowEmail {
				return nil
			}
			return &pageview.Resource{URL: u, Title: "弃购挽回"}
		}
		return d
	}
	writeFixture("abandoned_carts_allow.html", "admin/cart/abandoned_carts.html", makeCartData(true, true))
	writeFixture("abandoned_carts_deny.html", "admin/cart/abandoned_carts.html", makeCartData(false, false))

	// 3. menus.html（F03/F04 截图与视口）
	menusData := reviewBaseData("zh-CN")
	menusData["Rows"] = []map[string]any{
		{
			"ID": "m1", "ParentID": "0", "Title": "内容管理", "Path": "/admin/pages",
			"Remark": "站点结构", "Icon": "folder", "Type": 1, "Status": 1,
			"SortOrder": 1, "Indent": "", "Method": "GET",
			"Depth": 0, "HasChildren": true, "Hidden": false, "Expanded": true, "Matched": false,
		},
		{
			"ID": "m2", "ParentID": "m1", "Title": "页面管理", "Path": "/admin/pages/list",
			"Remark": "", "Icon": "", "Type": 2, "Status": 1,
			"SortOrder": 2, "Indent": "", "Method": "GET",
			"Depth": 1, "HasChildren": false, "Hidden": false, "Expanded": false, "Matched": false,
		},
	}
	menusData["Parents"] = []map[string]any{}
	menusData["canAccess"] = func(string, ...string) bool { return true }
	menusData["resource"] = func(u, m string) *pageview.Resource {
		return &pageview.Resource{URL: u, Title: "资源"}
	}
	writeFixture("menus.html", "admin/system/menus.html", menusData)

	// 4. ai/overview.html（F03/F04 截图与视口）
	aiData := reviewBaseData("zh-CN")
	aiData["Usage"] = map[string]any{
		"Sessions": 18, "Events": 420, "Tokens": int64(98765), "CachedCalls": 12,
		"HitRateReady": true, "HitRatePct": 92.5, "CompactCostPct": 1.4,
	}
	aiData["Filter"] = map[string]any{"From": "2026-01-01", "To": "2026-01-31"}
	aiData["Trend"] = map[string]any{"From": "2026-01-01", "To": "2026-01-31", "Peak": int64(0), "Series": []map[string]any{}}
	writeFixture("ai_overview.html", "admin/ai/overview.html", aiData)

	// 5. ai/components/provider_create.html（F02 双页签与输入法）
	provData := reviewBaseData("zh-CN")
	provData["Presets"] = []map[string]any{{"Key": "openai", "DisplayName": "OpenAI"}}
	provData["ProtocolOptions"] = []map[string]any{{"Value": "openai", "Label": "OpenAI 协议"}}
	provData["canAccess"] = func(string, ...string) bool { return true }
	writeFixture("provider_create.html", "admin/ai/components/provider_create.html", provData)

	// 6. inventory/drawers/inventory_stock_sku_new.html（F02 Esc 焦点回到触发按钮）
	skuData := reviewBaseData("zh-CN")
	skuData["SelectedProject"] = "p1"
	skuData["Warehouses"] = []map[string]any{{"ID": "w1", "Name": "苏州仓", "Code": "SZ"}}
	skuData["StatusOptions"] = []map[string]any{{"Value": "active"}, {"Value": "disabled"}}
	skuData["canAccess"] = func(string, ...string) bool { return true }
	writeFixture("sku_new_drawer.html", "admin/inventory/drawers/inventory_stock_sku_new.html", skuData)
}
