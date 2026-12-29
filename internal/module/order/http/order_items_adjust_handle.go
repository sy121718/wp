package orderhttp

import (
	"context"
	"strings"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type orderItemsAdjustService interface {
	OrderItemsAdjustDrawer(ctx context.Context, projectID string, orderID uint64) (*orderdto.OrderItemsAdjustDrawerResp, error)
	AdjustOrderItems(ctx context.Context, req *orderdto.AdjustOrderItemsReq) error
}

// OrderItemsAdjustHandle 承载待发货 / 部分发货订单商品明细编辑抽屉与写入接口。
type OrderItemsAdjustHandle struct {
	svc orderItemsAdjustService
}

// NewOrderItemsAdjustHandle 构造商品明细编辑控制器。
func NewOrderItemsAdjustHandle(svc orderItemsAdjustService) *OrderItemsAdjustHandle {
	return &OrderItemsAdjustHandle{svc: svc}
}

// OrderItemsAdjustForm 渲染「编辑商品明细」抽屉片段。
func (h *OrderItemsAdjustHandle) OrderItemsAdjustForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	orderID := orderQueryID(q.OrderID)
	projectID := strings.TrimSpace(q.Project)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return h.svc.OrderItemsAdjustDrawer(c.Context(), projectID, orderID)
}

// AdjustOrderItems 接收 JSON 商品明细变更，执行净预占调整、未发包作废与金额重算（Action 协议）。
func (h *OrderItemsAdjustHandle) AdjustOrderItems(c *web.Ctx) error {
	req, err := binding.JSON[orderdto.AdjustOrderItemsReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	return h.svc.AdjustOrderItems(c.Context(), req)
}

func (h *OrderItemsAdjustHandle) AdjustOrderItemsCustom(c *web.Ctx) error {
	req, err := binding.JSON[orderdto.AdjustOrderItemsReq](c)
	if err != nil {
		return err
	}
	req.AllowCustomComposition = true
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	return h.svc.AdjustOrderItems(c.Context(), req)
}
