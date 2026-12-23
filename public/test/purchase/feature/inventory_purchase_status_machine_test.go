package feature

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/facing"
)

func createDraftOrder(t *testing.T, f *purchaseFixture, code, sourceID, warehouseID string,
	lines []purchasedto.PurchaseLineReq) *purchasedto.PurchaseOrderResp {
	t.Helper()
	res, err := f.purchase.CreatePurchaseOrder(context.Background(), &purchasedto.CreatePurchaseOrderReq{
		ProjectID: f.projectID, Code: code, SourceID: sourceID, WarehouseID: warehouseID,
		AsDraft: true, Lines: lines,
	})
	if err != nil {
		t.Fatalf("建草稿采购单 %s 失败: %v", code, err)
	}
	if res.Status != purchaseenums.PurchaseStatusDraft {
		t.Fatalf("草稿单的状态应为 draft，实际 %q", res.Status)
	}
	return res
}

func statusAction(t *testing.T, f *purchaseFixture, orderID string,
	action func(context.Context, *purchasedto.PurchaseStatusReq) (*purchasedto.PurchaseOrderResp, error)) (
	*purchasedto.PurchaseOrderResp, error) {
	t.Helper()
	return action(context.Background(), &purchasedto.PurchaseStatusReq{ProjectID: f.projectID, ID: orderID})
}

func TestPurchaseDraftLifecycle(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	src := mustPurchaseSource(t, f, "EXT_A", "外部货源 A", purchaseenums.SourceTypeExternal)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)

	order := createDraftOrder(t, f, "PO-DRAFT-1", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 5, 2)})

	_, err := receiveLine(t, f, order.ID, order.Lines[0].ID, 1, "DRAFT-RECV-1")
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotReceivable)
	if got := lineReceivedIn(t, f, order.Lines[0].ID); got != 0 {
		t.Fatalf("被拒绝的收货不该改行数据，实际已收 %d", got)
	}
	if got := f.stockQty(t, v.ID, wh.ID); got != 0 {
		t.Fatalf("被拒绝的收货不该动库存，实际 %d", got)
	}

	placed, err := statusAction(t, f, order.ID, f.purchase.PlacePurchaseOrder)
	if err != nil {
		t.Fatalf("草稿下单失败: %v", err)
	}
	if placed.Status != purchaseenums.PurchaseStatusOrdered {
		t.Fatalf("下单后状态应为 ordered，实际 %q", placed.Status)
	}
	if got := purchaseStatusIn(t, f, order.ID); got != purchaseenums.PurchaseStatusOrdered {
		t.Fatalf("下单后列里应为 ordered，实际 %q", got)
	}

	_, err = statusAction(t, f, order.ID, f.purchase.PlacePurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotPlaceable)

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 2, "DRAFT-RECV-2")
	if got := f.stockQty(t, v.ID, wh.ID); got != 2 {
		t.Fatalf("下单后收货库存应为 2，实际 %d", got)
	}
	if got := purchaseStatusIn(t, f, order.ID); got != purchaseenums.PurchaseStatusPartial {
		t.Fatalf("部分到货后状态应为 partial，实际 %q", got)
	}
}

