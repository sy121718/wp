package customerhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
)

type fakeSegmentReader struct {
	ids   []int64
	total int64
	err   error
	got   *orderdto.CustomerSegmentIDsReq
	call  int
}

func (f *fakeSegmentReader) CustomerSegmentIDsByRange(_ context.Context, req *orderdto.CustomerSegmentIDsReq) (*orderdto.CustomerSegmentIDsResp, error) {
	f.call++
	f.got = req
	if f.err != nil {
		return nil, f.err
	}
	return &orderdto.CustomerSegmentIDsResp{
		ProjectID: req.ProjectID, From: req.From, To: req.To, Segment: req.Segment,
		UserIDs: f.ids, Total: f.total,
	}, nil
}

func TestCustomersPageSegmentFiltersByIDList(t *testing.T) {
	users := &fakeCustomerAdmin{list: customerListSample()}
	seg := &fakeSegmentReader{ids: []int64{9201, 9203}, total: 2}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/customers?segment=new&segmentFrom=2026-09-01&segmentTo=2026-09-05", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if seg.got == nil {
		t.Fatal("选了分段却没向订单模块取 id")
	}
	if seg.got.Segment != "new" {
		t.Errorf("分段名 = %q，期望 new", seg.got.Segment)
	}
	if seg.got.ProjectID == "" {
		t.Error("必须带上工程（订单侧的聚合都要显式工程作用域）")
	}
	if users.lastListRe == nil {
		t.Fatal("没有查客户列表")
	}
	if users.lastListRe.UserIDs == nil {
		t.Fatal("分段 id 必须原样传给列表查询（nil 会被当成「不限制」= 全部客户）")
	}
	if len(users.lastListRe.UserIDs) != 2 || users.lastListRe.UserIDs[0] != 9201 {
		t.Errorf("列表收到的 id = %v，期望 [9201 9203]", users.lastListRe.UserIDs)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "segment=new") {
		t.Error("翻页 / 计数链接里丢了 segment —— 翻到第二页会变回全部客户")
	}
}

func TestCustomersPageSegmentZeroResultStaysEmpty(t *testing.T) {
	users := &fakeCustomerAdmin{list: customerListSample()}
	seg := &fakeSegmentReader{ids: []int64{}, total: 0}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if users.lastListRe == nil {
		t.Fatal("没有查客户列表")
	}
	if users.lastListRe.UserIDs == nil {
		t.Fatal("零个人必须是**空切片**而不是 nil —— nil 会被当成「不限制」，页面显示全部客户")
	}
	if len(users.lastListRe.UserIDs) != 0 {
		t.Errorf("id 列表应为空，实得 %v", users.lastListRe.UserIDs)
	}
}

func TestCustomersPageSegmentFailureDoesNotFallBackToListAll(t *testing.T) {
	users := &fakeCustomerAdmin{list: customerListSample()}
	seg := &fakeSegmentReader{err: context.DeadlineExceeded}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=new", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("响应 %d", rec.Code)
	}
	if users.lastListRe != nil {
		t.Error("分段没取到就不该查列表 —— 查出来的是「全部客户」，而页面上写着「新客」")
	}
	if strings.Contains(rec.Body.String(), context.DeadlineExceeded.Error()) || strings.Contains(rec.Body.String(), "alice@example.com") {
		t.Error("查询失败不应暴露内部错误或客户资料")
	}
}

func TestCustomersPageSegmentWithoutPortShowsNotice(t *testing.T) {
	useCustomerFailureMessages(t)
	users := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=returning", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("响应 %d", rec.Code)
	}
	if users.lastListRe != nil {
		t.Error("端口缺席时不该查列表")
	}
	if !strings.Contains(rec.Body.String(), "按消费分段筛选暂时不可用") {
		t.Error("应显示「分段筛选不可用」的提示")
	}
}

