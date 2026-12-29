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
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return id, nil
}

func (h *orderOpenAPIHandle) ListOrders(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.ListOrderReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListOrders(c.Context(), req)
}

func (h *orderOpenAPIHandle) GetOrder(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OpenAPIOrderProjectQuery](c)
	if err != nil {
		return nil, err
	}
	return h.loadOrderWithScope(c.Context(), c.Param("id"), q.ProjectID, mw.OpenAPIProjectScope(c))
}

func (h *orderOpenAPIHandle) loadOrderWithScope(ctx context.Context, rawID, reqProject, scope string) (*orderdto.OrderDetailResp, error) {
	id, err := parseOrderUintID(rawID)
	if err != nil {
		return nil, err
	}
	projectID, err := mw.OpenAPIResolveProject(scope, reqProject)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: projectID, OrderID: id})
	if err != nil {
		return nil, err
	}
	if detail == nil || detail.Head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if err := mw.RequireOpenAPIProject(scope, detail.Head.ProjectID); err != nil {
		return nil, err
	}
	return detail, nil
}

func (h *orderOpenAPIHandle) execShipOrder(ctx context.Context, rawID string, req *orderdto.OpenAPIShipOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, error) {
	detail, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if err != nil {
		return nil, err
	}
	if len(req.Lines) == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would ship order %s (%d line(s))", detail.Head.OrderNo, len(req.Lines)),
			WouldAffectCount: len(req.Lines),
			DiffPreview:      map[string]any{"orderId": detail.Head.ID, "orderNo": detail.Head.OrderNo, "lines": req.Lines, "trackingNo": req.TrackingNo},
		}, nil
	}
	return h.svc.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: detail.Head.ID, ProjectID: detail.Head.ProjectID, RequestID: req.RequestID,
		CarrierID: req.CarrierID, CarrierName: req.CarrierName, TrackingNo: req.TrackingNo,
		Remark: req.Remark, Lines: req.Lines, OperatorID: int64(opID), OperatorName: opName,
	})
}

func (h *orderOpenAPIHandle) ShipOrder(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.OpenAPIShipOrderReq](c)
	if err != nil {
		return nil, err
	}
	opID, opName := operatorFromContext(c)
	return h.execShipOrder(c.Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
}

func (h *orderOpenAPIHandle) execCancelOrder(ctx context.Context, rawID string, req *orderdto.OpenAPICancelOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, error) {
	detail, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if err != nil {
		return nil, err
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
		}, nil
	}
	return h.svc.CancelOrder(ctx, &orderdto.CancelOrderReq{
		OrderID: detail.Head.ID, ProjectID: detail.Head.ProjectID, Reason: req.Reason,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	})
}

func (h *orderOpenAPIHandle) CancelOrder(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.OpenAPICancelOrderReq](c)
	if err != nil {
		return nil, err
	}
	opID, opName := operatorFromContext(c)
	return h.execCancelOrder(c.Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
}

func (h *orderOpenAPIHandle) execRefundOrder(ctx context.Context, rawID string, req *orderdto.OpenAPIRefundOrderReq, scope string, opID uint64, opName string, dryRun bool) (any, error) {
	detail, err := h.loadOrderWithScope(ctx, rawID, req.ProjectID, scope)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would refund order %s (total=%d, refunded=%d)", detail.Head.OrderNo, detail.Head.Total, detail.Head.RefundedAmount),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"orderId": detail.Head.ID, "orderNo": detail.Head.OrderNo, "original": req.Original, "reason": req.Reason},
		}, nil
	}
	if err := h.svc.RefundOrder(ctx, &orderdto.RefundOrderReq{
		OrderID: detail.Head.ID, Original: req.Original, Reason: req.Reason, TransactionID: req.TransactionID,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	}); err != nil {
		return nil, err
	}
	return map[string]any{"orderId": detail.Head.ID, "refunded": true}, nil
}

func (h *orderOpenAPIHandle) RefundOrder(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.OpenAPIRefundOrderReq](c)
	if err != nil {
		return nil, err
	}
	opID, opName := operatorFromContext(c)
	return h.execRefundOrder(c.Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
}

func (h *orderOpenAPIHandle) ListAftersales(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.ReturnListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListReturns(c.Context(), req)
}

func (h *orderOpenAPIHandle) execResolveAftersale(ctx context.Context, rawID string, req *orderdto.OpenAPIAftersaleResolveReq, scope string, opID uint64, opName string, dryRun bool) (any, error) {
	id, err := parseOrderUintID(rawID)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.GetReturn(ctx, id)
	if err != nil {
		return nil, err
	}
	projectID := ""
	if detail.Order != nil {
		projectID = detail.Order.ProjectID
	}
	if err := mw.RequireOpenAPIProject(scope, projectID); err != nil {
		return nil, err
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would %s aftersale #%d", req.Action, id),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"returnId": id, "action": req.Action, "autoReceive": req.AutoReceive},
		}, nil
	}
	review := &orderdto.ReturnReviewReq{
		ReturnID: id, Remark: req.Remark, AutoReceive: req.AutoReceive,
		WarehouseID: req.WarehouseID, TransactionID: req.TransactionID,
		OperatorType: orderOperatorTypeAdmin, OperatorID: opID, OperatorName: opName,
	}
	if req.Action == "reject" {
		return h.svc.RejectReturn(ctx, review)
	}
	return h.svc.ApproveReturn(ctx, review)
}

func (h *orderOpenAPIHandle) ResolveAftersale(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.OpenAPIAftersaleResolveReq](c)
	if err != nil {
		return nil, err
	}
	if req.Action == "approve" && req.AutoReceive && !mw.IsDryRun(c) && !mw.OpenAPIRouteAllowed(c, web.APIRoute{Method: http.MethodPost, Pattern: returnReceivePath}) {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	opID, opName := operatorFromContext(c)
	return h.execResolveAftersale(c.Context(), c.Param("id"), req, mw.OpenAPIProjectScope(c), opID, opName, mw.IsDryRun(c))
}

func (h *orderOpenAPIHandle) DailySeries(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderDailySeriesReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.DailySeries(c.Context(), q)
}
