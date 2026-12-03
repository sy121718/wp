package orderhttp

import (
	"context"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// orderFulfilHandle 承载阶段 E 的履约/售后/完结/设置写操作。
type orderFulfilHandle struct {
	svc orderFulfilService
}

// orderFulfilService 是本 handle 需要的能力子集。
type orderFulfilService interface {
	DispatchPackages(ctx context.Context, req *orderdto.DispatchPackagesReq) (*orderdto.DispatchPackagesResp, error)
	RefundNoReturn(ctx context.Context, req *orderdto.RefundNoReturnReq) error
	ReplaceOrderItem(ctx context.Context, req *orderdto.ReplaceItemReq) error
	FinishOrder(ctx context.Context, req *orderdto.FinishOrderReq) error
	Reship(ctx context.Context, req *orderdto.ReshipReq) error
	CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error
}

// DispatchPackages 运营分包推单（表单：每行订单项的包裹序号与件数）。
func (h *orderFulfilHandle) DispatchPackages(c *gin.Context) {
	form, err := binding.ParseForm[orderdto.DispatchPackagesForm](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req := form.ToReq()
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)
	if _, serr := h.svc.DispatchPackages(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

// RefundNoReturn 退款不退货（表单）。
func (h *orderFulfilHandle) RefundNoReturn(c *gin.Context) {
	req, err := binding.ParseForm[orderdto.RefundNoReturnReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)
	if serr := h.svc.RefundNoReturn(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

// ReplaceOrderItem 凭证换品（表单）。
func (h *orderFulfilHandle) ReplaceOrderItem(c *gin.Context) {
	form, err := binding.ParseForm[orderdto.ReplaceItemForm](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req := form.ToReq()
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)
	if serr := h.svc.ReplaceOrderItem(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

// FinishOrder 人工完结并冻结（表单）。
func (h *orderFulfilHandle) FinishOrder(c *gin.Context) {
	req, err := binding.ParseForm[orderdto.FinishOrderReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)
	if serr := h.svc.FinishOrder(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

// CreatePostAdjustment 完结后调整单（表单）。
func (h *orderFulfilHandle) CreatePostAdjustment(c *gin.Context) {
	req, err := binding.ParseForm[orderdto.PostAdjustmentReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	req.OperatorName = builtin.OperatorName(c)
	if serr := h.svc.CreatePostAdjustment(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}

// Reship 补发（表单：每行订单项 + 本包件数）。
func (h *orderFulfilHandle) Reship(c *gin.Context) {
	form, err := binding.ParseForm[orderdto.ReshipForm](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req := form.ToReq()
	if req == nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserID(c), builtin.OperatorName(c)
	if serr := h.svc.Reship(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	pageview.Success(c)
}
