package purchaseservice

import (
	"context"

	inventorycontract "go_wp/internal/module/inventory/contract"
)

var _ inventorycontract.InTransitReader = (*Service)(nil)

// InTransitBySKU 返回采购在途量（订购未到数量）——供库存预警引擎消费。
// 采购实现 inventory 的只读端口，不反向 import inventory 的任何 model/service。
func (s *Service) InTransitBySKU(ctx context.Context, projectID string, skuCodes []string) (
	[]*inventorycontract.InTransitLine, error) {
	if len(skuCodes) == 0 {
		return nil, nil
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, lerr := s.m.ListInTransitBySKU(ctx, pid, skuCodes)
	if lerr != nil {
		return nil, lerr
	}
	out := make([]*inventorycontract.InTransitLine, 0, len(rows))
	for _, r := range rows {
		out = append(out, &inventorycontract.InTransitLine{SKUCode: r.SKUCode, Quantity: r.Pending})
	}
	return out, nil
}
