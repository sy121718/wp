package orderhttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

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

func (h *PublicHandle) VisitorList(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.VisitorOrderListReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ListVisitorOrders(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
func (h *PublicHandle) VisitorDetail(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.GetVisitorOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
func (h *PublicHandle) VisitorReturnable(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ReturnableOfOrder(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
func (h *PublicHandle) VisitorReturns(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[orderdto.VisitorReturnListReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ListVisitorReturns(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
func (h *PublicHandle) VisitorRequestReturn(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[orderdto.ReturnRequestReq](c)
	if err != nil {
		return nil, err
	}
	if !enforceVisitorSiteProject(c, &req.ProjectID) {
		return nil, response.ErrHandled
	}
	req.UserID = visitorOrderUserID(c)
	req.IPAddress = c.ClientIP()
	data, err := h.svc.RequestReturn(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	// 同一笔退货事务，界面只回申请单号与已记录的申请退款金额。
	if pageview.IsFragment(c) {
		return c.BareView("fragments/site_order_return_receipt.html", map[string]any{"ReturnNo": data.ReturnNo, "RefundAmount": data.RefundAmount}), nil
	}
	return web.OK(data), nil
}
func visitorOrderUserID(c *web.Ctx) uint64 {
	value, _ := c.Get(usercontract.VisitorContextKey)
	id, _ := value.(uint64)
	return id
}
