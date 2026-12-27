package orderhttp

import (
	"context"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type orderCostAdjustService interface {
	OrderCostAdjustDrawer(ctx context.Context, projectID string, orderID uint64, mode, sourceRef string) (*orderservice.OrderCostAdjustDrawerResp, error)
	OrderCostAdjustHistory(ctx context.Context, projectID string, orderID uint64) (*orderservice.OrderCostAdjustHistoryResp, error)
	CreateOrderCostAdjustment(ctx context.Context, req *orderservice.OrderCostAdjustReq) (*inventorycontract.CostAdjustmentItemResp, error)
	ReverseOrderOutbound(ctx context.Context, req *orderservice.ReverseOrderOutboundReq) (*inventorycontract.CostAdjustmentItemResp, error)
}

// OrderCostAdjustHandle 承载订单显式成本调整与发货冲销抽屉、历史片段及写操作（复用 /api/order/update POST 权限）。
type OrderCostAdjustHandle struct {
	svc orderCostAdjustService
}

// NewOrderCostAdjustHandle 构造订单显式成本调整与发货冲销控制器。
func NewOrderCostAdjustHandle(svc orderCostAdjustService) *OrderCostAdjustHandle {
	return &OrderCostAdjustHandle{svc: svc}
}

// OrderCostAdjustForm 渲染「显式成本调整」或「发货冲销」抽屉片段。
func (h *OrderCostAdjustHandle) OrderCostAdjustForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderservice.OrderCostAdjustQuery](c)
	if err != nil {
		return nil, err
	}
	orderID := orderQueryID(q.OrderID)
	projectID := strings.TrimSpace(q.Project)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return h.svc.OrderCostAdjustDrawer(c.Context(), projectID, orderID, q.Mode, q.SourceRef)
}

// OrderCostAdjustHistory 渲染订单详情页的显式成本调整与发货冲销历史片段。
func (h *OrderCostAdjustHandle) OrderCostAdjustHistory(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderservice.OrderCostAdjustQuery](c)
	if err != nil {
		return nil, err
	}
	orderID := orderQueryID(q.OrderID)
	projectID := strings.TrimSpace(q.Project)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return h.svc.OrderCostAdjustHistory(c.Context(), projectID, orderID)
}

// CreateOrderCostAdjustment 创建订单显式成本调整单（Action 协议）。
func (h *OrderCostAdjustHandle) CreateOrderCostAdjustment(c *web.Ctx) error {
	req, err := binding.Form[orderservice.OrderCostAdjustReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	_, err = h.svc.CreateOrderCostAdjustment(c.Context(), req)
	return err
}

// ReverseOrderOutbound 执行订单关联出库单的发货冲销（Action 协议）。
func (h *OrderCostAdjustHandle) ReverseOrderOutbound(c *web.Ctx) error {
	req, err := binding.Form[orderservice.ReverseOrderOutboundReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	_, err = h.svc.ReverseOrderOutbound(c.Context(), req)
	return err
}
