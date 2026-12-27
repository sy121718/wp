package cartservice

import (
	"context"
	"errors"
	productcontract "go_wp/internal/module/product/contract"
	"gorm.io/gorm"
	"testing"
)

type stubShippingProduct struct {
	snaps []*productcontract.VariantSnapshot
	err   error
	calls int
}

func (s *stubShippingProduct) VariantSnapshots(_ context.Context, _ []string, _ string) (list []*productcontract.VariantSnapshot, err error) {
	s.calls++
	return s.snaps, s.err
}

func (s *stubShippingProduct) VariantSKUCodes(context.Context, string, []string) (map[string]string, error) {
	return nil, nil
}

func (p *stubShippingProduct) QuotePurchaseLines(ctx context.Context, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return cartTestPurchaseQuote(ctx, p, scope, lines)
}
func (p *stubShippingProduct) QuotePurchaseLinesTx(ctx context.Context, _ *gorm.DB, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return cartTestPurchaseQuote(ctx, p, scope, lines)
}

// cartTestPurchaseQuote 仅给旧用例的固定价夹具适配新契约；阶梯与套餐由真实商品服务的独立链路测试覆盖。
func cartTestPurchaseQuote(ctx context.Context, p productcontract.VariantSnapshotPort, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	ids := []string{}
	for _, l := range lines {
		ids = append(ids, l.VariantID)
	}
	snaps, err := p.VariantSnapshots(ctx, ids, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	byID := map[string]*productcontract.VariantSnapshot{}
	for _, sn := range snaps {
		byID[sn.VariantID] = sn
	}
	out := &productcontract.PurchaseQuote{}
	for _, l := range lines {
		sn := byID[l.VariantID]
		if sn == nil {
			return nil, errors.New("variant missing")
		}
		total := sn.Price * int64(l.Quantity)
		out.Subtotal += total
		out.Lines = append(out.Lines, &productcontract.PurchaseLineQuote{State: "purchasable", PriceValid: true, CanChangeQuantity: true, LineID: l.LineID, Quantity: l.Quantity, UnitPrice: sn.Price, LineTotal: total, Variant: sn, Snapshot: productcontract.PurchaseSnapshot{Version: 1, BaseUnitPrice: sn.Price, UnitPrice: sn.Price, MinimumQuantity: 1}})
	}
	return out, nil
}

func TestCartQuotePropagatesPriceFailure(t *testing.T) {
	failure := errors.New("db down")
	svc := &Service{product: &stubShippingProduct{err: failure}}
	if _, err := svc.quoteCartLines(t.Context(), "p-1", []cartPayloadLine{{VariantID: "v1", Quantity: 2}}); !errors.Is(err, failure) {
		t.Fatalf("商品读取失败未透传: %v", err)
	}
}
