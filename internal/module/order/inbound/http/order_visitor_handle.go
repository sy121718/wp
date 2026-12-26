package orderhttp

import (
	orderenums "go_wp/internal/module/order/enums"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web/actor"

	"go_wp/pkg/web"
)

func enforceVisitorSiteProject(c *web.Ctx, projectID *string) bool {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if strings.TrimSpace(*projectID) != "" && *projectID != trustedProjectID {
			c.AbortWithStatus(http.StatusForbidden)
			return false
		}
		*projectID = trustedProjectID
	}
	return true
}

type PublicHandle struct {
	svc ordercontract.VisitorOrderPort
}

func NewPublicHandle(svc ordercontract.VisitorOrderPort) *PublicHandle {
	return &PublicHandle{svc: svc}
}

func (h *PublicHandle) VisitorList(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.VisitorOrderListReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = actor.VisitorID(c.Request().Context())
	ctx := c.Request().Context()
	data, err := h.svc.ListVisitorOrders(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}
func (h *PublicHandle) VisitorDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = actor.VisitorID(c.Request().Context())
	ctx := c.Request().Context()
	data, err := h.svc.GetVisitorOrder(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}
func (h *PublicHandle) VisitorReturnable(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = actor.VisitorID(c.Request().Context())
	ctx := c.Request().Context()
	data, err := h.svc.ReturnableOfOrder(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}
func (h *PublicHandle) VisitorReturns(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.VisitorReturnListReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = actor.VisitorID(c.Request().Context())
	ctx := c.Request().Context()
	data, err := h.svc.ListVisitorReturns(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func returnFromForm(r *orderdto.ReturnFormReq) (*orderdto.ReturnRequestReq, error) {
	if r.Items == nil {
		if len(r.ItemIDs) != len(r.Quantities) {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		for i, raw := range r.ItemIDs {
			id, idErr := strconv.ParseUint(raw, 10, 64)
			quantity, qtyErr := strconv.Atoi(r.Quantities[i])
			if idErr != nil || qtyErr != nil {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			r.Items = append(r.Items, orderdto.ReturnItemReq{OrderItemID: id, Quantity: quantity})
		}
	}
	return &r.ReturnRequestReq, nil
}
func (h *PublicHandle) VisitorRequestReturn(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := returnFromForm(form)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = actor.VisitorID(c.Request().Context())
	req.IPAddress = c.ClientIP()
	data, err := h.svc.RequestReturn(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	// 同一笔退货事务，界面只回申请单号与已记录的申请退款金额。
	if pageview.IsFragment(c) {
		return c.BareView("site/order_return_receipt.html", map[string]any{"ReturnNo": data.ReturnNo, "RefundAmount": data.RefundAmount}), nil
	}
	return web.OK(data), nil
}