func TestCustomersPageSegmentDefaultsToThisMonth(t *testing.T) {
	users := &fakeCustomerAdmin{list: customerListSample()}
	seg := &fakeSegmentReader{ids: []int64{1}, total: 1}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if seg.got == nil {
		t.Fatal("没有取分段")
	}
	if len(seg.got.From) != 10 || len(seg.got.To) != 10 {
		t.Fatalf("窗口应被填成 YYYY-MM-DD，实得 %q ~ %q", seg.got.From, seg.got.To)
	}
	if seg.got.From[8:] != "01" {
		t.Errorf("默认窗口起点应是本月 1 号，实得 %s", seg.got.From)
	}
}

func TestCustomersPageWithoutSegmentDoesNotQuerySegment(t *testing.T) {
	users := &fakeCustomerAdmin{list: customerListSample()}
	seg := &fakeSegmentReader{}
	h := NewCustomerHandle(CustomerDeps{
		Users:    users,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if seg.call != 0 {
		t.Errorf("没选分段时不该取分段，实际调了 %d 次", seg.call)
	}
	if users.lastListRe == nil || users.lastListRe.UserIDs != nil {
		t.Error("没选分段时 UserIDs 必须是 nil（不限制），而不是空切片（零个人）")
	}
}

func TestCustomersPageMinOrdersFiltersByIDList(t *testing.T) {
	seg := &fakeSegmentReader{ids: []int64{41, 42}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?minOrders=5", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if seg.got == nil {
		t.Fatal("给了次数却没有向订单模块取 id 列表")
	}
	if seg.got.MinOrders != 5 {
		t.Errorf("次数档位应为 5，实得 %d", seg.got.MinOrders)
	}
	if seg.got.Segment != "" {
		t.Errorf("没选分段时 Segment 应为空（由订单模块按复购处理），实得 %q", seg.got.Segment)
	}
	if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 2 {
		t.Errorf("id 列表应原样传给客户列表，实得 %+v", admin.lastListRe)
	}

	if !strings.Contains(rec.Body.String(), "minOrders=5") {
		t.Error("翻页/计数链接应保留 minOrders")
	}
}

func TestCustomersPageMinOrdersUnknownFallsBack(t *testing.T) {
	seg := &fakeSegmentReader{ids: []int64{41}}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: customerListSample()},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg},
	})
	engine := newCustomerTestEngine(h)

	for _, bad := range []string{"7", "0", "-3", "abc", "2.5"} {
		seg.call, seg.got = 0, nil
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?minOrders="+bad, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("minOrders=%q 不该让整页报错，实得 %d", bad, rec.Code)
		}
		if seg.call != 0 {
			t.Errorf("minOrders=%q 应回落成「不按次数筛」，实际却去查了订单模块（%+v）", bad, seg.got)
		}
	}
}

func TestCustomersPageRfmSegmentFiltersByIDList(t *testing.T) {
	rfm := &fakeRfmReader{segRes: &orderdto.CustomerRfmSegmentIDsResp{
		Segment: "vip", UserIDs: []int64{301, 302, 303},
	}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?rfm=vip", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if rfm.segGot == nil {
		t.Fatal("选了 RFM 分段却没有向订单模块取 id 列表")
	}
	if rfm.segGot.Segment != "vip" || rfm.segGot.ProjectID == "" {
		t.Errorf("传给订单模块的分段/工程不对：%+v", rfm.segGot)
	}
	if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 3 {
		t.Errorf("id 列表应原样传给客户列表，实得 %+v", admin.lastListRe)
	}
	if !strings.Contains(rec.Body.String(), "rfm=vip") {
		t.Error("翻页/计数链接应保留 rfm")
	}
}

func TestCustomersPageRfmIntersectsWithSpendSegment(t *testing.T) {
	seg := &fakeSegmentReader{ids: []int64{301, 999}}
	rfm := &fakeRfmReader{segRes: &orderdto.CustomerRfmSegmentIDsResp{
		Segment: "vip", UserIDs: []int64{301, 302},
	}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg, CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=new&rfm=vip", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if admin.lastListRe == nil {
		t.Fatal("没有查客户列表")
	}
	got := admin.lastListRe.UserIDs
	if len(got) != 1 || got[0] != 301 {
		t.Errorf("两个分段同时选时应取交集（只有 301），实得 %v", got)
	}
}

