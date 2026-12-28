package feature

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/rls"
)

func TestCouponWindowParsedInUTC(t *testing.T) {
	f := newOrderFixture(t)
	res := f.addCoupon(t, &orderdto.CouponSaveReq{
		Code: "TZ-UTC", Name: "时区用例", DiscountType: "fixed", DiscountValue: 1000,
		StartsAt: "2026-12-01 10:00", EndsAt: "2026-12-31 23:59",
	})

	if res.StartsAt == nil || res.EndsAt == nil {
		t.Fatalf("时间窗应被解析落库: %+v", res)
	}

	wantStart := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if !res.StartsAt.Time().UTC().Equal(wantStart) {
		t.Fatalf("生效时间应解释为 UTC: 期望 %s，实际 %s", wantStart.Format(time.RFC3339), res.StartsAt.Time().UTC().Format(time.RFC3339))
	}
	wantEnd := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	if !res.EndsAt.Time().UTC().Equal(wantEnd) {
		t.Fatalf("结束时间应解释为 UTC: 期望 %s，实际 %s", wantEnd.Format(time.RFC3339), res.EndsAt.Time().UTC().Format(time.RFC3339))
	}

	if res.TimeZone != "UTC" {
		t.Fatalf("响应应带出时间窗口径，实际 %q", res.TimeZone)
	}

	var stored time.Time
	if err := f.db.Raw("SELECT starts_at FROM coupons WHERE id = ?", res.ID).Scan(&stored).Error; err != nil {
		t.Fatalf("读取库中时间窗失败: %v", err)
	}
	if !stored.UTC().Equal(wantStart) {
		t.Fatalf("库中生效时刻应为 UTC %s，实际 %s", wantStart.Format(time.RFC3339), stored.UTC().Format(time.RFC3339))
	}
}

func TestCouponWindowStatusIndependentOfProcessTimeZone(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	expired := f.addCoupon(t, &orderdto.CouponSaveReq{
		Code: "TZ-EXPIRED", Name: "已过期", DiscountType: "fixed", DiscountValue: 500,
		StartsAt: "2020-01-01", EndsAt: "2020-12-31",
	})
	if expired.State != orderenums.CouponStateExpired {
		t.Fatalf("已过窗口的券应判为已过期，实际 %q", expired.State)
	}
	future := f.addCoupon(t, &orderdto.CouponSaveReq{
		Code: "TZ-FUTURE", Name: "未开始", DiscountType: "fixed", DiscountValue: 500,
		StartsAt: "2099-01-01", EndsAt: "2099-12-31",
	})
	if future.State != orderenums.CouponStateNotStarted {
		t.Fatalf("未来窗口的券应判为未开始，实际 %q", future.State)
	}

	list, err := f.orders.ListCoupons(ctx, &orderdto.CouponListReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("列出优惠码失败: %v", err)
	}
	states := map[string]string{}
	for _, c := range list.List {
		states[c.Code] = c.State
	}
	if states["TZ-EXPIRED"] != orderenums.CouponStateExpired || states["TZ-FUTURE"] != orderenums.CouponStateNotStarted {
		t.Fatalf("列表里的状态应与单条一致: %+v", states)
	}
}

func TestCouponWindowAcceptsDateTimePickerForm(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	raw := &orderdto.CouponSaveReq{
		ProjectID: f.projectID, Code: "DTL-RAW", Name: "控件原始形态",
		DiscountType: "fixed", DiscountValue: 1000, Status: 1,
		StartsAt: "2026-01-01T09:00",
	}
	created, err := f.orders.CreateCoupon(ctx, raw)
	if err != nil || created.StartsAt == nil || !created.StartsAt.Time().Equal(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("datetime-local 应直接按 UTC 解析 %+v %v", created, err)
	}
	raw.Code = "BAD-TZ"
	raw.StartsAt = "2026-01-01T09:00:00Z"
	if _, err := f.orders.CreateCoupon(ctx, raw); !errors.Is(err, orderenums.Err(orderenums.ErrCouponWindowInvalid)) {
		t.Fatalf("带时区值应拒绝，实际 %v", err)
	}
	res := f.addCoupon(t, &orderdto.CouponSaveReq{
		Code: "DTL-0900", Name: "日期时间控件", DiscountType: "fixed", DiscountValue: 1000,
		StartsAt: "2026-01-01 09:00", EndsAt: "2026-01-31 23:59",
	})
	wantStart := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 1, 31, 23, 59, 0, 0, time.UTC)
	if res.StartsAt == nil || !res.StartsAt.Time().UTC().Equal(wantStart) {
		t.Fatalf("开始时刻应为 %s，实际 %v", wantStart.Format(time.RFC3339), res.StartsAt)
	}
	if res.EndsAt == nil || !res.EndsAt.Time().UTC().Equal(wantEnd) {
		t.Fatalf("结束时刻应为 %s，实际 %v", wantEnd.Format(time.RFC3339), res.EndsAt)
	}
}

