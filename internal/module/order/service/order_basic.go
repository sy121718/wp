package orderservice

import (
	"context"
	"strings"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/utils"
)

var _ ordercontract.BasicOrderReader = (*Service)(nil)

// GetBasic 返回单条订单的轻量基础投影。
func (s *Service) GetBasic(ctx context.Context, projectID string, id uint64) (*orderdto.OrderBasic, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if id == 0 {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	row, err := s.orders.GetBasic(ctx, pid, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return orderEntityToBasic(row), nil
}

// ByIDs 批量读取订单轻量基础投影（空切片早退、去重、500 分片），按 orderID 建 map。
func (s *Service) ByIDs(ctx context.Context, projectID string, ids []uint64) (map[uint64]*orderdto.OrderBasic, error) {
	out := make(map[uint64]*orderdto.OrderBasic)
	if len(ids) == 0 {
		return out, nil
	}
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	rows, err := s.orders.ListBasicByIDs(ctx, pid, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		b := orderEntityToBasic(r)
		out[b.ID] = b
	}
	return out, nil
}

// ListAllBasic 按范围条件与安全上限读取订单轻量基础投影（不走假分页）。
func (s *Service) ListAllBasic(ctx context.Context, projectID string, filter orderdto.OrderBasicFilter) ([]*orderdto.OrderBasic, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	rows, err := s.orders.ListAllBasic(ctx, pid, filter.Status, filter.Statuses, filter.CreatedFrom, filter.CreatedTo, filter.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]*orderdto.OrderBasic, 0, len(rows))
	for _, r := range rows {
		out = append(out, orderEntityToBasic(r))
	}
	return out, nil
}

func orderEntityToBasic(e *ordermodel.OrderEntity) *orderdto.OrderBasic {
	if e == nil {
		return nil
	}
	return &orderdto.OrderBasic{
		ID:                e.ID,
		ProjectID:         e.ProjectID,
		OrderNo:           e.OrderNo,
		Status:            e.Status,
		FulfillmentStatus: e.FulfillmentStatus,
		Currency:          e.Currency,
		Subtotal:          e.Subtotal,
		Total:             e.Total,
		BaseTotal:         e.BaseTotal,
		UserID:            e.UserID,
		CustomerEmail:     e.CustomerEmail,
		CustomerName:      e.CustomerName,
		CreateTime:        utils.NewJSONTime(e.CreateTime),
	}
}
