package orderhttp

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type orderOpenAPIHandle struct {
	svc ordercontract.OrderService
}

func parseOrderUintID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	return id, nil
}

func (h *orderOpenAPIHandle) ListOrders(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ListOrderReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.ListOrders(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) execGetOrder(ctx context.Context, rawID string, q *orderdto.OpenAPIOrderProjectQuery, scope string) (any, bool, error) {
	id, err := parseOrderUintID(rawID)
	if err != nil {
		return nil, true, err
	}
	projectID := strings.TrimSpace(q.ProjectID)
	if scope != "" && projectID != "" && projectID != scope {
		return nil, false, nil
	}
	if projectID == "" {
		projectID = scope
	}
	res, err := h.svc.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: projectID, OrderID: id})
	if err != nil {
		return nil, true, err
	}
	if scope != "" && res.Head != nil && res.Head.ProjectID != scope {
		return nil, false, nil
	}
	return res, true, nil
}

func (h *orderOpenAPIHandle) GetOrder(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OpenAPIOrderProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	res, allowed, err := h.execGetOrder(c.Request().Context(), c.Param("id"), q, mw.OpenAPIProjectScope(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) loadOrderWithScope(ctx context.Context, rawID, reqProject, scope string) (*orderdto.OrderDetailResp, bool, error) {
	id, err := parseOrderUintID(rawID)
	if err != nil {
		return nil, true, err
	}
	projectID := strings.TrimSpace(reqProject)
	if scope != "" && projectID != "" && projectID != scope {
		return nil, false, nil
	}
	if projectID == "" {
		projectID = scope
	}
	detail, err := h.svc.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: projectID, OrderID: id})
	if err != nil {
		return nil, true, err
	}
	if scope != "" && detail.Head != nil && detail.Head.ProjectID != scope {
		return nil, false, nil
	}
	return detail, true, nil
}

func (h *orderOpenAPIHandle) execShipOrder(ctx context.Context, rawID string, req *orderdto.OpenAPIShipOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, bool, error) {
	detail, allowed, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if !allowed || err != nil {
		return nil, allowed, err
	}
	if len(req.Lines) == 0 {
		return nil, true, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would ship order %s (%d line(s))", detail.Head.OrderNo, len(req.Lines)),
			WouldAffectCount: len(req.Lines),
			DiffPreview:      map[string]any{"orderId": detail.Head.ID, "orderNo": detail.Head.OrderNo, "lines": req.Lines, "trackingNo": req.TrackingNo},
		}, true, nil
	}
	res, err := h.svc.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: detail.Head.ID, ProjectID: detail.Head.ProjectID, RequestID: req.RequestID,
		CarrierID: req.CarrierID, CarrierName: req.CarrierName, TrackingNo: req.TrackingNo,
		Remark: req.Remark, Lines: req.Lines, OperatorID: int64(opID), OperatorName: opName,
	})
	return res, true, err
}

func (h *orderOpenAPIHandle) ShipOrder(c *web.Ctx) {
	req, err := binding.ParseJSON[orderdto.OpenAPIShipOrderReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	opID, opName := operatorFromContext(c)
	res, allowed, err := h.execShipOrder(c.Request().Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) execCancelOrder(ctx context.Context, rawID string, req *orderdto.OpenAPICancelOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, bool, error) {
	detail, allowed, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if !allowed || err != nil {
		return nil, allowed, err
	}
	if dryRun {
		var warnings []string
		if detail.Head.Status == "cancelled" || detail.Head.Status == "completed" {
			warnings = append(warnings, fmt.Sprintf("order status is already %s", detail.Head.Status))
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would cancel order %s (current status=%s)", detail.Head.OrderNo, detail.Head.Status),
			WouldAffectCount: 1,
			Warnings:         warnings,
			DiffPreview:      map[string]any{"orderId": detail.Head.ID, "orderNo": detail.Head.OrderNo, "reason": req.Reason},
		}, true, nil
	}
	res, err := h.svc.CancelOrder(ctx, &orderdto.CancelOrderReq{
		OrderID: detail.Head.ID, ProjectID: detail.Head.ProjectID, Reason: req.Reason,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	})
	return res, true, err
}

func (h *orderOpenAPIHandle) CancelOrder(c *web.Ctx) {
	req, err := binding.ParseJSON[orderdto.OpenAPICancelOrderReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	opID, opName := operatorFromContext(c)
	res, allowed, err := h.execCancelOrder(c.Request().Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) execRefundOrder(ctx context.Context, rawID string, req *orderdto.OpenAPIRefundOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, bool, error) {
	detail, allowed, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if !allowed || err != nil {
		return nil, allowed, err
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would refund order %s (total=%d, refunded=%d)", detail.Head.OrderNo, detail.Head.Total, detail.Head.RefundedAmount),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"orderId": detail.Head.ID, "orderNo": detail.Head.OrderNo, "original": req.Original, "reason": req.Reason},
		}, true, nil
	}
	if err := h.svc.RefundOrder(ctx, &orderdto.RefundOrderReq{
		OrderID: detail.Head.ID, Original: req.Original, Reason: req.Reason, TransactionID: req.TransactionID,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	}); err != nil {
		return nil, true, err
	}
	return map[string]any{"orderId": detail.Head.ID, "refunded": true}, true, nil
}

func (h *orderOpenAPIHandle) RefundOrder(c *web.Ctx) {
	req, err := binding.ParseJSON[orderdto.OpenAPIRefundOrderReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	opID, opName := operatorFromContext(c)
	res, allowed, err := h.execRefundOrder(c.Request().Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) ListAftersales(c *web.Ctx) {
	req, err := binding.ParseQuery[orderdto.ReturnListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.ListReturns(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) execResolveAftersale(ctx context.Context, rawID string, req *orderdto.OpenAPIAftersaleResolveReq, scope string, opID uint64, opName string, dryRun bool) (any, bool, error) {
	id, err := parseOrderUintID(rawID)
	if err != nil {
		return nil, true, err
	}
	detail, err := h.svc.GetReturn(ctx, id)
	if err != nil {
		return nil, true, err
	}
	projectID := ""
	if detail.Order != nil {
		projectID = detail.Order.ProjectID
	}
	if scope != "" && projectID != scope {
		return nil, false, nil
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would %s aftersale #%d", req.Action, id),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"returnId": id, "action": req.Action, "autoReceive": req.AutoReceive},
		}, true, nil
	}
	review := &orderdto.ReturnReviewReq{
		ReturnID: id, Remark: req.Remark, AutoReceive: req.AutoReceive,
		WarehouseID: req.WarehouseID, TransactionID: req.TransactionID,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	}
	if req.Action == "reject" {
		res, rerr := h.svc.RejectReturn(ctx, review)
		return res, true, rerr
	}
	res, aerr := h.svc.ApproveReturn(ctx, review)
	return res, true, aerr
}

func (h *orderOpenAPIHandle) ResolveAftersale(c *web.Ctx) {
	req, err := binding.ParseJSON[orderdto.OpenAPIAftersaleResolveReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if req.Action == "approve" && req.AutoReceive && !mw.IsDryRun(c) && !mw.OpenAPIRouteAllowed(c, web.APIRoute{Method: http.MethodPost, Pattern: returnReceivePath}) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	opID, opName := operatorFromContext(c)
	res, allowed, err := h.execResolveAftersale(c.Request().Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, orderErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *orderOpenAPIHandle) DailySeries(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderDailySeriesReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.DailySeries(c.Request().Context(), q)
}
