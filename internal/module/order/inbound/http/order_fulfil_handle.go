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
	DispatchPackageLines(ctx context.Context, form *orderdto.DispatchPackagesForm, operatorID uint64, operatorName string) error
	ReplaceOrderItem(ctx context.Context, form *orderdto.ReplaceItemForm, operatorID uint64, operatorName string) error
	FinishOrder(ctx context.Context, req *orderdto.FinishOrderReq) error
	CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error
}

// DispatchPackages 运营分包推单（表单：每行订单项的包裹序号与件数）。
func (h *orderFulfilHandle) DispatchPackages(c *web.Ctx) error {
	form, err := binding.Form[orderdto.DispatchPackagesForm](c)
	if err != nil {
		return err
	}
	return h.svc.DispatchPackageLines(c.Context(), form, builtin.CurrentUserID(c), builtin.OperatorName(c))
}

// ReplaceOrderItem 凭证换品（表单）。
func (h *orderFulfilHandle) ReplaceOrderItem(c *web.Ctx) error {
	form, err := binding.Form[orderdto.ReplaceItemForm](c)
	if err != nil {
		return err
	}
	return h.svc.ReplaceOrderItem(c.Context(), form, builtin.CurrentUserID(c), builtin.OperatorName(c))
}

// FinishOrder 人工完结并冻结（表单）。
func (h *orderFulfilHandle) FinishOrder(c *web.Ctx) error {
	req, err := binding.Form[orderdto.FinishOrderReq](c)
	if err != nil {
		return err
	}

	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)

	return h.svc.FinishOrder(c.Context(), req)
}

// CreatePostAdjustment 完结后调整单（表单）。
func (h *orderFulfilHandle) CreatePostAdjustment(c *web.Ctx) error {
	req, err := binding.Form[orderdto.PostAdjustmentReq](c)
	if err != nil {
		return err
	}

	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	req.Kind = "fee"

	return h.svc.CreatePostAdjustment(c.Context(), req)
}

func (h *orderFulfilHandle) ReplaceOrderItemCustom(c *web.Ctx) error {
	req, err := binding.Form[orderdto.ReplaceItemForm](c)
	if err != nil {
		return err
	}
	req.AllowCustomComposition = true
	return h.svc.ReplaceOrderItem(c.Context(), req, builtin.CurrentUserID(c), builtin.OperatorName(c))
}
