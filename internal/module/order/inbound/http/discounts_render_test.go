package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

var reDelForm = regexp.MustCompile(`(?s)<form[^>]*action="/admin/discounts/delete"[^>]*>.*?</form>`)

type orderErrLogRenderer struct {
	t        *testing.T
	delegate web.Renderer
}

func (r *orderErrLogRenderer) View(w http.ResponseWriter, req *http.Request, status int, name string, data any) error {
	err := r.delegate.View(w, req, status, name, data)
	if err != nil {
		r.t.Logf("VIEW ERR (%s): %v", name, err)
	}
	return err
}

func (r *orderErrLogRenderer) ViewDeclarations() (map[string]web.ViewBinding, error) {
	return r.delegate.(web.ViewCatalog).ViewDeclarations()
}

func (r *orderErrLogRenderer) CheckView(b web.ViewBinding) error {
	return r.delegate.(web.ViewCatalog).CheckView(b)
}

func renderDiscountsPage(t *testing.T, allow map[string]bool, data *orderdto.DiscountRulesPageResp) string {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, p, m string) bool { return allow[m+" "+p] },
		Resource: func(_ *web.Ctx, p, m string) *pageview.Resource {
			if !allow[m+" "+p] {
				return nil
			}
			return &pageview.Resource{URL: p, Title: p}
		},
		CSRFToken: func(_ *web.Ctx) string { return "tok-disc-123" },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	r := web.New(nil)
	text.InstallRenderScope()
	pageview.InstallOnRouter(r)
	r.SetRenderer(&orderErrLogRenderer{t: t, delegate: templates.NewJetHTMLRender("../../../../templates", true)})
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.Page().GET("/admin/discounts", func(c *web.Ctx) (any, error) {
		return data, nil
	}).Page("admin/order/discounts.html")
	if err := r.Group("/admin/discounts").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/discounts?project=p-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestDiscountsPageTimeRangePermissionsAndColumns(t *testing.T) {
	const (
		pDrawer = "GET /admin/discounts/drawer"
		pSave   = "POST /admin/discounts/save"
		pDel    = "POST /admin/discounts/delete"
	)

	rules := []*orderdto.DiscountRuleResp{
		{
			ID: "r-both", Name: "双端时间规则", Status: 1, Priority: 1, Stackable: true, StopFurther: true,
			StartsAt: "2026-12-01T09:30", EndsAt: "2026-12-31T23:59",
			Conditions: []orderdto.DiscountRuleConditionReq{
				{Kind: "min_subtotal", Values: []string{"10000"}, Amount: &orderdto.DiscountConditionAmount{Cents: 10000, Valid: true}},
				{Kind: "sku", Values: []string{"A1", "B2"}},
				{Kind: "custom_cond", Values: []string{"X"}},
			},
			Actions: []orderdto.DiscountRuleActionReq{
				{Kind: "fixed", Value: 500},
				{Kind: "percent", Value: 15},
				{Kind: "bogo", BuyQty: 2, GetQty: 1, GetPct: 100},
				{Kind: "custom_act"},
			},
		},
		{ID: "r-start", Name: "仅开始时间", Status: 0, Priority: 2, StartsAt: "2026-12-05T08:00"},
		{ID: "r-end", Name: "仅结束时间", Status: 0, Priority: 3, EndsAt: "2026-12-20T18:00"},
		{ID: "r-none", Name: "无时间限制", Status: 1, Priority: 4},
	}

	baseData := func(proj string, rs []*orderdto.DiscountRuleResp) *orderdto.DiscountRulesPageResp {
		return &orderdto.DiscountRulesPageResp{
			Projects:        []projectcontract.ProjectResp{{ID: "p-1", Name: "主站"}},
			SelectedProject: proj,
			Rules:           rs,
			CondLabels: map[string]orderdto.DiscountOptionResp{
				"min_subtotal": {LabelKey: "discMinSub", LabelFallback: "满额"},
				"sku":          {LabelKey: "discSku", LabelFallback: "指定 SKU"},
			},
			ActLabels: map[string]orderdto.DiscountOptionResp{
				"fixed":   {LabelKey: "discFixed", LabelFallback: "立减"},
				"percent": {LabelKey: "discPct", LabelFallback: "打折"},
				"bogo":    {LabelKey: "discBogo", LabelFallback: "买赠"},
			},
		}
	}

	cases := []struct {
		name     string
		allow    map[string]bool
		proj     string
		rules    []*orderdto.DiscountRuleResp
		wantCols int
		wantNew  bool
		wantEdit bool
		wantDel  bool
	}{
		{"只读有规则含双端时间", map[string]bool{pDrawer: true}, "p-1", rules, 7, false, false, false},
		{"仅保存", map[string]bool{pDrawer: true, pSave: true}, "p-1", rules, 8, true, true, false},
		{"仅删除", map[string]bool{pDrawer: true, pDel: true}, "p-1", rules, 8, false, false, true},
		{"全权限", map[string]bool{pDrawer: true, pSave: true, pDel: true}, "p-1", rules, 8, true, true, true},
		{"空工程无新建按钮", map[string]bool{pDrawer: true, pSave: true, pDel: true}, "", nil, 8, false, false, false},
		{"空列表只读", map[string]bool{pDrawer: true}, "p-1", nil, 7, false, false, false},
		{"空列表全权限", map[string]bool{pDrawer: true, pSave: true, pDel: true}, "p-1", nil, 8, true, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html := renderDiscountsPage(t, tc.allow, baseData(tc.proj, tc.rules))
			thCount := len(reTH.FindAllString(html, -1))
			if thCount != tc.wantCols {
				t.Errorf("表头列数 = %d, 期望 %d", thCount, tc.wantCols)
			}
			tbody := reTBODY.FindStringSubmatch(html)
			if len(tbody) < 2 {
				t.Fatalf("未找到 tbody")
			}
			if len(tc.rules) == 0 {
				m := reColspan.FindStringSubmatch(tbody[1])
				if len(m) < 2 {
					t.Fatalf("空态行缺少 colspan")
				}
				got, _ := strconv.Atoi(m[1])
				if got != tc.wantCols {
					t.Errorf("空态 colspan = %d, 期望 %d", got, tc.wantCols)
				}
			} else {
				rows := reTR.FindAllStringSubmatch(tbody[1], -1)
				if len(rows) != len(tc.rules) {
					t.Fatalf("数据行数 = %d, 期望 %d", len(rows), len(tc.rules))
				}
				for i, row := range rows {
					if tdCount := len(reTD.FindAllString(row[1], -1)); tdCount != tc.wantCols {
						t.Errorf("第 %d 行列数 = %d, 期望 %d", i, tdCount, tc.wantCols)
					}
				}
				for _, want := range []string{
					"2026-12-01 09:30", "2026-12-31 23:59",
					"2026-12-05 08:00 ~ …", "… ~ 2026-12-20 18:00", ">—<",
					"全场通用", "A1, B2", "custom_cond", "2→1（100%）", "custom_act",
					"终止后续",
				} {
					if !strings.Contains(html, want) {
						t.Errorf("页面缺少预期内容 %q", want)
					}
				}
			}
			if got := strings.Contains(html, "/admin/discounts/drawer?project="+tc.proj+"&amp;id="); got != tc.wantEdit {
				t.Errorf("编辑抽屉入口存在=%v, 期望 %v", got, tc.wantEdit)
			}
			if got := strings.Contains(html, `action="/admin/discounts/delete"`); got != tc.wantDel {
				t.Errorf("删除表单存在=%v, 期望 %v", got, tc.wantDel)
			}
			if got := strings.Contains(html, `>新建规则</span>`); got != tc.wantNew {
				t.Errorf("新建按钮存在=%v, 期望 %v; html snippet=%s", got, tc.wantNew, html[max(0, strings.Index(html, "list-actions")):min(len(html), max(0, strings.Index(html, "list-actions"))+400)])
			}
			if tc.wantDel {
				forms := reDelForm.FindAllString(html, -1)
				if len(forms) != len(tc.rules) {
					t.Errorf("删除表单数 = %d, 期望 %d", len(forms), len(tc.rules))
				}
				for i, f := range forms {
					if n := strings.Count(f, `name="csrf_token" value="tok-disc-123"`); n != 1 {
						t.Errorf("第 %d 个删除表单 csrf_token 数 = %d, 期望 1", i, n)
					}
				}
			}
		})
	}
}

