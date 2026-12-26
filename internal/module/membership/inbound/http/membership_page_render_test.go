package membershiphttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func membershipRenderData(lang string) map[string]any {
	return map[string]any{
		"lang": lang, "t": templates.TranslateFunc(lang),
		"langs": templates.LanguageOptions(lang), "lang_redirect": "/admin/membership",
		"csrf_token": "test-token",
		"canAccess": func(path string, method ...string) bool {
			m := "GET"
			if len(method) > 0 && method[0] != "" {
				m = method[0]
			}
			switch m + " " + path {
			case "POST /api/membership/tier/create", "POST /api/membership/tier/update",
				"POST /api/membership/tier/delete", "POST /api/membership/assign/set",
				"POST /api/membership/assign/unlock",
				"GET /admin/membership/tiers/new", "GET /admin/membership/tiers/edit":
				return true
			}
			return false
		},
		"resource": func(u, m string) *pageview.Resource {
			if m == "GET" && (strings.HasPrefix(u, "/admin/membership/tiers/new") || strings.HasPrefix(u, "/admin/membership/tiers/edit")) {
				return &pageview.Resource{URL: u, Title: u}
			}
			if m == "POST" && u == "/api/membership/tier/delete" {
				return &pageview.Resource{URL: u, Title: u}
			}
			return nil
		},
		"NavGroups": []any{}, "SidebarPinned": false, "HasSubnav": false,
	}
}

func renderMembershipPage(t *testing.T, tpl string, over map[string]any) string {
	t.Helper()
	data := membershipRenderData("zh-CN")
	for k, v := range over {
		data[k] = v
	}
	engine := web.New(nil)

	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	// 生产在基础层挂请求取词作用域：模板的 t 来自执行期 VarMap（T7 后统一为 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.GET("/admin/membership", func(c *web.Ctx) {
		c.HTML(http.StatusOK, tpl, data)
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/membership?lang="+data["lang"].(string), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()

	if !strings.Contains(body, "</html>") {
		t.Fatalf("响应不是完整页面（缺 </html>），长度 %d", len(body))
	}
	return body
}

// renderMembershipFragment 渲染右抽屉片段：抽屉没有整页壳，不能用整页断言。
func renderMembershipFragment(t *testing.T, tpl string, over map[string]any) string {
	t.Helper()
	data := membershipRenderData("zh-CN")
	for k, v := range over {
		data[k] = v
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
		for _, err := range c.Errors() {
			t.Fatalf("抽屉渲染产生错误: %v", err)
		}
	})
	// 抽屉是片段协议：路由必须显式声明 Fragment()，否则框架按 JSON 空响应处理（204）。
	engine.Group("").Fragment().GET("/admin/membership/drawer", func(c *web.Ctx) {
		pageview.RenderFragment(c, tpl, data)
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/membership/drawer", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("抽屉片段渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "</html>") {
		t.Fatalf("抽屉片段不该带整页壳，长度 %d", len(body))
	}
	if !strings.Contains(body, "data-drawer-fragment") {
		t.Fatalf("抽屉片段缺少 data-drawer-fragment 根，长度 %d", len(body))
	}
	return body
}

func tiersPageFixture(over map[string]any) map[string]any {
	data := map[string]any{
		"title": "mbrTtl", "menu": "membership",
		"Projects":        []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}},
		"SelectedProject": "p-1",
		"Tiers": []membershipdto.MembershipTierRow{
			{ID: 1, Name: "普通会员", SortOrder: 0, ThresholdAmount: 0, IsDefault: true},
			{ID: 2, CanDelete: true, Name: "白银会员", SortOrder: 1, ThresholdAmount: 100000,
				FreeShipping: true, HasDiscount: true, DiscountPercent: 5, HasEntitlement: true},
		},
		"HasTiers":              true,
		"KindFreeShippingValue": "free_shipping", "KindDiscountValue": "discount",
		"ListQuery": "", "LoadErr": facing.Fact{}, "LoadFailed": false,
	}
	for k, v := range over {
		data[k] = v
	}
	return data
}

func tierEditFixture(over map[string]any) map[string]any {
	data := map[string]any{
		"title": "mbrTtl", "menu": "membership",
		"SelectedProject": "p-1",
		// 新建时 Tier 为 nil：抽屉靠 isEdit 判分支，但键必须存在（模板读 map 缺键即渲染失败）。
		"Tier": nil, "IsEdit": false,
	}
	for k, v := range over {
		data[k] = v
	}
	return data
}

