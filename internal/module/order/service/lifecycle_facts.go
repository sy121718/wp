package orderservice

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

func (s *Service) GetLifecycleOrder(ctx context.Context, project, site string, id, user uint64) (*orderdto.LifecycleOrder, error) {
	if user == 0 || site == "" || id == 0 {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	var out *orderdto.LifecycleOrder
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, project); err != nil {
			return err
		}
		ctx := database.WithTxCtx(tx.Statement.Context, tx, project)
		fact, err := s.orders.GetBenefitFactTx(ctx, tx, project, id)
		if err != nil {
			return err
		}
		if fact == nil || fact.SourceSiteID != site || fact.AuthenticatedUserID != user {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		head, err := s.orders.GetByID(ctx, id, project)
		if err != nil {
			return err
		}
		if head == nil || head.SourceSiteID == nil || *head.SourceSiteID != site {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		items, err := s.items.ListByOrderID(ctx, id)
		if err != nil {
			return err
		}
		out = &orderdto.LifecycleOrder{ID: id, ProjectID: project, SiteID: site, UserID: user, OrderNo: head.OrderNo, Status: head.Status, Currency: head.Currency, Total: head.Total, PaidAt: head.PaidAt, CustomerEmail: head.CustomerEmail, CustomerName: head.CustomerName, CustomerPhone: head.CustomerPhone,
			Shipping: orderdto.OrderAddress{Name: head.ShipName, Phone: head.ShipPhone, Province: head.ShipProvince, City: head.ShipCity, District: head.ShipDistrict, Address: head.ShipAddress, Zip: head.ShipZip, Country: head.ShipCountry}}
		for _, item := range items {
			var snap productcontract.PurchaseSnapshot
			if err := json.Unmarshal(item.PurchaseSnapshot, &snap); err != nil {
				return err
			}
			line := orderdto.LifecycleOrderItem{ID: item.ID, Name: item.ProductName, Purchase: orderdto.OrderItemReq{VariantID: item.VariantID, Quantity: item.Quantity}, Reorderable: snap.CompositionSource != "manual_composition" && !item.IsReship}
			for _, selection := range snap.Selections {
				line.Purchase.Selections = append(line.Purchase.Selections, productcontract.PurchaseSelectionReq{ItemID: selection.ItemID, VariantID: selection.VariantID, Quantity: selection.Quantity})
			}
			out.Items = append(out.Items, line)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
func (s *Service) ListLifecycleSourceItems(ctx context.Context, project, site string, user uint64) ([]orderdto.LifecycleSourceItem, error) {
	if user == 0 || site == "" {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	rows, err := s.orders.ListLifecycleSourceItems(ctx, project, site, user)
	if err != nil {
		return nil, err
	}
	out := make([]orderdto.LifecycleSourceItem, len(rows))
	for i, row := range rows {
		out[i] = orderdto.LifecycleSourceItem(row)
	}
	return out, nil
}
func (s *Service) LifecycleStatuses(ctx context.Context, project, site string, ids []uint64) ([]orderdto.LifecycleStatus, error) {
	if len(ids) > 400 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	rows, err := s.orders.LifecycleStatuses(ctx, project, site, ids)
	if err != nil {
		return nil, err
	}
	out := make([]orderdto.LifecycleStatus, len(rows))
	for i, row := range rows {
		out[i] = orderdto.LifecycleStatus(row)
	}
	return out, nil
}