func TestCouponStateFiltersMatchPriorityAndScope(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	projects := []projectcontract.ProjectResp{{ID: f.projectID}}
	past, future := "2020-01-01", "2099-01-01"
	ids := map[string]uint64{}
	for _, tc := range []struct {
		code       string
		status     int
		start, end string
		used       bool
	}{
		{"DISABLED", 0, "", past, true}, {"EXPIRED", 1, "", past, true}, {"NOT_STARTED", 1, future, "", true}, {"EXHAUSTED", 1, "", "", true}, {"ENABLED", 1, "", "", false},
	} {
		cp, err := f.orders.CreateCoupon(ctx, &orderdto.CouponSaveReq{ProjectID: f.projectID, Code: tc.code, Name: "同一活动", Status: tc.status, StartsAt: tc.start, EndsAt: tc.end, MaxUses: 1, DiscountType: "fixed", DiscountValue: 100})
		if err != nil {
			t.Fatal(err)
		}
		ids[strings.ToLower(tc.code)] = cp.ID
		if tc.used {
			err = rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
				ok, err := f.couponModel.IncrementUsedTx(ctx, tx, cp.ID)
				if err == nil && !ok {
					return errors.New("未能设置已用完的测试券")
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	for state, id := range ids {
		q := &orderdto.CouponPageQuery{Project: f.projectID, Status: " " + strings.ToUpper(state) + " ", Keyword: " 同一活动 ", Limit: "1", Page: "3"}
		page, err := f.orders.CouponList(ctx, projects, q, false, nil)
		if err != nil || !page.HasFilter || page.FilterStatus != state || page.FilterKeyword != "同一活动" || page.Pagination.Total != 1 || page.Pagination.Page != 1 || len(page.Coupons) != 1 || page.Coupons[0].ID != id || page.Coupons[0].State != state {
			t.Fatalf("状态 %s 的筛选、计数与回显不一致 %+v %v", state, page, err)
		}
		row := page.Coupons[0]
		found := false
		for _, o := range page.StatusOptions {
			if o.Value == state && o.Key != "" && o.Key == row.StateLabel.Key && o.Fallback == row.StateLabel.Fallback {
				found = true
			}
		}
		if !found || len(page.StatusOptions) != 5 {
			t.Fatalf("状态 %s 缺少统一选项和标签 %+v", state, page.StatusOptions)
		}
	}
	q := &orderdto.CouponPageQuery{Project: f.projectID, Offset: "2", Limit: "1"}
	for _, allow := range [][]uint64{nil, {}, {ids["enabled"]}} {
		page, err := f.orders.CouponList(ctx, projects, q, true, allow)
		if err != nil || !page.MineOnly || len(page.Coupons) != len(allow) || page.Pagination.Total != int64(len(allow)) || len(allow) > 0 && page.Coupons[0].ID != allow[0] {
			t.Fatalf("个人可见范围 %v 未生效 %+v %v", allow, page, err)
		}
	}
	all, err := f.orders.CouponList(ctx, projects, q, false, nil)
	if err != nil || all.Pagination.Page != 3 || all.Pagination.Limit != 1 || all.Pagination.Total != 5 || len(all.Coupons) != 1 || all.HasFilter {
		t.Fatalf("普通列表分页不符 %+v %v", all, err)
	}
	q.Status = "unknown"
	if _, err := f.orders.CouponList(ctx, projects, q, false, nil); !errors.Is(err, orderenums.Err(orderenums.ErrInvalidParam)) {
		t.Fatalf("非法筛选应拒绝 %v", err)
	}
	batches, err := f.orders.ListCouponBatches(ctx, &orderdto.CouponBatchQueryReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatal(err)
	}
	eligible := map[string]bool{}
	for _, cp := range batches.Templates {
		eligible[cp.State] = true
	}
	if len(eligible) != 3 || !eligible["enabled"] || !eligible["not_started"] || !eligible["exhausted"] {
		t.Fatalf("批量发券模板应包含所有已启用且未过期的券 %+v", eligible)
	}

	for _, state := range []string{"expired", "disabled"} {
		_, err := f.orders.ListCouponBatches(ctx, &orderdto.CouponBatchQueryReq{ProjectID: f.projectID, TemplateID: ids[state]})
		if !errors.Is(err, orderenums.Err(orderenums.ErrCouponBatch)) {
			t.Errorf("不应通过 URL 强行指定不可复制的券 %s: %v", state, err)
		}
	}
	detail, err := f.orders.CouponDetail(ctx, ids["not_started"], &orderdto.CouponDetailPageQuery{Project: f.projectID, Origin: "mine", ListQuery: "page=3&limit=1"})
	if err != nil || !detail.MineOnly || detail.ListQuery != "page=3&limit=1" || detail.Coupon.StateLabel.Key != "cpnNotStarted" {
		t.Fatalf("详情未保留来源、分页和状态 %+v %v", detail, err)
	}
	if _, err := f.orders.CouponDetail(ctx, ids["enabled"], &orderdto.CouponDetailPageQuery{Project: "other"}); !errors.Is(err, orderenums.Err(orderenums.ErrCouponNotFound)) {
		t.Fatalf("错误工程不应读取详情 %v", err)
	}
}
