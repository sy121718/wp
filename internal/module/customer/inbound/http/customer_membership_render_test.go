package customerhttp

import (
	"context"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipenums "go_wp/internal/module/membership/enums"
	"go_wp/pkg/i18n"
)

type stubCustomerMembership struct {
	res *membershipcontract.Membership
	err error
}

func (s *stubCustomerMembership) Resolve(context.Context, string, uint64) (*membershipcontract.Membership, error) {
	return s.res, s.err
}

var _ membershipcontract.Reader = (*stubCustomerMembership)(nil)

func detailBodyWithMembership(t *testing.T, reader membershipcontract.Reader) (int, string) {
	t.Helper()
	h := NewCustomerHandle(CustomerDeps{
		Users:      &fakeCustomerAdmin{detail: customerSample()},
		Projects:   fakeProjects{items: detailProjects()},
		Membership: reader,
		Orders:     customerTestOrders{CustomerOrderSummaryReader: fakeOrderSummaryReader{res: detailSummary()}},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/detail?id=42", nil))
	return rec.Code, rec.Body.String()
}

func TestCustomerDetailShowsMembershipTier(t *testing.T) {
	code, body := detailBodyWithMembership(t, &stubCustomerMembership{res: &membershipcontract.Membership{
		UserID: 42, ProjectID: "p1", TierID: 3, TierName: "黄金会员",
		FreeShipping: true, DiscountPercent: 20,
	}})

	if code != http.StatusOK {
		t.Fatalf("客户详情页返回 %d", code)
	}
	if !strings.Contains(body, "</html>") {
		t.Fatalf("响应不完整（缺 </html>）—— 模板渲染在中间某处中断了")
	}
	for _, want := range []string{"会员等级", "黄金会员", "免运费", "20%"} {
		if !strings.Contains(body, want) {
			t.Errorf("详情页缺少 %q", want)
		}
	}
}

func TestCustomerDetailShowsDefaultTierBadge(t *testing.T) {
	_, body := detailBodyWithMembership(t, &stubCustomerMembership{res: &membershipcontract.Membership{
		UserID: 42, ProjectID: "p1", TierID: 1, TierName: "普通会员", IsDefaultTier: true,
	}})

	if !strings.Contains(body, "普通会员") {
		t.Fatalf("缺少等级名")
	}
	if !strings.Contains(body, "默认等级") {
		t.Fatalf("默认等级应显示默认徽章；实际：%s", body)
	}
}

func TestCustomerDetailMembershipUnavailableIsVisible(t *testing.T) {
	code, body := detailBodyWithMembership(t, nil)

	if code != http.StatusOK {
		t.Fatalf("端口未接入时返回 %d（会员是只读展示，不该把整页打红）", code)
	}
	if !strings.Contains(body, "</html>") {
		t.Fatal("响应不完整（缺 </html>）")
	}
	if !strings.Contains(body, "会员模块尚未接入") {
		t.Fatalf("端口未接入应给可见文案；实际：%s", body)
	}
}

func TestCustomerDetailMembershipFailureShowsDeclaredText(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		membershipenums.ErrDefaultTierMissing: {"zh-CN": "该工程还没有默认等级，请先建一个（错误里带的工程 id 用于定位）"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	code, body := detailBodyWithMembership(t,
		&stubCustomerMembership{err: membershipenums.Err(membershipenums.ErrDefaultTierMissing)})

	if code != http.StatusOK {
		t.Fatalf("解析失败时返回 %d", code)
	}
	if !strings.Contains(body, "该工程还没有默认等级") {
		t.Fatalf("应显示错误声明处的兜底文案；实际：%s", body)
	}
	if strings.Contains(body, "membership_tiers") {
		t.Fatalf("内部错误原文泄漏到页面上：%s", body)
	}
}

func TestCustomerDetailMembershipWithoutProjectIsVisible(t *testing.T) {

	h := NewCustomerHandle(CustomerDeps{
		Users:      &fakeCustomerAdmin{detail: customerSample()},
		Projects:   fakeProjects{},
		Membership: &stubCustomerMembership{res: &membershipcontract.Membership{TierName: "黄金会员"}},
		Orders:     customerTestOrders{CustomerOrderSummaryReader: fakeOrderSummaryReader{}},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/detail?id=42", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("返回 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "还没有站点工程") {
		t.Fatalf("无工程时应说明原因；实际：%s", rec.Body.String())
	}
}

type stubCustomerMembershipTiers struct {
	membershipcontract.TierAdminPort
}

func (stubCustomerMembershipTiers) ListTiers(context.Context, *membershipcontract.ListTiersReq) ([]*membershipcontract.TierResp, error) {
	return []*membershipcontract.TierResp{{ID: 1, Name: "普通会员"}, {ID: 3, Name: "黄金会员"}}, nil
}

func TestCustomerMembershipDrawerRequiresAllPermissions(t *testing.T) {
	required := [][2]string{{"/api/membership/assign/set", http.MethodPost}, {"/api/customer/list", http.MethodGet}, {"/api/membership/tier/list", http.MethodGet}}
	for _, tc := range []struct {
		name   string
		allow  []int
		status int
	}{
		{"仅客户读取", []int{1}, http.StatusForbidden},
		{"仅会员写入", []int{0}, http.StatusForbidden},
		{"缺少等级读取", []int{0, 1}, http.StatusForbidden},
		{"缺少客户读取", []int{0, 2}, http.StatusForbidden},
		{"全部权限", []int{0, 1, 2}, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enforcer, err := casbin.NewMemoryEnforcerForTest()
			if err != nil {
				t.Fatal(err)
			}
			restore := casbin.InstallEnforcerForTest(enforcer)
			defer restore()
			for _, i := range tc.allow {
				if _, err := enforcer.AddPolicy("42", required[i][0], required[i][1], "testPermission"); err != nil {
					t.Fatal(err)
				}
			}
			at := time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC)
			h := NewCustomerHandle(CustomerDeps{
				Users:           &fakeCustomerAdmin{detail: customerSample()},
				Projects:        fakeProjects{items: detailProjects()},
				MembershipTiers: stubCustomerMembershipTiers{},
				Membership:      &stubCustomerMembership{res: &membershipcontract.Membership{UserID: 42, ProjectID: "p1", TierID: 3, TierName: "黄金会员", Source: "manual", ExpiresAt: utils.NewJSONTimePtr(&at)}},
			})
			engine := web.New(nil)
			pageview.InstallOnRouter(engine)
			engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
			engine.Use(func(c *web.Ctx) { c.Set("user_id", int64(42)); text.AttachScope(c); c.Next() })
			setupCustomerPages(engine.Group("/admin"), h)
			if err := engine.Group("/admin/customers/membership").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/membership/edit?project=p1&id=42", nil))
			if rec.Code != tc.status {
				t.Fatalf("HTTP=%d，期望=%d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if tc.status == http.StatusOK {
				for _, want := range []string{`action="/api/membership/assign/set"`, `name="userId" value="42"`, `name="tierId"`, `name="expiresAt"`, `step="1"`, siteDateTimeInput(at), "黄金会员"} {
					if !strings.Contains(rec.Body.String(), want) {
						t.Errorf("抽屉缺少%q: %s", want, rec.Body.String())
					}
				}
				for _, bad := range []string{"<template", "<html", "<body"} {
					if strings.Contains(rec.Body.String(), bad) {
						t.Errorf("远程抽屉残留受限根%q", bad)
					}
				}
			} else if strings.Contains(rec.Body.String(), `name="tierId"`) {
				t.Fatal("拒绝响应泄漏编辑表单")
			}
		})
	}
}

func siteDateTimeInput(at time.Time) string {
	return at.In(sitetz.Location()).Format("2006-01-02T15:04:05")
}

func TestCustomerMembershipActionsRespectReadAndWritePermissions(t *testing.T) {
	data := customerDetailPageData(customerListPath, customerSample(), detailProjects(), "p1", detailSummary(), false, false, facing.Msg{})
	data.HasMembership = true
	data.MembershipSource = "manual"
	for _, tc := range []struct {
		name           string
		allowed        map[string]bool
		assign, unlock bool
	}{
		{"只读", map[string]bool{"/api/customer/list": true}, false, false},
		{"只有会员写", map[string]bool{"/api/membership/assign/set": true, "/api/membership/assign/unlock": true, "/api/membership/tier/list": true}, false, false},
		{"可调整", map[string]bool{"/api/customer/list": true, "/api/membership/assign/set": true, "/api/membership/tier/list": true}, true, false},
		{"可恢复", map[string]bool{"/api/customer/list": true, "/api/membership/assign/unlock": true}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := customerTestLayoutData(data)
			layout["canAccess"] = func(path string, _ ...string) bool { return tc.allowed[path] }
			layout["resource"] = func(path string, method string) *pageview.Resource {
				allowed := tc.allowed[path]
				if strings.HasPrefix(path, "/admin/customers/membership/edit?") {
					allowed = tc.assign
				}
				if !allowed {
					return nil
				}
				return &pageview.Resource{URL: path, Title: "会员等级"}
			}
			body := renderCustomerAdminTemplate(t, "admin/user/customer_detail.html", layout)
			if got := strings.Contains(body, "/admin/customers/membership/edit"); got != tc.assign {
				t.Errorf("调整入口=%v，期望=%v", got, tc.assign)
			}
			if got := strings.Contains(body, `action="/api/membership/assign/unlock"`); got != tc.unlock {
				t.Errorf("恢复入口=%v，期望=%v", got, tc.unlock)
			}
		})
	}
}