func TestPurchaseExceptionPausesReceipt(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	src := mustPurchaseSource(t, f, "EXT_A", "外部货源 A", purchaseenums.SourceTypeExternal)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)
	order := mustPurchaseOrder(t, f, "PO-EXC-1", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 4, 2)})

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 1, "EXC-RECV-1")
	marked, err := statusAction(t, f, order.ID, f.purchase.MarkPurchaseOrderException)
	if err != nil {
		t.Fatalf("标记异常失败: %v", err)
	}
	if marked.Status != purchaseenums.PurchaseStatusException {
		t.Fatalf("标记后状态应为 exception，实际 %q", marked.Status)
	}

	_, err = receiveLine(t, f, order.ID, order.Lines[0].ID, 1, "EXC-RECV-2")
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotReceivable)
	if got := lineReceivedIn(t, f, order.Lines[0].ID); got != 1 {
		t.Fatalf("异常期间收货不该改行数据，实际已收 %d", got)
	}

	resumed, err := statusAction(t, f, order.ID, f.purchase.ResumePurchaseOrder)
	if err != nil {
		t.Fatalf("解除异常失败: %v", err)
	}
	if resumed.Status != purchaseenums.PurchaseStatusPartial {
		t.Fatalf("解除异常后应按行推导为 partial，实际 %q", resumed.Status)
	}

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 3, "EXC-RECV-3")
	if got := purchaseStatusIn(t, f, order.ID); got != purchaseenums.PurchaseStatusReceived {
		t.Fatalf("收满后状态应为 received，实际 %q", got)
	}

	// 阶段 C：收满即自动冻结，取消应报「已冻结」。
	_, err = statusAction(t, f, order.ID, f.purchase.CancelPurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseOrderFrozen)

	// 阶段 C：收齐即自动完结并冻结，之后标异常必须被拒（录错走更正，质量退回走采购退货）。
	if _, e := statusAction(t, f, order.ID, f.purchase.MarkPurchaseOrderException); e == nil {
		t.Fatalf("已收齐冻结的采购单不应允许标记异常")
	}
	if _, e := statusAction(t, f, order.ID, f.purchase.CancelPurchaseOrder); e == nil {
		t.Fatalf("已收齐冻结的采购单不应允许取消")
	}
}

func TestPurchaseCancelMatrix(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	src := mustPurchaseSource(t, f, "EXT_A", "外部货源 A", purchaseenums.SourceTypeExternal)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)

	draft := createDraftOrder(t, f, "PO-CXL-DRAFT", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 1)})
	got, err := statusAction(t, f, draft.ID, f.purchase.CancelPurchaseOrder)
	if err != nil {
		t.Fatalf("草稿取消应允许: %v", err)
	}
	if got.Status != purchaseenums.PurchaseStatusCancelled {
		t.Fatalf("取消后状态应为 cancelled，实际 %q", got.Status)
	}

	ordered := mustPurchaseOrder(t, f, "PO-CXL-ORDERED", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 1)})
	if _, err = statusAction(t, f, ordered.ID, f.purchase.CancelPurchaseOrder); err != nil {
		t.Fatalf("已下单取消应允许: %v", err)
	}

	partial := mustPurchaseOrder(t, f, "PO-CXL-PARTIAL", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 1)})
	mustReceiveLine(t, f, partial.ID, partial.Lines[0].ID, 1, "CXL-PARTIAL-1")
	if _, err = statusAction(t, f, partial.ID, f.purchase.CancelPurchaseOrder); err != nil {
		t.Fatalf("部分到货取消应允许: %v", err)
	}

	full := mustPurchaseOrder(t, f, "PO-CXL-FULL", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 2, 1)})
	mustReceiveLine(t, f, full.ID, full.Lines[0].ID, 2, "CXL-FULL-1")
	// 阶段 C：收齐即自动冻结，取消应报「已冻结」。
	_, err = statusAction(t, f, full.ID, f.purchase.CancelPurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseOrderFrozen)

	closed := mustPurchaseOrder(t, f, "PO-CXL-CLOSED", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 5, 1)})
	mustReceiveLine(t, f, closed.ID, closed.Lines[0].ID, 1, "CXL-CLOSED-1")
	finished, ferr := statusAction(t, f, closed.ID, f.purchase.FinishPurchaseOrder)
	if ferr != nil {
		t.Fatalf("部分到货提前关单应允许: %v", ferr)
	}
	if finished.Status != purchaseenums.PurchaseStatusFinished {
		t.Fatalf("关单后状态应为 finished，实际 %q", finished.Status)
	}
	// 阶段 C：关单即完结冻结，取消先命中冻结守卫。
	_, err = statusAction(t, f, closed.ID, f.purchase.CancelPurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseOrderFrozen)

	_, err = receiveLine(t, f, closed.ID, closed.Lines[0].ID, 1, "CXL-CLOSED-2")
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotReceivable)
}

func TestPurchaseFinishRequiresReceived(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	src := mustPurchaseSource(t, f, "EXT_A", "外部货源 A", purchaseenums.SourceTypeExternal)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)

	order := mustPurchaseOrder(t, f, "PO-FIN-1", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 4, 1)})
	_, err := statusAction(t, f, order.ID, f.purchase.FinishPurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotFinishable)

	draft := createDraftOrder(t, f, "PO-FIN-DRAFT", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 4, 1)})
	_, err = statusAction(t, f, draft.ID, f.purchase.FinishPurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotFinishable)
	_, err = statusAction(t, f, draft.ID, f.purchase.MarkPurchaseOrderException)
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotExceptionable)

	_, err = statusAction(t, f, order.ID, f.purchase.ResumePurchaseOrder)
	purchaseErr(t, err, purchaseenums.ErrPurchaseStatusNotResumable)
}