func TestDiscountsPageConditionAmounts(t *testing.T) {
	for _, kind := range []string{"min_subtotal", "min_spent"} {
		for _, tc := range []struct {
			raw   string
			cents int64
			valid bool
			want  string
		}{
			{"0", 0, true, "¥0.00"}, {"1", 1, true, "¥0.01"}, {"1999", 1999, true, "¥19.99"},
			{"9007199254740993", 9007199254740993, true, "¥90071992547409.93"},
			{"abc", 0, false, "参数不合法"}, {"", 0, false, "参数不合法"}, {"9223372036854775808", 0, false, "参数不合法"},
		} {
			t.Run(kind+"/"+tc.raw, func(t *testing.T) {
				c := orderdto.DiscountRuleConditionReq{Kind: kind, Amount: &orderdto.DiscountConditionAmount{Cents: tc.cents, Valid: tc.valid}}
				if tc.raw != "" {
					c.Values = []string{tc.raw}
				}
				html := renderDiscountsPage(t, nil, &orderdto.DiscountRulesPageResp{
					Projects:        []projectcontract.ProjectResp{{ID: "p-1"}},
					SelectedProject: "p-1",
					Rules:           []*orderdto.DiscountRuleResp{{Conditions: []orderdto.DiscountRuleConditionReq{c}}},
				})
				if !strings.Contains(html, tc.want) || (!tc.valid && strings.Contains(html, "¥0.00")) {
					t.Errorf("条件金额 %q 应显示 %q", tc.raw, tc.want)
				}
			})
		}
	}
}
