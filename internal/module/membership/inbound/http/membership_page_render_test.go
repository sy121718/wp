package membershiphttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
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
			if m == "POST" && (u == "/api/membership/tier/delete" || u == "/api/membership/assign/unlock") {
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
	engine.Group("").Fragment().GET("/admin/membership/drawer", func(c *web.Ctx) (web.Result, error) {
		return c.Fragment(tpl, data), nil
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
		"Tiers": []*membershipdto.TierResp{
			{ID: 1, Name: "普通会员", SortOrder: 0, ThresholdAmount: 0, IsDefault: true},
			{ID: 2, CanDelete: true, Name: "白银会员", SortOrder: 1, ThresholdAmount: 100000, AutoUpgrade: true, RuleMode: "all", DowngradePolicy: "immediate",
				FreeShipping: true, HasDiscount: true, DiscountPercent: 5, HasEntitlement: true},
		},
		"HasTiers":              true,
		"KindFreeShippingValue": "free_shipping", "KindDiscountValue": "discount",
		"ListQuery": "",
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
		"Tiers": []*membershipdto.TierResp{
			{ID: 3, Name: "黄金会员", SortOrder: 2, ThresholdAmount: 100005, AutoUpgrade: true, RuleMode: "all", DowngradePolicy: "immediate",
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
		"Tier": &membershipdto.TierResp{
			ID: 2, Name: "白银会员", SortOrder: 1, ThresholdAmount: 100000, AutoUpgrade: true, RuleMode: "all", DowngradePolicy: "immediate",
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
		"Tier":   &membershipdto.TierResp{ID: 1, Name: "普通会员", ThresholdAmount: 0, IsDefault: true},
	}))
	if !strings.Contains(body, `name="discountPercent"`) || strings.Contains(body, `name="discountPercent" min="1" max="100" step="1" inputmode="numeric"
                   value="0"`) {
		t.Errorf("没有折扣权益时应留空回填（不能是 0）")
	}
}

func TestMembershipTiersPageEmpty(t *testing.T) {
	empty := renderMembershipPage(t, "admin/membership/membership.html", tiersPageFixture(map[string]any{
		"Tiers": []*membershipdto.TierResp{}, "HasTiers": false,
	}))
	if !strings.Contains(empty, "这个工程还没有等级") {
		t.Errorf("空态文案缺失")
	}

	if strings.Contains(empty, "/api/membership/tier/delete") {
		t.Errorf("没有等级（或没有删除权限）时不该渲染删除表单")
	}

}

func membershipAssignTestTime() utils.JSONTime {
	return utils.JSONTime(time.Date(2026, 9, 26, 10, 0, 0, 0, time.Local))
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
		{membershipenums.Err(membershipenums.ErrRecalcUnavailable), http.StatusInternalServerError},
		{membershipenums.Err(membershipenums.ErrInvalidParam), http.StatusBadRequest},
	}
	for _, tc := range cases {
		fact, ok := facing.FactOf(tc.err)
		if !ok || !fact.Business {
			t.Fatalf("%v 未被判成业务错误", tc.err)
		}
		if got := web.ErrorStatus(tc.err); got != tc.want {
			t.Errorf("%v → %d，期望 %d", tc.err, got, tc.want)
		}
	}
}

// 归属页三处连环问题的回归：来源下拉的选项不该把「全部」显示成「手工指定」、
// 不该出现两个「自动重算」，行上的「解除锁定」也不能消失 —— 三者同源于
// handler 没把 SourceManual 交给模板（空串让 manual 判据恒真）。

// 手工指定与筛选都不再要求运营知道内部 userId：可见控件是搜索框，id 走隐藏域。

// 归属行首列显示可读客户名/邮箱，取不到时回落 userId。