type countedCustomerProjects struct {
	fakeProjects
	calls int
}

func (p *countedCustomerProjects) List(ctx context.Context) ([]projectcontract.ProjectResp, error) {
	p.calls++
	return p.fakeProjects.List(ctx)
}

type scopedCustomerActivity struct {
	ordercontract.CustomerActivityReader
	got *orderdto.CustomerActivityIDsReq
}

func (a *scopedCustomerActivity) CustomerActivityIDsByRange(_ context.Context, req *orderdto.CustomerActivityIDsReq) (*orderdto.CustomerActivityIDsResp, error) {
	a.got = req
	return &orderdto.CustomerActivityIDsResp{UserIDs: []int64{301}}, nil
}

type scopedCustomerTierOptions struct {
	membershipcontract.TierAdminPort
	got *membershipdto.ListTiersReq
}

func (m *scopedCustomerTierOptions) ListTiers(_ context.Context, req *membershipdto.ListTiersReq) ([]*membershipdto.TierResp, error) {
	m.got = req
	return nil, nil
}

func TestCustomersPageCombinedFiltersShareSelectedProject(t *testing.T) {
	for _, tc := range []struct {
		name, project string
		status        int
	}{
		{"第二个工程", "p2", http.StatusOK},
		{"未知工程", "p-other", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			projects := &countedCustomerProjects{fakeProjects: fakeProjects{items: []projectcontract.ProjectResp{{ID: "p1"}, {ID: "p2"}}}}
			seg := &fakeSegmentReader{ids: []int64{301, 302}}
			rfm := &fakeRfmReader{segRes: &orderdto.CustomerRfmSegmentIDsResp{UserIDs: []int64{301, 303}}}
			activity := &scopedCustomerActivity{}
			membership := &fakeAssignments{rows: []*membershipdto.AssignmentResp{{UserID: 301}}}
			tiers := &scopedCustomerTierOptions{}
			admin := &fakeCustomerAdmin{list: customerListSample()}
			h := NewCustomerHandle(CustomerDeps{
				Users:           admin,
				Projects:        projects,
				MembershipAdmin: membership,
				MembershipTiers: tiers,
				Orders:          customerTestOrders{CustomerSegmentReader: seg, CustomerRfmReader: rfm, CustomerActivityReader: activity},
			})
			path := "/admin/customers?project=" + tc.project + "&segment=new&tier=7&rfm=vip&activity=active&segmentFrom=2026-12-01&segmentTo=2026-12-10"
			rec := httptest.NewRecorder()
			newCustomerTestEngine(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != tc.status || projects.calls != 1 {
				t.Fatalf("HTTP=%d，工程查找次数=%d", rec.Code, projects.calls)
			}
			if tc.status == http.StatusForbidden {
				if seg.got != nil || rfm.segGot != nil || activity.got != nil || membership.got != nil || tiers.got != nil || admin.lastListRe != nil {
					t.Fatal("未知工程不应触发筛选或客户查询")
				}
				return
			}
			if seg.got == nil || rfm.segGot == nil || activity.got == nil || membership.got == nil || tiers.got == nil {
				t.Fatal("组合筛选未调用全部读口")
			}
			for name, got := range map[string]string{"消费分段": seg.got.ProjectID, "RFM": rfm.segGot.ProjectID,
				"活跃度": activity.got.ProjectID, "会员归属": membership.got.ProjectID, "会员候选": tiers.got.ProjectID} {
				if got != tc.project {
					t.Errorf("%s 工程 = %q，要 %q", name, got, tc.project)
				}
			}
			if seg.got.From != rfm.segGot.From || activity.got.To != rfm.segGot.To || rfm.segGot.From != "2026-12-01" || rfm.segGot.To != "2026-12-10" {
				t.Error("并用的业务筛选没有共享日期窗口")
			}
			if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 1 || admin.lastListRe.UserIDs[0] != 301 {
				t.Fatalf("客户列表未使用同工程交集：%+v", admin.lastListRe)
			}
			if !strings.Contains(rec.Body.String(), `name="project" value="p2"`) {
				t.Error("重提列表筛选时应保留选中工程")
			}
		})
	}
}

