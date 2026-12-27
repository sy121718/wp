package orderservice

import (
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
	"testing"
)

func TestFrozenDiscountReductionPreservesZeroAndOriginalRounding(t *testing.T) {
	raw, err := json.Marshal(orderdto.DiscountLineSnapshot{Quantity: 3, UnitPrice: 10001, CouponDiscount: 10001, MembershipDiscount: 10001, Rules: []orderdto.RuleLineDiscount{{RuleID: "r", Kind: "fixed", Amount: 10001}}})
	if err != nil {
		t.Fatal(err)
	}
	line := &ordermodel.OrderItemEntity{Quantity: 3, UnitPrice: 10001, LineSubtotal: 30003, CouponDiscount: 10001, MembershipDiscount: 10001, RuleDiscount: 10001, LineDiscount: 30003, DiscountSnapshot: raw}
	for _, tc := range []struct {
		qty     int
		c, m, r int64
	}{{2, 6667, 6667, 6668}, {1, 3333, 3334, 3334}} {
		c, m, r, _, err := frozenLineDiscounts(line, tc.qty, 10001)
		if err != nil || c != tc.c || m != tc.m || r != tc.r || c+m+r != int64(tc.qty)*10001 {
			t.Fatalf("减量%d应继续零元且保留尾分: c=%d m=%d r=%d err=%v", tc.qty, c, m, r, err)
		}
		line.Quantity = tc.qty
		line.LineSubtotal = int64(tc.qty) * 10001
		line.CouponDiscount = c
		line.MembershipDiscount = m
		line.RuleDiscount = r
		line.LineDiscount = c + m + r
	}
	// 重复减量仍从最初冻结件数取值，禁止把新数量重新当分母。
	if _, _, _, _, err := frozenLineDiscounts(line, 2, 10001); err == nil {
		t.Fatal("冻结优惠行不允许增量")
	}
	if _, _, _, _, err := frozenLineDiscounts(line, 1, 10002); err == nil {
		t.Fatal("冻结优惠行不允许改价")
	}
}
func TestFrozenDiscountRejectsIncompleteAndOverflowSnapshots(t *testing.T) {
	for _, raw := range []string{`{}`, `{"quantity":1,"unitPrice":1,"couponDiscount":2}`, `{"quantity":3,"unitPrice":9223372036854775807,"couponDiscount":1}`, `{"quantity":1,"unitPrice":1,"rules":[{"amount":-1}]}`} {
		line := &ordermodel.OrderItemEntity{Quantity: 1, UnitPrice: 1, LineSubtotal: 1, LineDiscount: 1, CouponDiscount: 1, DiscountSnapshot: json.RawMessage(raw)}
		if _, _, _, _, err := frozenLineDiscounts(line, 1, 1); err == nil {
			t.Fatalf("损坏快照应拒绝: %s", raw)
		}
	}
}
