package orderservice

import (
	"context"

	"github.com/google/uuid"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

func (s *Service) visitorOrderAtSite(ctx context.Context, project, site string, user, id uint64) (*ordermodel.OrderEntity, error) {
	if user == 0 || id == 0 || uuid.Validate(project) != nil || uuid.Validate(site) != nil {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	head, err := s.orders.GetByIDForUser(ctx, project, id, user)
	if err != nil {
		return nil, err
	}
	if head == nil || ptrString(head.SourceSiteID) != site {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return head, nil
}

func (s *Service) VisitorOrderTools(ctx context.Context, req *orderdto.VisitorOrderToolsReq) (*orderdto.VisitorOrderToolsResp, error) {
	if req == nil || req.SiteID == "" {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	enabled := s.enabledFeatures(req.ProjectID, req.SiteID)
	tracking := req.Tracking && enabled.Has(projectcontract.FeatureOrderTracking)
	reorder := req.Reorder && req.SalesMode != "showcase" && enabled.Has(projectcontract.FeatureReorder)
	if !tracking && !reorder {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	head, err := s.visitorOrderAtSite(ctx, req.ProjectID, req.SiteID, req.UserID, req.OrderID)
	if err != nil {
		return nil, err
	}
	out := &orderdto.VisitorOrderToolsResp{ProjectID: head.ProjectID, OrderID: head.ID, CanReorder: reorder && head.Status == ordermodel.OrderStatusCompleted, Tracking: tracking}
	if tracking {
		events, err := s.orders.TrackingHistory(ctx, req.ProjectID, head.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			out.Events = append(out.Events, orderdto.VisitorParcelEventResp{TrackingNo: e.TrackingNo, CarrierName: e.CarrierName, Status: e.Status, Location: e.Location, OccurredAt: e.OccurredAt.UTC()})
		}
	}
	return out, nil
}

// ReorderLines 在提交时重新核实本人、本站及订单状态。只交付购买意图，当前价格、库存及套餐约束由购物车批量重算。
func (s *Service) ReorderLines(ctx context.Context, project, site string, user, id uint64) ([]productcontract.PurchaseLineReq, error) {
	if site == "" || !s.enabledFeatures(project, site).Has(projectcontract.FeatureReorder) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	head, err := s.visitorOrderAtSite(ctx, project, site, user, id)
	if err != nil {
		return nil, err
	}
	if head.Status != ordermodel.OrderStatusCompleted {
		return nil, orderenums.Err(orderenums.ErrReorder)
	}
	items, err := s.items.ListByOrderID(ctx, head.ID)
	if err != nil {
		return nil, err
	}
	var lines []productcontract.PurchaseLineReq
	for _, item := range items {
		if item.IsReship || item.ParentItemID != nil || item.UnitPrice <= 0 || item.LineTotal <= 0 {
			continue
		}
		quantity := item.Quantity
		if len(item.DiscountSnapshot) > 0 || item.RuleDiscount > 0 {
			var discount orderdto.DiscountLineSnapshot
			if json.Unmarshal(item.DiscountSnapshot, &discount) != nil || item.RuleDiscount > 0 && len(discount.Rules) == 0 {
				return nil, orderenums.Err(orderenums.ErrReorder)
			}
			// 多重全免动作可能落到同一件，旧快照或售后变更数量也无法可靠复原。
			for _, rule := range discount.Rules {
				if rule.Kind != "bogo" {
					continue
				}
				if rule.FreeQuantity == nil || *rule.FreeQuantity < 0 || *rule.FreeQuantity > item.Quantity || discount.Quantity != item.Quantity || discount.UnitPrice != item.UnitPrice || quantity != item.Quantity && *rule.FreeQuantity > 0 {
					return nil, orderenums.Err(orderenums.ErrReorder)
				}
				quantity -= *rule.FreeQuantity
			}
		}
		if quantity <= 0 {
			continue
		}
		var snap productcontract.PurchaseSnapshot
		if len(item.PurchaseSnapshot) > 0 && json.Unmarshal(item.PurchaseSnapshot, &snap) != nil {
			return nil, orderenums.Err(orderenums.ErrReorder)
		}
		if len(snap.ManualSKULines) > 0 || uuid.Validate(item.VariantID) != nil {
			return nil, orderenums.Err(orderenums.ErrReorder)
		}
		line := productcontract.PurchaseLineReq{VariantID: item.VariantID, Quantity: quantity}
		for _, sel := range snap.Selections {
			line.Selections = append(line.Selections, productcontract.PurchaseSelectionReq{ItemID: sel.ItemID, VariantID: sel.VariantID, Quantity: sel.Quantity})
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil, orderenums.Err(orderenums.ErrReorder)
	}
	return lines, nil
}
