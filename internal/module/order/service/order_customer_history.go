package orderservice

import (
	"context"
	"go_wp/pkg/pagination"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/utils"
)

// CustomerOrderHistory 交该订单所属客户在本工程内的历史订单摘要（最多 6 单）。
// 有登录用户 id 时按 user_id 关联，否则按下单邮箱精确关联；两者都没有时返回 nil。
func (s *Service) CustomerOrderHistory(ctx context.Context, projectID string, head *orderdto.OrderResp) (*orderdto.CustomerOrderHistoryResp, error) {
	if head == nil {
		return nil, nil
	}
	f := ordermodel.OrderFilter{ProjectID: projectID}
	matchedBy := ""
	if head.UserID != nil && *head.UserID > 0 {
		uid := *head.UserID
		f.UserID = &uid
		matchedBy = "user"
	} else if em := strings.TrimSpace(head.CustomerEmail); em != "" {
		f.CustomerEmail = em
		matchedBy = "email"
	} else {
		return nil, nil
	}
	rows, total, err := s.orders.List(ctx, f, pagination.ByOffset(0, 6))
	if err != nil {
		return nil, err
	}
	out := &orderdto.CustomerOrderHistoryResp{
		MatchedBy: matchedBy, OrderCount: total,
		RecentOrders: make([]*orderdto.CustomerOrderBriefResp, 0, len(rows)),
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		out.RecentOrders = append(out.RecentOrders, &orderdto.CustomerOrderBriefResp{
			ID: r.ID, OrderNo: r.OrderNo, Status: r.Status, Total: r.Total,
			Currency: r.Currency, CreateTime: utils.NewJSONTime(r.CreateTime),
		})
	}
	return out, nil
}
