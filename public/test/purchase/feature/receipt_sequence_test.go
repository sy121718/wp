package feature

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/test"
)

// TestReceiptReplaySequence 将乱序重复送达与独立的按请求去重账本逐步对照。
func TestReceiptReplaySequence(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SEQ", "验收仓", true)
	src := mustPurchaseSource(t, f, "SEQ", "序列供应商", purchaseenums.SourceTypeExternal)
	const capacity = 13
	// 每个候选用独立商品、订单和请求键，不能继承前一次重放的幂等记录。
	attempt := 0
	replay := func(ops []int) string {
		attempt++
		prefix := fmt.Sprintf("SEQ-%03d", attempt)
		p := mustProduct(t, f, prefix)
		v := f.firstVariant(t, p.ID)
		o := mustPurchaseOrder(t, f, prefix, src.ID, wh.ID, []purchasedto.PurchaseLineReq{purchaseLine(p, v, capacity, 5)})
		seen := map[int]string{}
		received := 0
		for _, k := range ops {
			qty := 1 + k%4
			r, err := receiveLine(t, f, o.ID, o.Lines[0].ID, qty, fmt.Sprintf("%s-%d", prefix, k))
			id, duplicate := seen[k]
			switch {
			case !duplicate && received == capacity:
				if !errors.Is(err, purchaseenums.Err(purchaseenums.ErrReceiptOrderDone)) {
					return "已收满仍接受新请求或拒绝原因不符"
				}
			case !duplicate && received+qty > capacity:
				if !errors.Is(err, purchaseenums.Err(purchaseenums.ErrReceiptOverReceive)) {
					return "超量收货未拒绝或拒绝原因不符"
				}
			case err != nil:
				return fmt.Sprintf("合法收货失败：%v", err)
			case r == nil || r.ID == "" || r.Idempotent != duplicate || duplicate && id != r.ID:
				return "幂等回执不符"
			case !duplicate:
				seen[k] = r.ID
				received += qty
			}
			if lineReceivedIn(t, f, o.Lines[0].ID) != received {
				return "订单行重复累计"
			}
			if f.stockQty(t, v.ID, wh.ID) != received {
				return "库存与唯一收货量不符"
			}
			if int(orderReceiptCount(t, f, o.ID)) != len(seen) {
				return "收货单数不符"
			}
			if int(countMovements(t, f, v.ID)) != len(seen) {
				return "库存流水数不符"
			}
		}
		return ""
	}
	for _, seed := range []uint64{49371, 5189, 61397, 74363} {
		rng := rand.New(rand.NewPCG(seed, 2))
		steps := []int{0, 1, 0, 2, 1}
		for range 40 {
			steps = append(steps, rng.IntN(16))
		}
		// 末尾补一件请求直至满单，再分别重放旧键、提交新键。
		steps = append(steps, 16, 20, 24, 0, 28)
		if problem := replay(steps); problem != "" {
			small := test.ShrinkSequence(steps, problem, 32, replay)
			t.Fatalf("%s seed=%d 缩减后请求序列=%v，原序列=%v", problem, seed, small, steps)
		}
	}
}
