package giftcardservice

import (
	"testing"

	giftcardcontract "go_wp/internal/module/giftcard/contract"
	giftcardmodel "go_wp/internal/module/giftcard/model"
)

// 幂等比对只覆盖不可变的写入依据，后续余额、重试时间不能影响同一次写入。
func TestGiftCardWriteIdentity(t *testing.T) {
	a := giftcardmodel.Entry{Kind: "issue", CardID: "a", OperatorID: 1, Days: 60, Delta: 100, Reason: "赠送"}
	b := a
	b.BalanceAfter = 100
	if !sameWrite(&b, a) || sameWrite(nil, a) {
		t.Fatal("应复用原流水")
	}
	for _, mutate := range []func(*giftcardmodel.Entry){
		func(e *giftcardmodel.Entry) { e.CardID = "b" },
		func(e *giftcardmodel.Entry) { e.OperatorID++ },
		func(e *giftcardmodel.Entry) { e.Days++ },
		func(e *giftcardmodel.Entry) { e.Reason = "退款" },
		func(e *giftcardmodel.Entry) { e.Kind = "top_up" },
		func(e *giftcardmodel.Entry) { e.Delta++ },
	} {
		b := a
		mutate(&b)
		if sameWrite(&b, a) {
			t.Errorf("写入冲突未识别 %+v", b)
		}
	}
}
func TestGiftCardRejectsUnscopedSettlement(t *testing.T) {
	s := &Service{}
	if _, _, err := s.ChargeTx(t.Context(), nil, giftcardcontract.Settlement{}); err == nil {
		t.Fatal("无事务扣款")
	}
	if err := s.RefundTx(t.Context(), nil, giftcardcontract.Settlement{}); err == nil {
		t.Fatal("无事务退款")
	}
	if _, err := s.Account(t.Context(), "p", "s", 0); err == nil {
		t.Fatal("匿名账户可查卡")
	}
	cards, err := s.Choices(t.Context(), "p", "s", 0, "CNY", 1)
	if len(cards) != 0 || err != nil {
		t.Fatal("匿名访客可选卡")
	}
}