// 混选正常、冻结和不存在的单据时，任何单据都不能被取消。
func TestPurchaseBulkCancelIsAtomic(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	warehouse := f.createWarehouse(t, "SZ", "苏州仓", true)
	source := mustPurchaseSource(t, f, "EXT_A", "外部货源 A", purchaseenums.SourceTypeExternal)
	product := mustProduct(t, f, "Tee")
	variant := f.firstVariant(t, product.ID)
	lines := []purchasedto.PurchaseLineReq{purchaseLine(product, variant, 1, 1)}
	first := mustPurchaseOrder(t, f, "PO-BULK-1", source.ID, warehouse.ID, lines)
	second := mustPurchaseOrder(t, f, "PO-BULK-2", source.ID, warehouse.ID, lines)
	frozen := mustPurchaseOrder(t, f, "PO-BULK-3", source.ID, warehouse.ID, lines)
	mustReceiveLine(t, f, frozen.ID, frozen.Lines[0].ID, 1, "BULK-FREEZE")
	missing := "00000000-0000-0000-0000-000000000099"
	cancel := func(ids ...string) error {
		return f.purchase.BulkCancelPurchaseOrders(t.Context(), &purchasedto.PurchaseBulkCancelReq{
			ProjectID: f.projectID, IDs: ids, Remark: "采购取消测试",
		})
	}
	err := cancel(first.ID, frozen.ID, missing)
	var blocked facing.BlockedError
	if status, _ := facing.StatusOf(err); status != http.StatusConflict || !errors.As(err, &blocked) {
		t.Fatalf("期望整批冲突并返回拒绝项，实际 status=%d err=%v", status, err)
	}
	items := make(map[string]facing.BlockedItem)
	for _, item := range blocked.BlockedItems() {
		items[item.ID] = item
	}
	if len(items) != 2 || items[frozen.ID].Name != frozen.Code || items[frozen.ID].ReasonKey != purchaseenums.ErrPurchaseOrderFrozen || items[missing].ReasonKey != purchaseenums.ErrPurchaseOrderNotFound {
		t.Fatalf("拒绝明细不匹配：%+v", items)
	}
	if got := purchaseStatusIn(t, f, first.ID); got != purchaseenums.PurchaseStatusOrdered {
		t.Fatalf("混合批次改动了有效单：%s", got)
	}
	if err := cancel(second.ID, first.ID, first.ID); err != nil {
		t.Fatalf("有效批次应全部取消：%v", err)
	}
	for _, id := range []string{first.ID, second.ID} {
		if got := purchaseStatusIn(t, f, id); got != purchaseenums.PurchaseStatusCancelled {
			t.Errorf("采购单 %s 未取消：%s", id, got)
		}
	}

	t.Run("反序提交保持一致", func(t *testing.T) {
		third := mustPurchaseOrder(t, f, "PO-BULK-4", source.ID, warehouse.ID, lines)
		fourth := mustPurchaseOrder(t, f, "PO-BULK-5", source.ID, warehouse.ID, lines)
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, ids := range [][]string{{third.ID, fourth.ID}, {fourth.ID, third.ID}} {
			go func() {
				<-start
				results <- f.purchase.BulkCancelPurchaseOrders(ctx, &purchasedto.PurchaseBulkCancelReq{ProjectID: f.projectID, IDs: ids})
			}()
		}
		close(start)
		var succeeded, rejected int
		for range 2 {
			err := <-results
			status, _ := facing.StatusOf(err)
			switch {
			case err == nil:
				succeeded++
			case status == http.StatusConflict:
				rejected++
			default:
				t.Errorf("反序批次应成功或返回业务冲突，实际 %v", err)
			}
		}
		if succeeded != 1 || rejected != 1 {
			t.Fatalf("应只有一个批次成功，实际成功 %d、冲突 %d", succeeded, rejected)
		}
	})

}
