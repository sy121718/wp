package orderservice

import (
	"context"
	"errors"
	"testing"

	membershipcontract "go_wp/internal/module/membership/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

func TestMembershipDiscountAmount(t *testing.T) {
	cases := []struct {
		name      string
		subtotal  int64
		remaining int64
		percent   int64
		want      int64
	}{
		{name: "打八折即扣 20%", subtotal: 10000, remaining: 10000, percent: 20, want: 2000},
		{name: "除不尽部分归商家（向下取整）", subtotal: 1001, remaining: 1001, percent: 33, want: 330},
		{name: "无折扣权益", subtotal: 10000, remaining: 10000, percent: 0, want: 0},
		{name: "负百分比不产生加价", subtotal: 10000, remaining: 10000, percent: -20, want: 0},
		{name: "百分比越上界按 100 夹住", subtotal: 10000, remaining: 10000, percent: 180, want: 10000},
		{name: "上限受券扣完的余额约束", subtotal: 10000, remaining: 3000, percent: 50, want: 3000},
		{name: "券已吃满小计则会员折扣为 0", subtotal: 10000, remaining: 0, percent: 50, want: 0},
		{name: "小计为 0", subtotal: 0, remaining: 0, percent: 50, want: 0},
		{name: "负小计不产生折扣", subtotal: -100, remaining: -100, percent: 50, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := membershipDiscountAmount(tc.subtotal, tc.remaining, tc.percent); got != tc.want {
				t.Fatalf("会员折扣应为 %d 分，实际 %d", tc.want, got)
			}
		})
	}
}

func TestOrderTotalRecalcWithCouponAndMembership(t *testing.T) {
	const (
		subtotal      = int64(10000)
		couponPercent = int64(20)
		memberPercent = int64(10)
		shipping      = int64(800)
	)
	couponDiscount := subtotal * couponPercent / 100
	membershipDiscount := membershipDiscountAmount(subtotal, subtotal-couponDiscount, memberPercent)

	items := []*ordermodel.OrderItemEntity{
		{LineSubtotal: 6000, Quantity: 1},
		{LineSubtotal: 4000, Quantity: 1},
	}
	allocateLineDiscounts(items, subtotal, couponDiscount+membershipDiscount)
	total := subtotal - couponDiscount - membershipDiscount + shipping

	if couponDiscount != 2000 {
		t.Fatalf("券折扣应为 2000，实际 %d", couponDiscount)
	}
	if membershipDiscount != 1000 {
		t.Fatalf("会员折扣应为 1000，实际 %d", membershipDiscount)
	}
	if total != 7800 {
		t.Fatalf("总额应为 10000−2000−1000+800=7800，实际 %d", total)
	}

	if got := couponDiscount + membershipDiscount; got != subtotal-total+shipping {
		t.Fatalf("总扣减应为 %d，实际 %d", subtotal-total+shipping, got)
	}
	var lineDiscountSum, lineTotalSum int64
	for _, it := range items {
		lineDiscountSum += it.LineDiscount
		lineTotalSum += it.LineTotal
	}
	if lineDiscountSum != couponDiscount+membershipDiscount {
		t.Fatalf("行折扣之和应等于两项折扣合计 %d，实际 %d", couponDiscount+membershipDiscount, lineDiscountSum)
	}
	if lineTotalSum != subtotal-couponDiscount-membershipDiscount {
		t.Fatalf("行实付之和应为 %d，实际 %d", subtotal-couponDiscount-membershipDiscount, lineTotalSum)
	}
}

func TestOrderTotalNeverNegativeWithBothDiscounts(t *testing.T) {
	const subtotal = int64(10000)
	items := []*ordermodel.OrderItemEntity{{LineSubtotal: subtotal, Quantity: 1}}

	couponDiscount := subtotal
	membershipDiscount := membershipDiscountAmount(subtotal, subtotal-couponDiscount, 50)
	allocateLineDiscounts(items, subtotal, couponDiscount+membershipDiscount)
	total := subtotal - couponDiscount - membershipDiscount

	if membershipDiscount != 0 {
		t.Fatalf("券已吃满小计，会员折扣应为 0，实际 %d", membershipDiscount)
	}
	if total != 0 {
		t.Fatalf("总额应为 0（不为负），实际 %d", total)
	}
	if items[0].LineTotal != 0 {
		t.Fatalf("行实付应为 0，实际 %d", items[0].LineTotal)
	}
}

type stubMembershipReader struct {
	res *membershipcontract.Membership
	err error

	calls int
}

func (s *stubMembershipReader) Resolve(context.Context, string, uint64) (*membershipcontract.Membership, error) {
	s.calls++
	return s.res, s.err
}

var _ membershipcontract.Reader = (*stubMembershipReader)(nil)

func TestApplyLineMoneyMembershipFailuresRemainDistinctFromUnconfigured(t *testing.T) {
	uid := uint64(7)
	for _, tc := range []struct {
		name      string
		err       error
		wantError bool
	}{{"存储读取失败", errors.New("db down"), true}, {"明确未配置", errors.New(membershipcontract.ErrNotConfigured), false}} {
		t.Run(tc.name, func(t *testing.T) {
			reader := &stubMembershipReader{err: tc.err}
			svc := &Service{membership: reader}
			d := &orderDraft{projectID: "p-1", head: &ordermodel.OrderEntity{}, subtotal: 10000}
			err := svc.applyLineMoney(t.Context(), d, &uid)
			if (err != nil) != tc.wantError {
				t.Fatalf("err=%v", err)
			}
			if !tc.wantError && (d.head.MembershipDiscountTotal != 0 || d.head.Total != 10000) {
				t.Fatalf("无配置应按原价: %+v", d.head)
			}
		})
	}
	reader := &stubMembershipReader{res: &membershipcontract.Membership{DiscountPercent: 20}}
	svc := &Service{membership: reader}
	d := &orderDraft{projectID: "p-1", head: &ordermodel.OrderEntity{}, subtotal: 10000, couponDiscount: 9000}
	if err := svc.applyLineMoney(t.Context(), d, &uid); err != nil || d.head.MembershipDiscountTotal != 1000 || d.head.Total != 0 {
		t.Fatalf("会员金额必须受券后余额限制: %+v %v", d.head, err)
	}
}

func TestPurchaseStatsByUserRejectsEmptyProject(t *testing.T) {
	svc := &Service{}
	if _, err := svc.PurchaseStatsByUserTx(context.Background(), nil, "   ", membershipcontract.PurchaseStatsQuery{}); err == nil || err.Error() != orderenums.ErrProjectRequired {
		t.Fatalf("空工程应返回 %s，实际 %v", orderenums.ErrProjectRequired, err)
	}
}
