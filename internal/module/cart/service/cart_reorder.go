package cartservice

import (
	"context"
	"slices"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	projectcontract "go_wp/internal/module/project/contract"
)

// Reorder 将购物车补足到原单的购买数量，同一规格和套餐选项不会因重试累加。
// 先构造候选购物车并整车核价，全部通过才写快照并向浏览器签发新购物车。
func (s *Service) Reorder(ctx context.Context, req *cartdto.ReorderReq) (*cartdto.CartSnapshot, error) {
	site := SiteScopeFromContext(ctx).SiteID
	if req == nil || req.UserID == nil || *req.UserID == 0 || site == "" || s.features == nil || !s.features.Features(req.ProjectID, site).Has(projectcontract.FeatureReorder) {
		return nil, cartenums.SiteForbidden()
	}
	if s.isCatalogMode(ctx, req.ProjectID) {
		return nil, cartenums.SiteForbidden()
	}
	lines, err := s.orders.ReorderLines(ctx, req.ProjectID, site, *req.UserID, req.OrderID)
	if err != nil {
		return nil, err
	}
	payload, ok := s.codec.decode(req.Cookie)
	if !ok && req.Cookie != "" {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	desired := make(map[string]int, len(lines))
	for _, line := range lines {
		selections, e := cartSelections(&cartdto.CartAddReq{Selections: line.Selections})
		if e != nil || line.Quantity < 1 {
			return nil, cartenums.Err(cartenums.ErrReorderItems)
		}
		pos := slices.IndexFunc(payload.I, func(row cartPayloadLine) bool {
			return row.VariantID == line.VariantID && slices.Equal(row.Selections, selections)
		})
		if pos < 0 {
			if len(payload.I) >= maxCartLines {
				return nil, cartenums.Err(cartenums.ErrCartFull)
			}
			pos = len(payload.I)
			payload.I = append(payload.I, cartPayloadLine{LineID: uuid.NewString(), VariantID: line.VariantID, Selections: selections})
		}
		row := &payload.I[pos]
		if line.Quantity > maxLineQuantity-desired[row.LineID] {
			return nil, cartenums.Err(cartenums.ErrQuantityTooMany)
		}
		desired[row.LineID] += line.Quantity
		row.Quantity = max(row.Quantity, desired[row.LineID])
	}
	if len(desired) == 0 {
		return nil, cartenums.Err(cartenums.ErrReorderItems)
	}
	cookie, err := s.codec.encode(payload)
	if err != nil {
		return nil, err
	}
	if len(cookie) > maxCookieBytes {
		return nil, cartenums.Err(cartenums.ErrCartFull)
	}
	snap, err := s.snapshotOf(ctx, req.ProjectID, payload, cookie, req.UserID, false)
	if err != nil {
		return nil, err
	}
	for _, row := range snap.Items {
		if row.State != "purchasable" || !row.PriceValid || !row.AvailabilityKnown || row.Available == nil || row.Quantity > *row.Available {
			return nil, cartenums.Err(cartenums.ErrReorderItems)
		}
		delete(desired, row.LineID)
	}
	if !snap.CanCheckout || len(desired) > 0 {
		return nil, cartenums.Err(cartenums.ErrReorderItems)
	}
	s.recordCartSnapshot(ctx, req.ProjectID, req.VisitorKey, req.UserID, snap)
	return snap, nil
}
