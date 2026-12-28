package orderhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type couponAuthzStubService struct {
	orderServiceStub
	couponReadService
	coupons []*orderdto.CouponResp
	listErr error
}

func (s *couponAuthzStubService) CouponList(_ context.Context, projects []projectcontract.ProjectResp, q *orderdto.CouponPageQuery, mineOnly bool, _ []uint64) (*orderdto.CouponListResult, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return &orderdto.CouponListResult{Projects: projects, SelectedProject: q.Project, MineOnly: mineOnly, Coupons: s.coupons,
		Pagination: pagination.NewPage(int64(len(s.coupons)), 1, 20),
	}, nil
}

func (s *couponAuthzStubService) BuildShipForm(_ context.Context, req *orderdto.ListShipmentReq) (*orderdto.ShipForm, error) {
	return &orderdto.ShipForm{
		OrderID:      req.OrderID,
		OrderNo:      "ORD-2026-001",
		CustomerName: "Alice",
		Total:        9900,
		RequestID:    "req-1",
	}, nil
}

type orderServiceStub struct {
	ordercontract.OrderService
}

func renderCouponsForAuthz(t *testing.T, path string, allow map[string]bool, svc *couponAuthzStubService) string {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, p, m string) bool {
			switch m + " " + p {
			case "GET /admin/coupons/new":
				return allow["POST /api/order/coupon/create"]
			case "GET /admin/coupons/form":
				return allow["POST /api/order/coupon/update"]
			}
			return allow[m+" "+p]
		},
		Resource: func(_ *web.Ctx, p, _ string) *pageview.Resource {
			return &pageview.Resource{Title: p}
		},
		CSRFToken: func(_ *web.Ctx) string { return "tok-page-123" },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	h := NewHandle(svc, OrderPagePorts{CouponProjects: orderPaginationProjects{}, Coupons: svc})
	if path == "/admin/my/coupons" {
		r.GET(path, h.MyCouponsPage).Page("admin/order/coupons.html")
	} else {
		r.GET(path, h.CouponsPage).Page("admin/order/coupons.html")
	}
	if err := r.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?project=p-1", nil))
	if svc.listErr != nil {
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), svc.listErr.Error()) || !strings.Contains(rec.Body.String(), "</html>") {
			t.Fatalf("优惠码加载错误应返回脱敏 500 整页，得到 %d", rec.Code)
		}
		return rec.Body.String()
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

var (
	reTH      = regexp.MustCompile(`<th\b[^>]*>`)
	reColspan = regexp.MustCompile(`colspan="(\d+)"`)
	reTBODY   = regexp.MustCompile(`(?s)<tbody>(.*?)</tbody>`)
	reTD      = regexp.MustCompile(`<td\b[^>]*>`)
	reTR      = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
)