func TestCustomersPageRfmIntersectionWithEmptyIsEmpty(t *testing.T) {
	seg := &fakeSegmentReader{ids: []int64{}}
	rfm := &fakeRfmReader{segRes: &orderdto.CustomerRfmSegmentIDsResp{UserIDs: []int64{301}}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerSegmentReader: seg, CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?segment=new&rfm=vip", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if admin.lastListRe == nil {
		t.Fatal("没有查客户列表")
	}
	if admin.lastListRe.UserIDs == nil {
		t.Error("交集为空时必须是空切片而不是 nil —— nil 会被当成「不过滤」")
	}
	if len(admin.lastListRe.UserIDs) != 0 {
		t.Errorf("交集应为空，实得 %v", admin.lastListRe.UserIDs)
	}
}

func TestCustomersPageRfmUnknownFallsBack(t *testing.T) {
	rfm := &fakeRfmReader{}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: customerListSample()},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)

	for _, bad := range []string{"gold", "VIP", "0", "vip_x"} {
		rfm.segCall = 0
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?rfm="+url.QueryEscape(bad), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("rfm=%q 不该让整页报错，实得 %d", bad, rec.Code)
		}
		if rfm.segCall != 0 {
			t.Errorf("rfm=%q 应回落成「不限分段」（注意 'vip ' 带空白也要拒），实际却去查了订单模块", bad)
		}
	}
}

func TestCustomersPageRfmWithoutPortShowsNotice(t *testing.T) {
	useCustomerFailureMessages(t)
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?rfm=vip", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("响应 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "按 RFM 分段筛选暂时不可用") {
		t.Error("端口缺席时应显示「暂时不可用」的说明")
	}
	if admin.lastListRe != nil {
		t.Error("筛不了时不该照常列出全部客户 —— 「筛不出来」会显示成「全部客户」")
	}
}

type fakeAssignments struct {
	rows   []*membershipdto.AssignmentResp
	err    error
	got    *membershipdto.ListAssignmentsReq
	calls  int
	filter *membershipcontract.TierUserFilter
}

func (f *fakeAssignments) FilterUserIDs(_ context.Context, projectID string, tierIDs []int64) (membershipcontract.TierUserFilter, error) {
	f.calls++
	f.got = &membershipdto.ListAssignmentsReq{ProjectID: projectID, TierIDs: tierIDs}
	if len(tierIDs) == 1 {
		f.got.TierID = tierIDs[0]
	}
	if f.err != nil {
		return membershipcontract.TierUserFilter{}, f.err
	}
	if f.filter != nil {
		return *f.filter, nil
	}
	ids := make([]int64, 0, len(f.rows))
	for _, row := range f.rows {
		ids = append(ids, int64(row.UserID))
	}
	return membershipcontract.TierUserFilter{IncludeUserIDs: ids}, nil
}

