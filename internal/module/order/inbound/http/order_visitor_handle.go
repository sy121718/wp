package orderhttp

import (
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

type PublicHandle struct {
	svc ordercontract.VisitorOrderPort
}

func NewPublicHandle(svc ordercontract.VisitorOrderPort) *PublicHandle {
	return &PublicHandle{svc: svc}
}

func (h *PublicHandle) VisitorList(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.VisitorOrderListReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ListVisitorOrders(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	response.Success(c, data)
}
func (h *PublicHandle) VisitorDetail(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.GetVisitorOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	response.Success(c, data)
}
func (h *PublicHandle) VisitorReturnable(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.VisitorOrderDetailReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ReturnableOfOrder(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	response.Success(c, data)
}
func (h *PublicHandle) VisitorReturns(c *gin.Context) {
	req, err := binding.ParseQuery[orderdto.VisitorReturnListReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	req.UserID = visitorOrderUserID(c)
	data, err := h.svc.ListVisitorReturns(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	response.Success(c, data)
}
func (h *PublicHandle) VisitorRequestReturn(c *gin.Context) {
	req, err := binding.ParseForm[orderdto.ReturnRequestReq](c)
	if err != nil {
		pageview.FailParam(c, "order")
		return
	}
	req.UserID = visitorOrderUserID(c)
	req.IPAddress = c.ClientIP()
	data, err := h.svc.RequestReturn(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "order", err)
		return
	}
	// 同一笔退货事务，界面只回申请单号与已记录的申请退款金额。
	if pageview.IsFragment(c) {
		pageview.RenderBare(c, "fragments/site_order_return_receipt.html", gin.H{"ReturnNo": data.ReturnNo, "RefundAmount": data.RefundAmount})
		return
	}
	response.Success(c, data)
}
func visitorOrderUserID(c *gin.Context) uint64 {
	value, _ := c.Get(usercontract.VisitorContextKey)
	id, _ := value.(uint64)
	return id
}