func TestCouponsPageAuthzAndColumnCounts(t *testing.T) {
	sample := []*orderdto.CouponResp{{
		ID:            101,
		Code:          "SAVE10",
		Name:          "十元券",
		DiscountType:  "fixed",
		DiscountValue: 1000,
		Status:        1,
		CanToggle:     true, NextStatus: 0,
		State: "enabled", StateLabel: orderdto.StatusLabelFact{Key: "cpnStatusOn", Fallback: "生效中"},
	}}

	const (
		pList   = "GET /admin/coupons"
		pCreate = "POST /api/order/coupon/create"
		pUpdate = "POST /api/order/coupon/update"
		pDelete = "POST /api/order/coupon/delete"
	)

	cases := []struct {
		name        string
		path        string
		allow       map[string]bool
		coupons     []*orderdto.CouponResp
		listErr     error
		wantCols    int
		wantDetail  bool
		wantCheck   bool
		wantUpdate  bool
		wantDelete  bool
		wantActions bool
	}{
		{"普通列表只读可进核销记录无写入", "/admin/coupons", map[string]bool{pList: true}, sample, nil, 9, true, false, false, false, false},
		{"我的优惠券无读权限不可进详情", "/admin/my/coupons", map[string]bool{}, sample, nil, 9, false, false, false, false, false},
		{"我的优惠券仅更新无详情链接", "/admin/my/coupons", map[string]bool{pUpdate: true}, sample, nil, 11, false, true, true, false, true},
		{"我的优惠券仅删除无详情链接", "/admin/my/coupons", map[string]bool{pDelete: true}, sample, nil, 11, false, true, false, true, true},
		{"普通列表混合权限全列", "/admin/coupons", map[string]bool{pList: true, pCreate: true, pUpdate: true, pDelete: true}, sample, nil, 11, true, true, true, true, true},
		{"空表只读列数对齐", "/admin/coupons", map[string]bool{pList: true}, nil, nil, 9, false, false, false, false, false},
		{"空表无权限列数对齐", "/admin/my/coupons", map[string]bool{}, nil, nil, 9, false, false, false, false, false},
		{"空表读写全开列数对齐", "/admin/coupons", map[string]bool{pList: true, pUpdate: true, pDelete: true}, nil, nil, 11, false, true, true, true, true},
		{"加载错误不输出业务表格", "/admin/coupons", map[string]bool{pList: true}, nil, errors.New("boom"), 10, false, false, false, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html := renderCouponsForAuthz(t, tc.path, tc.allow, &couponAuthzStubService{
				coupons: tc.coupons,
				listErr: tc.listErr,
			})
			if tc.listErr != nil {
				if reTBODY.MatchString(html) || strings.Contains(html, "/admin/coupons/bulk-") {
					t.Fatal("加载失败仍输出优惠码表格或批量操作")
				}
				return
			}
			if got := strings.Contains(html, `data-drawer-src="/admin/coupons/new?project=p-1"`); got != tc.allow[pCreate] {
				t.Errorf("新建抽屉的工程参数或授权不符，入口存在=%v", got)
			}
			if got := strings.Contains(html, `data-drawer-src="/admin/coupons/form?project=p-1&amp;id=101"`); got != (tc.wantUpdate && len(tc.coupons) != 0) {
				t.Errorf("编辑抽屉的工程、优惠码 ID 或授权不符，入口存在=%v", got)
			}
			thCount := len(reTH.FindAllString(html, -1))
			if thCount != tc.wantCols {
				t.Errorf("表头列数 = %d, 期望 %d", thCount, tc.wantCols)
			}
			tbody := reTBODY.FindStringSubmatch(html)
			if len(tbody) < 2 {
				t.Fatalf("未找到 tbody")
			}
			if len(tc.coupons) == 0 {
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
				if len(rows) != len(tc.coupons) {
					t.Fatalf("数据行数 = %d, 期望 %d", len(rows), len(tc.coupons))
				}
				tdCount := len(reTD.FindAllString(rows[0][1], -1))
				if tdCount != tc.wantCols {
					t.Errorf("数据行列数 = %d, 期望 %d", tdCount, tc.wantCols)
				}
			}
			if got := strings.Contains(html, "/admin/coupons/detail?"); got != tc.wantDetail {
				t.Errorf("详情链接存在=%v, 期望 %v", got, tc.wantDetail)
			}
			if got := strings.Contains(html, "data-check-all"); got != tc.wantCheck {
				t.Errorf("全选复选框存在=%v, 期望 %v", got, tc.wantCheck)
			}
			if got := strings.Contains(html, "coupon-toggle-101"); got != tc.wantUpdate && len(tc.coupons) > 0 {
				t.Errorf("启停写表单存在=%v, 期望 %v", got, tc.wantUpdate)
			}
			if got := strings.Contains(html, "coupon-del-101"); got != tc.wantDelete && len(tc.coupons) > 0 {
				t.Errorf("删除写表单存在=%v, 期望 %v", got, tc.wantDelete)
			}
			if got := strings.Contains(html, "cp-bulk-toggle-form"); got != tc.wantUpdate {
				t.Errorf("批量启停表单存在=%v, 期望 %v", got, tc.wantUpdate)
			}
			if got := strings.Contains(html, "cp-bulk-delete-form"); got != tc.wantDelete {
				t.Errorf("批量删除表单存在=%v, 期望 %v", got, tc.wantDelete)
			}
			if strings.Count(html, `href="/admin/coupons/detail?`) > 1 || strings.Count(html, `data-drawer-src="/admin/coupons/form?`) > 1 {
				t.Error("每张券仅保留各一个详情和编辑入口")
			}
			if got := strings.Contains(html, `核销记录</span>`); got != (tc.wantDetail && len(tc.coupons) > 0) {
				t.Errorf("核销记录链接存在=%v, 期望 %v", got, tc.wantDetail && len(tc.coupons) > 0)
			}
			if got := strings.Contains(html, `id="cp-inline-write-host"`); got != tc.wantCheck {
				t.Errorf("行内写表单宿主存在=%v, 期望 %v", got, tc.wantCheck)
			}
			if got := strings.Contains(html, `class="col-actions"`); got != tc.wantActions {
				t.Errorf("操作列头存在=%v, 期望 %v", got, tc.wantActions)
			}
		})
	}
}

func TestShipFormFragmentEchoesCSRFToken(t *testing.T) {
	for _, tok := range []string{"ship-csrf-xyz", ""} {
		t.Run("token="+tok, func(t *testing.T) {
			r := web.New(nil)
			pageview.InstallOnRouter(r)
			r.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
			r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

			pageview.SetAdminPort(pageview.AdminPort{CSRFToken: func(*web.Ctx) string { return tok }})
			t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
			h := NewHandle(&couponAuthzStubService{}, OrderPagePorts{})
			r.Fragment().GET("/admin/orders/ship-form", h.ShipFormFragment)

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/ship-form?orderId=1", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if cnt := strings.Count(body, `name="csrf_token"`); cnt != 1 {
				t.Fatalf("csrf_token 隐藏域数量=%d，期望 1：%s", cnt, body)
			}
			want := `<input type="hidden" name="csrf_token" value="` + tok + `">`
			if !strings.Contains(body, want) {
				t.Errorf("未回显预期 CSRF 隐藏域 %s，实际片段：%s", want, body)
			}
		})
	}
}

func TestCouponToggleOnlySubmitsStatusForItsRow(t *testing.T) {
	body := renderCouponsForAuthz(t, "/admin/coupons", map[string]bool{"POST /api/order/coupon/update": true}, &couponAuthzStubService{
		coupons: []*orderdto.CouponResp{{ID: 501, Status: 1, CanToggle: true, NextStatus: 0}, {ID: 502, Status: 0, CanToggle: true, NextStatus: 1}},
	})
	for _, want := range []string{`form="coupon-toggle-501" name="status" value="0"`, `form="coupon-toggle-502" name="status" value="1"`, `type="hidden" name="ids" value="501"`, `type="hidden" name="ids" value="502"`, `data-confirm="停用这张优惠码？`, `data-confirm="启用这张优惠码？`} {
		if !strings.Contains(body, want) {
			t.Errorf("启停表单缺少 %s", want)
		}
	}
	for _, field := range []string{"status", "minSubtotal", "startsAt", "discountValue", "remark"} {
		if strings.Contains(body, `type="hidden" name="`+field+`"`) {
			t.Errorf("启停不应回写 %s", field)
		}
	}
}