func (f *fakeAssignments) ListAssignments(_ context.Context, req *membershipdto.ListAssignmentsReq) ([]*membershipdto.AssignmentResp, error) {
	f.calls++
	f.got = req
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

func (f *fakeAssignments) ListAssignmentsPage(ctx context.Context, req *membershipdto.ListAssignmentsReq) (*membershipdto.AssignmentPageResp, error) {
	rows, err := f.ListAssignments(ctx, req)
	if err != nil {
		return nil, err
	}
	return &membershipdto.AssignmentPageResp{Items: rows, Total: int64(len(rows)), Page: 1, Size: req.Size}, nil
}

func TestCustomersPageTierFiltersByIDList(t *testing.T) {
	assignments := &fakeAssignments{rows: []*membershipdto.AssignmentResp{
		{UserID: 501}, {UserID: 502},
	}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:           admin,
		Projects:        fakeProjects{items: detailProjects()},
		MembershipAdmin: assignments,
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?tier=7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if assignments.got == nil {
		t.Fatal("选了等级却没有向会员模块取归属")
	}
	if assignments.got.TierID != 7 || assignments.got.ProjectID == "" {
		t.Errorf("传给会员模块的等级/工程不对：%+v", assignments.got)
	}
	if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 2 {
		t.Errorf("id 列表应原样传给客户列表，实得 %+v", admin.lastListRe)
	}

	if assignments.calls != 1 {
		t.Errorf("未满一页时应只查一次，实得 %d 次", assignments.calls)
	}
	if !strings.Contains(rec.Body.String(), "tier=7") {
		t.Error("翻页/计数链接应保留 tier")
	}
}

func TestCustomersPageTierFilterIncludesMoreThanOneThousandCustomers(t *testing.T) {
	rows := make([]*membershipdto.AssignmentResp, 1201)
	for i := range rows {
		rows[i] = &membershipdto.AssignmentResp{UserID: uint64(1000 + i)}
	}
	assignments := &fakeAssignments{rows: rows}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{Users: admin, Projects: fakeProjects{items: detailProjects()}, MembershipAdmin: assignments})
	rec := httptest.NewRecorder()
	newCustomerTestEngine(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?tier=3", nil))
	if rec.Code != http.StatusOK || assignments.calls != 1 {
		t.Fatalf("HTTP=%d，批量调用=%d", rec.Code, assignments.calls)
	}
	if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 1201 {
		t.Fatalf("会员筛选被截断：%+v", admin.lastListRe)
	}
}

func TestCustomersPageDefaultTierUsesExclusionsWithOtherFilters(t *testing.T) {
	assignments := &fakeAssignments{filter: &membershipcontract.TierUserFilter{ExcludeUserIDs: []int64{301, 303}}}
	segment := &fakeSegmentReader{ids: []int64{301, 302}}
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{Users: admin, Projects: fakeProjects{items: detailProjects()}, MembershipAdmin: assignments, Orders: customerTestOrders{CustomerSegmentReader: segment}})
	rec := httptest.NewRecorder()
	newCustomerTestEngine(h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?tier=1&segment=new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP=%d: %s", rec.Code, rec.Body.String())
	}
	if admin.lastListRe == nil || len(admin.lastListRe.UserIDs) != 2 || len(admin.lastListRe.ExcludeUserIDs) != 2 {
		t.Fatalf("未保留交集与默认等级补集：%+v", admin.lastListRe)
	}
	if admin.lastListRe.ExcludeUserIDs[0] != 301 || admin.lastListRe.ExcludeUserIDs[1] != 303 {
		t.Fatalf("排除名单丢失：%+v", admin.lastListRe)
	}
}

func TestCustomersPageTierWithoutPortShowsNotice(t *testing.T) {
	useCustomerFailureMessages(t)
	admin := &fakeCustomerAdmin{list: customerListSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    admin,
		Projects: fakeProjects{items: detailProjects()},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?tier=7", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("响应 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "按会员等级筛选暂时不可用") {
		t.Error("端口缺席时应显示「暂时不可用」的说明")
	}
	if admin.lastListRe != nil {
		t.Error("筛不了时不该照常列出全部客户")
	}
}

func TestCustomersPageTierUnknownValueIgnored(t *testing.T) {
	assignments := &fakeAssignments{}
	h := NewCustomerHandle(CustomerDeps{
		Users:           &fakeCustomerAdmin{list: customerListSample()},
		Projects:        fakeProjects{items: detailProjects()},
		MembershipAdmin: assignments,
	})
	engine := newCustomerTestEngine(h)

	for _, bad := range []string{"0", "-1", "abc", ""} {
		assignments.calls = 0
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?tier="+bad, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("tier=%q 不该让整页报错，实得 %d", bad, rec.Code)
		}
		if assignments.calls != 0 {
			t.Errorf("tier=%q 应回落成「不限等级」，实际却去查了会员模块", bad)
		}
	}
}