func TestMembershipTiersPageRenders(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(nil))
	for _, want := range []string{
		"会员等级与权益", "普通会员", "白银会员",

		"1000.00",

		"默认等级",

		"免运费", "5%",

		`data-drawer-src="/admin/membership/tiers/new?drawer=1&amp;project=p-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("渲染结果缺少 %q", want)
		}
	}
}

func TestMembershipTiersPageConvertsCentsInTemplate(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(map[string]any{
		"Tiers": []membershipdto.MembershipTierRow{
			{ID: 3, Name: "黄金会员", SortOrder: 2, ThresholdAmount: 100005,
				HasDiscount: true, DiscountPercent: 20, HasEntitlement: true},
		},
	}))
	if !strings.Contains(body, "1000.05") {
		t.Errorf("门槛应按分 → 元换算成 1000.05")
	}
	if strings.Contains(body, "100005") {
		t.Errorf("原始分数值不该出现在页面上（说明换算被漏掉了）")
	}
}

func TestMembershipTiersPageEditRegionRenders(t *testing.T) {
	body := renderMembershipFragment(t, "admin/membership/drawers/membership_tier_form.html", tierEditFixture(map[string]any{
		"IsEdit": true,
		"Tier": &membershipdto.MembershipTierEdit{
			ID: 2, Name: "白银会员", SortOrder: 1, ThresholdAmount: 100000,
			Remark: "满千升级", FreeShipping: true, HasDiscount: true, DiscountPercent: 5,
		},
	}))
	for _, want := range []string{
		"白银会员", "满千升级",

		`name="thresholdYuan"`, `value="1000.00"`,

		`name="discountPercent"`, `value="5"`,

		"设为默认等级",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("编辑区缺少 %q", want)
		}
	}
}

func TestMembershipTiersPageEditLeavesDiscountEmptyWithoutEntitlement(t *testing.T) {
	body := renderMembershipFragment(t, "admin/membership/drawers/membership_tier_form.html", tierEditFixture(map[string]any{
		"IsEdit": true,
		"Tier":   &membershipdto.MembershipTierEdit{ID: 1, Name: "普通会员", ThresholdAmount: 0, IsDefault: true},
	}))
	if !strings.Contains(body, `name="discountPercent"`) || strings.Contains(body, `name="discountPercent" min="1" max="100" step="1" inputmode="numeric"
                   value="0"`) {
		t.Errorf("没有折扣权益时应留空回填（不能是 0）")
	}
}

func TestMembershipTiersPageEmptyAndLoadFailed(t *testing.T) {
	empty := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(map[string]any{
		"Tiers": []membershipdto.MembershipTierRow{}, "HasTiers": false,
	}))
	if !strings.Contains(empty, "这个工程还没有等级") {
		t.Errorf("空态文案缺失")
	}

	if strings.Contains(empty, "/api/membership/tier/delete") {
		t.Errorf("没有等级（或没有删除权限）时不该渲染删除表单")
	}

	fallback := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(map[string]any{
		"Projects": []projectcontract.ProjectResp{}, "SelectedProject": "",
		"Tiers": []membershipdto.MembershipTierRow{}, "HasTiers": false,
		"LoadFailed": true, "LoadErr": facing.Fact{Key: "ErrProjMissing", Fallback: "工程列表没读出来"},
	}))
	if !strings.Contains(fallback, "工程列表没读出来") {
		t.Errorf("降级分支的提示缺失")
	}
}

func assignmentsPageFixture(over map[string]any) map[string]any {
	data := map[string]any{
		"title": "mbrAsnTitle", "menu": "membership-assignments",
		"Projects":        []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}},
		"SelectedProject": "p-1",
		"TierOptions": []map[string]any{
			{"Value": int64(1), "Label": "普通会员", "Selected": false},
			{"Value": int64(2), "Label": "白银会员", "Selected": true},
		},
		"SourceOptions": []map[string]any{
			{"Value": "", "Selected": true},
			{"Value": membershipmodel.SourceAuto, "Selected": false},
			{"Value": membershipmodel.SourceManual, "Selected": false},
		},
		"FilterTier": int64(0), "FilterTiers": []int64{}, "FilterSource": "", "FilterUser": uint64(0),
		"Rows": []membershipdto.MembershipAssignRow{
			{ID: 9, UserID: 1024, TierID: 2, TierName: "白银会员",
				Source: membershipmodel.SourceManual, AssignedAt: membershipAssignTestTime()},
		},
		"Total":     int64(1),
		"ListQuery": "", "LoadErr": facing.Fact{}, "LoadFailed": false, "RecalcAvailable": false,

		"Pagination": pagination.Page{},

		"SourceManual": membershipmodel.SourceManual,
		"SourceAuto":   membershipmodel.SourceAuto,
	}
	for k, v := range over {
		data[k] = v
	}
	return data
}

func membershipAssignTestTime() utils.JSONTime {
	return utils.JSONTime(time.Date(2026, 9, 26, 10, 0, 0, 0, time.Local))
}

func TestMembershipAssignmentsPageRenders(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(nil))
	for _, want := range []string{
		"会员归属", "1024", "白银会员", "手工指定",

		"2026-09-26 10:00",
		"解除锁定",

		"自动升级尚未启用",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("渲染结果缺少 %q", want)
		}
	}

	if strings.Contains(body, `>manual<`) {
		t.Errorf("来源列渲染的是原始枚举值，说明少了按枚举值取词那一层")
	}
}

func TestMembershipAssignmentsEmptyRenders(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(map[string]any{
		"Rows": []membershipdto.MembershipAssignRow{}, "Total": int64(0),
	}))
	if !strings.Contains(body, "还没有会员归属") {
		t.Errorf("空态文案缺失")
	}
}

func TestMembershipAssignSetSelectHasNoAllOption(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(nil))
	start := strings.Index(body, `id="ma-tier"`)
	if start < 0 {
		t.Fatalf("手工指定表单的等级下拉不见了")
	}
	end := strings.Index(body[start:], "</select>")
	if end < 0 {
		t.Fatalf("等级下拉没有收尾标签")
	}
	seg := body[start : start+end]
	if strings.Contains(seg, `value=""`) || strings.Contains(seg, `value="0"`) {
		t.Errorf("手工指定表单不该有「全部」这类空值 / 0 值选项：%s", seg)
	}
	if !strings.Contains(seg, `value="2"`) {
		t.Errorf("真实等级没进选项：%s", seg)
	}
}

func TestMembershipTierRowOfKeepsFacts(t *testing.T) {
	row := membershipTierRowOf(&membershipdto.TierResp{
		ID: 7, Name: "黄金会员", ThresholdAmount: 100005,
		Entitlements: []membershipdto.EntitlementResp{
			{Kind: membershipenums.KindDiscount, ValueInt: 20},
			{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
		},
	})
	if row.ThresholdAmount != 100005 {
		t.Errorf("门槛应保持分（100005），实际 %d", row.ThresholdAmount)
	}
	if !row.FreeShipping || !row.HasDiscount || row.DiscountPercent != 20 {
		t.Errorf("权益视图 = %+v", row)
	}
	if !row.HasEntitlement {
		t.Errorf("有权益时 HasEntitlement 应为真")
	}
}

func TestMembershipTierRowOfNoEntitlement(t *testing.T) {
	row := membershipTierRowOf(&membershipdto.TierResp{ID: 1, Name: "普通会员"})
	if row.HasEntitlement || row.FreeShipping || row.HasDiscount || row.DiscountPercent != 0 {
		t.Errorf("无权益视图 = %+v", row)
	}
}

func TestMembershipSourceOptionsCarryAllValue(t *testing.T) {
	opts := membershipSourceOptions(membershipmodel.SourceManual)
	if len(opts) != 3 || opts[0].Value != "" {
		t.Fatalf("来源下拉 = %+v", opts)
	}
	if opts[0].Selected != false || opts[2].Selected != true {
		t.Fatalf("选中态应由服务端算好：%+v", opts)
	}

	typ := reflect.TypeOf(opts[0])
	if _, has := typ.FieldByName("Label"); has {
		t.Fatalf("来源选项类型上出现了 Label 字段（文案应归模板）：%+v", typ)
	}
}

func TestMembershipTierOptionsHaveNoAllOption(t *testing.T) {
	tiers := []*membershipdto.TierResp{{ID: 1, Name: "普通会员"}, {ID: 2, Name: "白银会员"}}
	opts := membershipTierOptions(tiers, []int64{2})
	if len(opts) != 2 {
		t.Fatalf("等级选项应只有真实等级，实际 %+v", opts)
	}
	for _, opt := range opts {
		if opt.Value == int64(0) {
			t.Errorf("不该出现 0 值选项：%+v", opt)
		}
	}
	if opts[1].Selected != true || opts[0].Selected != false {
		t.Errorf("选中态应由服务端算好：%+v", opts)
	}
}

type stubMembershipService struct {
	membershipcontract.MembershipService
}

func TestMembershipPageIgnoresForgedErrQuery(t *testing.T) {
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(membershipErrScene).GET("/admin/membership", NewHandle(&stubMembershipService{}, nil).MembershipPage)
	if err := engine.Group("/admin/membership").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/membership?err=%E4%BC%AA%E9%80%A0%E6%96%87%E6%A1%88", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("页面应正常渲染，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "伪造文案") {
		t.Fatalf("伪造的 ?err= 不应进入页面")
	}
}

func TestMembershipErrStatusMapsBusinessKeys(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{membershipenums.ErrDetail(membershipenums.ErrNotFound, "tier_id=3"), http.StatusNotFound},
		{membershipenums.ErrDetail(membershipenums.ErrTierNameTaken, "白银会员"), http.StatusConflict},
		{membershipenums.Err(membershipenums.ErrDefaultTierRequired), http.StatusConflict},
		{membershipenums.ErrDetail(membershipenums.ErrDefaultTierMissing, "p-1"), http.StatusBadRequest},
		{membershipenums.Err(membershipenums.ErrRecalcUnavailable), http.StatusServiceUnavailable},
		{membershipenums.Err(membershipenums.ErrInvalidParam), http.StatusBadRequest},
	}
	for _, tc := range cases {
		fact, ok := facing.FactOf(tc.err)
		if !ok || !fact.Business {
			t.Fatalf("%v 未被判成业务错误", tc.err)
		}
		if got := membershipErrStatus(fact); got != tc.want {
			t.Errorf("%v → %d，期望 %d", tc.err, got, tc.want)
		}
	}
}

// 归属页三处连环问题的回归：来源下拉的选项不该把「全部」显示成「手工指定」、
// 不该出现两个「自动重算」，行上的「解除锁定」也不能消失 —— 三者同源于
// handler 没把 SourceManual 交给模板（空串让 manual 判据恒真）。
func TestMembershipAssignmentsSourceFilterAndUnlock(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(nil))

	// 只看来源分段控件本身：行上的来源列也会出现「手工指定」，那是另一处。
	start := strings.Index(body, `name="source"`)
	if start < 0 {
		t.Fatal("来源筛选缺失")
	}
	segStart := strings.LastIndex(body[:start], `class="wb-seg"`)
	if segStart < 0 {
		t.Fatal("来源应使用行内分段控件 .wb-seg")
	}
	segEnd := strings.Index(body[segStart:], "</div>")
	if segEnd < 0 {
		t.Fatal("来源分段控件没有闭合")
	}
	options := body[segStart : segStart+segEnd]
	if strings.Count(options, "自动重算") != 1 {
		t.Errorf("来源分段控件应只有一个「自动重算」，实际 %d 个", strings.Count(options, "自动重算"))
	}
	if strings.Count(options, "手工指定") != 1 {
		t.Errorf("来源分段控件应只有一个「手工指定」，实际 %d 个", strings.Count(options, "手工指定"))
	}
	if !strings.Contains(options, "全部") {
		t.Error("来源分段控件缺「全部」选项")
	}
	if !strings.Contains(body, "解除锁定") {
		t.Error("手工指定的归属行必须能解除锁定（模板拿不到 SourceManual 时这个按钮会整片消失）")
	}
}

// 手工指定与筛选都不再要求运营知道内部 userId：可见控件是搜索框，id 走隐藏域。
func TestMembershipAssignmentsUsesCustomerPicker(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(nil))

	if strings.Count(body, "data-customer-pick") != 2 {
		t.Errorf("筛选与手工指定各要一个客户选择器，实际 %d 个", strings.Count(body, "data-customer-pick"))
	}
	if strings.Count(body, `inputmode="numeric"`) != 0 {
		t.Error("不该再让运营手填数字 id")
	}
	if !strings.Contains(body, `data-customer-search`) || !strings.Contains(body, `data-customer-value`) {
		t.Error("客户选择器缺搜索框或隐藏 id 域")
	}
	if !strings.Contains(body, `name="userId"`) {
		t.Error("隐藏域仍必须叫 userId：服务端契约不变")
	}
}

// 归属行首列显示可读客户名/邮箱，取不到时回落 userId。
func TestMembershipAssignmentRowShowsCustomerName(t *testing.T) {
	body := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(map[string]any{
		"Rows": []membershipdto.MembershipAssignRow{
			{ID: 9, UserID: 1024, TierID: 2, TierName: "白银会员",
				Source: membershipmodel.SourceManual, AssignedAt: membershipAssignTestTime(),
				CustomerName: "李雷", CustomerEmail: "lilei@example.com"},
		},
	}))
	for _, want := range []string{"李雷", "lilei@example.com", "#1024"} {
		if !strings.Contains(body, want) {
			t.Errorf("归属行缺少 %q", want)
		}
	}

	anonymous := renderMembershipPage(t, "admin/membership/membership_assignments.html", assignmentsPageFixture(map[string]any{
		"Rows": []membershipdto.MembershipAssignRow{
			{ID: 10, UserID: 2048, TierID: 2, TierName: "白银会员",
				Source: membershipmodel.SourceManual, AssignedAt: membershipAssignTestTime()},
		},
	}))
	if !strings.Contains(anonymous, "#2048") {
		t.Error("查不到客户姓名时应回落到 userId，而不是留空")
	}
}
