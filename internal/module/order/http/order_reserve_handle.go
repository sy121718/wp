package orderhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// OrderReserveDrawer 渲染订单预占异常处理抽屉（GET Fragment，复用 /api/order/update POST 权限）。
func (h *Handle) OrderReserveDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderReserveDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	orderID := orderQueryID(q.OrderID)
	if orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	return h.svc.OrderReserveDrawerData(c.Context(), q.Project, orderID)
}

// RetryOrderReserve 对库存预占异常订单执行一键重试预占（POST Action，复用 /api/order/update POST 权限）。
func (h *Handle) RetryOrderReserve(c *web.Ctx) error {
	req, err := binding.Form[orderdto.RetryOrderReserveReq](c)
	if err != nil {
		return err
	}

	operatorID, operatorName := operatorFromContext(c)
	return h.svc.RetryReserve(c.Context(), req.ProjectID, req.OrderID, operatorID, operatorName)
}
