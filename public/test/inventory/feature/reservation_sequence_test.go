package feature

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/test"
)

// 一个正数表示预占，负数表示释放。两种商品独立记账；任一行失败时两边都不动。
func TestReservationSequence(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		t.Fatal("未建立库存夹具")
	}
	wh := f.createWarehouse(t, "MODEL", "序列仓", true)
	// 保留原序号，让缩减后的操作仍按原来的顺序拆行和翻转商品。
	type operation struct {
		index int
		delta [2]int
	}
	attempt := 0
	replay := func(steps []operation) string {
		attempt++
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		capacity := [2]int{13, 7}
		var ids [2]string
		for i, n := range capacity {
			p := mustProduct(t, f, fmt.Sprintf("序列商品%d-%d", attempt, i))
			v := f.firstVariant(t, p.ID)
			ids[i] = v.ID
			changeIn(t, f, p, v, wh.ID, n, "purchase_in")
		}
		before := f.movementCount(t)
		pool, err := f.db.DB()
		if err != nil {
			t.Fatal(err)
		}
		baseline := pool.Stats().InUse
		var reserved [2]int
		for _, step := range steps {
			delta := step.delta
			want := reserved
			var wantErr error
			req := &inventorydto.ReserveStockReq{ProjectID: f.projectID, SourceType: "order", SourceRef: "SO-model"}
			apply := f.inventory.ReserveStock
			if delta[0] < 0 {
				apply = f.inventory.ReleaseStock
			}
			for k := range ids {
				i := (k + step.index) % 2
				want[i] += delta[i]
				qty := delta[i]
				if qty < 0 {
					qty = -qty
				}
				if want[i] < 0 {
					wantErr = inventoryenums.Err(inventoryenums.ErrReserveUnderflow)
				}
				if want[i] > capacity[i] {
					wantErr = inventoryenums.Err(inventoryenums.ErrStockInsufficient)
				}
				line := inventorydto.ReserveStockLine{VariantID: ids[i], WarehouseID: wh.ID, Quantity: qty}
				if step.index%3 == 0 && qty > 1 {
					line.Quantity = 1
					req.Lines = append(req.Lines, line)
					line.Quantity = qty - 1
				}
				req.Lines = append(req.Lines, line)
			}

			res, err := apply(ctx, req)
			if !errors.Is(err, wantErr) {
				return fmt.Sprintf("预期错误 %v，实际 %v", wantErr, err)
			}
			if wantErr == nil {
				reserved = want
				if res == nil || len(res.Lines) != 2 {
					return "同一库存重复行必须合并"
				}
				seen := map[string]bool{}
				for _, line := range res.Lines {
					i := 0
					if line.VariantID == ids[1] {
						i = 1
					}
					if seen[line.VariantID] || line.VariantID != ids[i] || line.WarehouseID != wh.ID || line.Delta != delta[i] || line.ReservedQuantity != reserved[i] || line.Quantity != capacity[i] || line.AvailableQuantity != capacity[i]-reserved[i] {
						return "返回行与独立账本不符"
					}
					seen[line.VariantID] = true
				}
			}
			for i, id := range ids {
				if got := f.stockReserved(t, id, wh.ID); got != reserved[i] {
					return fmt.Sprintf("商品 %d 预占不符", i)
				}
				if got := f.stockQty(t, id, wh.ID); got != capacity[i] {
					return fmt.Sprintf("商品 %d 在库不符", i)
				}
			}
			if got := f.movementCount(t); got != before {
				return "预占或释放改变了出入库流水"
			}
			if n := pool.Stats().InUse; n != baseline {
				t.Fatalf("已结束事务仍持有连接：%d → %d", baseline, n)
			}
		}
		return ""
	}
	for _, seed := range []uint64{85319, 4817, 73931, 90667} {
		rng := rand.New(rand.NewPCG(seed, 1))
		deltas := [][2]int{{13, 7}, {-1, -8}, {-13, -7}, {1, 8}, {14, 1}, {5, 3}, {-5, -3}}
		for range 75 {
			sign := 1 - 2*rng.IntN(2)
			deltas = append(deltas, [2]int{sign * (1 + rng.IntN(6)), sign * (1 + rng.IntN(4))})
		}
		steps := make([]operation, len(deltas))
		for i, d := range deltas {
			steps[i] = operation{i, d}
		}
		if problem := replay(steps); problem != "" {
			small := test.ShrinkSequence(steps, problem, 32, replay)
			t.Fatalf("%s seed=%d 缩减后操作=%v", problem, seed, small)
		}
	}
}
