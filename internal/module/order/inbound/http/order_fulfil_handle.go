package orderhttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// orderFulfilHandle 承载阶段 E 的履约/售后/完结/设置写操作。
type orderFulfilHandle struct {
	svc orderFulfilService
}

// orderFulfilService 是本 handle 需要的能力子集。
type orderFulfilService interface {
	DispatchPackages(ctx context.Context, req *orderdto.DispatchPackagesReq) (*orderdto.DispatchPackagesResp, error)
	ReplaceOrderItem(ctx context.Context, req *orderdto.ReplaceItemReq) error
	FinishOrder(ctx context.Context, req *orderdto.FinishOrderReq) error
	CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error
}

// DispatchPackages 运营分包推单（表单：每行订单项的包裹序号与件数）。
func (h *orderFulfilHandle) DispatchPackages(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DispatchPackagesForm](c)
	if err != nil {
		return err
	}

	req := form.ToReq()
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)

	ctx := c.Request().Context()
	_, err = h.svc.DispatchPackages(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// ReplaceOrderItem 凭证换品（表单）。
func (h *orderFulfilHandle) ReplaceOrderItem(c *web.Ctx) error {
	form, err := binding.Form[orderdto.ReplaceItemForm](c)
	if err != nil {
		return err
	}

	req := form.ToReq()
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)

	ctx := c.Request().Context()
	err = h.svc.ReplaceOrderItem(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// FinishOrder 人工完结并冻结（表单）。
func (h *orderFulfilHandle) FinishOrder(c *web.Ctx) error {
	req, err := binding.Form[orderdto.FinishOrderReq](c)
	if err != nil {
		return err
	}

	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)

	ctx := c.Request().Context()
	err = h.svc.FinishOrder(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// CreatePostAdjustment 完结后调整单（表单）。
func (h *orderFulfilHandle) CreatePostAdjustment(c *web.Ctx) error {
	req, err := binding.Form[orderdto.PostAdjustmentReq](c)
	if err != nil {
		return err
	}

	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	req.Kind = "fee"

	ctx := c.Request().Context()
	err = h.svc.CreatePostAdjustment(ctx, req)
	if err != nil {
		return err
	}

	return nil
}
