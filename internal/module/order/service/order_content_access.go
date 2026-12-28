package orderservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"time"

	"gorm.io/gorm"

	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

// ContentPurchasesTx 仅返回本次涉及商品的有效购买时点；不以访客邮箱或跨站消费授予。
func (s *Service) ContentPurchasesTx(ctx context.Context, tx *gorm.DB, project, site string, user uint64, products []string, asOf time.Time) (map[string][]time.Time, error) {
	if tx == nil || project == "" || site == "" || user == 0 || asOf.IsZero() {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	result := make(map[string][]time.Time)
	if len(products) == 0 {
		return result, nil
	}
	rows, err := s.orders.ContentPurchasesTx(ctx, tx, project, site, user, int64(projectcontract.FeatureMemberContent), products, ordermodel.DefaultSalesStatuses, asOf)
	if err != nil {
		return nil, err
	}
	for _, p := range rows {
		result[p.ProductID] = append(result[p.ProductID], p.PaidAt)
	}
	return result, nil
}
