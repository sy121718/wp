package orderservice

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

// OrderCostAdjustQuery 是订单显式成本调整/发货冲销抽屉与历史片段的查询参数。
type OrderCostAdjustQuery struct {
	Project   string `form:"project"`
	OrderID   string `form:"orderId"`
	Mode      string `form:"mode"`
	SourceRef string `form:"sourceRef"`
}

// OrderCostAdjustReq 是订单详情发起显式成本调整单的表单请求。
type OrderCostAdjustReq struct {
	ProjectID     string   `form:"projectId" json:"projectId"`
	OrderID       uint64   `form:"orderId" json:"orderId" binding:"required"`
	SKUCode       string   `form:"skuCode" json:"skuCode"`
	CostDelta     float64  `form:"costDelta" json:"costDelta"`
	Currency      string   `form:"currency" json:"currency"`
	Reason        string   `form:"reason" json:"reason" binding:"required"`
	AttachmentIDs []uint64 `form:"attachmentIds" json:"attachmentIds"`
	OperatorID    uint64   `form:"-" json:"-"`
	OperatorName  string   `form:"-" json:"-"`
}

// ReverseOrderOutboundReq 是订单详情发起已发包发货冲销的表单请求。
type ReverseOrderOutboundReq struct {
	ProjectID     string   `form:"projectId" json:"projectId"`
	OrderID       uint64   `form:"orderId" json:"orderId" binding:"required"`
	OutboundID    string   `form:"outboundId" json:"outboundId"`
	SourceRef     string   `form:"sourceRef" json:"sourceRef"`
	Reason        string   `form:"reason" json:"reason" binding:"required"`
	AttachmentIDs []uint64 `form:"attachmentIds" json:"attachmentIds"`
	OperatorID    uint64   `form:"-" json:"-"`
	OperatorName  string   `form:"-" json:"-"`
}

// OrderCostAdjustDrawerResp 是成本调整 / 发货冲销抽屉的渲染数据。
type OrderCostAdjustDrawerResp struct {
	SelectedProject string
	OrderID         uint64
	OrderNo         string
	Mode            string
	DefaultCurrency string
	SKUOptions      []string
	OutboundID      string
	SourceRef       string
	OutboundCode    string
	TrackingNo      string
}

// OrderCostAdjustHistoryResp 是订单显式成本调整与发货冲销历史片段数据。
type OrderCostAdjustHistoryResp struct {
	SelectedProject string
	OrderID         uint64
	Items           []inventorycontract.CostAdjustmentItemResp
}

type orderCostAdjustOps struct {
	resolveProject     func(ctx context.Context, orderID uint64, explicit string) (string, error)
	getOrder           func(ctx context.Context, orderID uint64, projectID string) (*ordermodel.OrderEntity, error)
	runTx              func(ctx context.Context, fn func(tx *gorm.DB) error) error
	lockOrder          func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	listPackagePlans   func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) ([]*ordermodel.PackagePlanEntity, error)
	updatePlanStatus   func(ctx context.Context, tx *gorm.DB, projectID, planID, status string) error
	patchOrder         func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	createLog          func(ctx context.Context, tx *gorm.DB, log *ordermodel.OrderStatusLogEntity) error
	getOutbound        func(ctx context.Context, req *inventorycontract.OutboundOrderIDReq) (*inventorycontract.OutboundOrderResp, error)
	listOutbounds      func(ctx context.Context, req *inventorycontract.OutboundOrderQuery) (*inventorycontract.OutboundOrderPageResp, error)
	batchPort          inventorycontract.BatchInventoryPort
}

func (s *Service) defaultOrderCostAdjustOps() orderCostAdjustOps {
	ops := orderCostAdjustOps{
		resolveProject: s.resolveOrderProject,
		getOrder:       s.orders.GetByID,
		runTx:          s.orders.Transaction,
		lockOrder:      s.orders.LockByIDTx,
		listPackagePlans: func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) ([]*ordermodel.PackagePlanEntity, error) {
			return s.orders.ListPackagePlansTx(ctx, tx, projectID, orderID)
		},
		updatePlanStatus: s.orders.UpdatePackagePlanStatusTx,
		patchOrder:       s.orders.PatchTx,
		createLog:        s.logs.CreateTx,
	}
	if s.inventory != nil {
		ops.getOutbound = s.inventory.GetOutboundOrder
		ops.listOutbounds = s.inventory.ListOutboundOrders
		if bp, ok := s.inventory.(inventorycontract.BatchInventoryPort); ok {
			ops.batchPort = bp
		}
	}
	return ops
}

func outboundBelongsToOrder(sourceRef, orderNo string) bool {
	ref := strings.TrimSpace(sourceRef)
	no := strings.TrimSpace(orderNo)
	if ref == "" || no == "" {
		return false
	}
	return strings.HasPrefix(ref, no+"/")
}

// ListOrderCostAdjustments 按订单编号汇总该订单的显式成本调整单与关联出库单的发货冲销单。
func (s *Service) ListOrderCostAdjustments(ctx context.Context, projectID string, orderID uint64) ([]inventorycontract.CostAdjustmentItemResp, error) {
	return s.listOrderCostAdjustmentsWithOps(ctx, projectID, orderID, s.defaultOrderCostAdjustOps())
}

func (s *Service) listOrderCostAdjustmentsWithOps(ctx context.Context, projectID string, orderID uint64, ops orderCostAdjustOps) ([]inventorycontract.CostAdjustmentItemResp, error) {
	if orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := ops.resolveProject(ctx, orderID, projectID)
	if err != nil {
		return nil, err
	}
	head, err := ops.getOrder(ctx, orderID, pid)
	if err != nil || head == nil || head.ProjectID != pid {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if ops.batchPort == nil {
		return []inventorycontract.CostAdjustmentItemResp{}, nil
	}

	seen := make(map[string]struct{})
	out := make([]inventorycontract.CostAdjustmentItemResp, 0, 8)
	appendUnique := func(rows []inventorycontract.CostAdjustmentItemResp) {
		for _, r := range rows {
			key := r.ID
			if key == "" {
				key = r.AdjustmentNo + "|" + r.RefType + "|" + r.RefID
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, r)
		}
	}

	orderAdjs, err := ops.batchPort.ListCostAdjustmentsByRef(ctx, pid, "order", head.OrderNo)
	if err != nil {
		return nil, err
	}
	appendUnique(orderAdjs)

	if ops.listOutbounds != nil && strings.TrimSpace(head.OrderNo) != "" {
		page, lerr := ops.listOutbounds(ctx, &inventorycontract.OutboundOrderQuery{
			ProjectID: pid,
			Keyword:   head.OrderNo + "/",
			Page:      1,
			Size:      100,
		})
		if lerr != nil {
			return nil, lerr
		}
		if page != nil {
			for _, ob := range page.List {
				if ob == nil || !outboundBelongsToOrder(ob.SourceRef, head.OrderNo) {
					continue
				}
				if ob.ID != "" {
					rows, rerr := ops.batchPort.ListCostAdjustmentsByRef(ctx, pid, "outbound_order", ob.ID)
					if rerr != nil {
						return nil, rerr
					}
					appendUnique(rows)
				}
				if ob.SourceRef != "" && ob.SourceRef != ob.ID {
					rows, rerr := ops.batchPort.ListCostAdjustmentsByRef(ctx, pid, "outbound_order", ob.SourceRef)
					if rerr != nil {
						return nil, rerr
					}
					appendUnique(rows)
				}
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreateTime.After(out[j].CreateTime)
	})
	return out, nil
}

// CreateOrderCostAdjustment 校验订单归属与原因必填，写入显式成本调整单并记录订单操作日志。
func (s *Service) CreateOrderCostAdjustment(ctx context.Context, req *OrderCostAdjustReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return s.createOrderCostAdjustmentWithOps(ctx, req, s.defaultOrderCostAdjustOps())
}

func (s *Service) createOrderCostAdjustmentWithOps(ctx context.Context, req *OrderCostAdjustReq, ops orderCostAdjustOps) (*inventorycontract.CostAdjustmentItemResp, error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if math.IsNaN(req.CostDelta) || math.IsInf(req.CostDelta, 0) || req.CostDelta == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := ops.resolveProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	head, err := ops.getOrder(ctx, req.OrderID, pid)
	if err != nil || head == nil || head.ProjectID != pid {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if ops.batchPort == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(head.FXBaseCode))
	}
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(head.Currency))
	}
	if currency == "" {
		currency = "CNY"
	}
	skuCode := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	adj, err := ops.batchPort.CreateOrderCostAdjustment(ctx, &inventorycontract.OrderCostAdjustReq{
		ProjectID:     pid,
		RefType:       "order",
		RefID:         head.OrderNo,
		SKUCode:       skuCode,
		CostDelta:     req.CostDelta,
		Currency:      currency,
		Reason:        reason,
		AttachmentIDs: req.AttachmentIDs,
		OperatorID:    operatorIDText(req.OperatorID),
		OperatorName:  strings.TrimSpace(req.OperatorName),
	})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if err := ops.runTx(ctx, func(tx *gorm.DB) error {
		remark := fmt.Sprintf("显式成本调整(%+.2f %s)：%s", req.CostDelta, currency, reason)
		if skuCode != "" {
			remark = fmt.Sprintf("显式成本调整[%s](%+.2f %s)：%s", skuCode, req.CostDelta, currency, reason)
		}
		return ops.createLog(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      head.ID,
			FromStatus:   head.Status,
			ToStatus:     head.Status,
			OperatorType: ordermodel.OperatorTypeAdmin,
			OperatorID:   req.OperatorID,
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       remark,
			CreateTime:   now,
		})
	}); err != nil {
		return nil, err
	}
	return adj, nil
}

// ReverseOrderOutbound 校验出库单归属本订单后执行发货冲销，并将对应包裹方案标记为可重发并记录状态日志。
func (s *Service) ReverseOrderOutbound(ctx context.Context, req *ReverseOrderOutboundReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return s.reverseOrderOutboundWithOps(ctx, req, s.defaultOrderCostAdjustOps())
}

func (s *Service) reverseOrderOutboundWithOps(ctx context.Context, req *ReverseOrderOutboundReq, ops orderCostAdjustOps) (*inventorycontract.CostAdjustmentItemResp, error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := ops.resolveProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	head, err := ops.getOrder(ctx, req.OrderID, pid)
	if err != nil || head == nil || head.ProjectID != pid {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if ops.batchPort == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	outboundID := strings.TrimSpace(req.OutboundID)
	sourceRef := strings.TrimSpace(req.SourceRef)
	if outboundID == "" && sourceRef == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if sourceRef != "" && !outboundBelongsToOrder(sourceRef, head.OrderNo) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}

	var outbound *inventorycontract.OutboundOrderResp
	if outboundID != "" {
		if ops.getOutbound == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		ob, gerr := ops.getOutbound(ctx, &inventorycontract.OutboundOrderIDReq{ProjectID: pid, ID: outboundID})
		if gerr != nil {
			return nil, gerr
		}
		if ob == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if !outboundBelongsToOrder(ob.SourceRef, head.OrderNo) {
			return nil, orderenums.Err(orderenums.ErrActionDenied)
		}
		outbound = ob
	} else {
		if ops.listOutbounds == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		page, lerr := ops.listOutbounds(ctx, &inventorycontract.OutboundOrderQuery{
			ProjectID: pid,
			Keyword:   sourceRef,
			Page:      1,
			Size:      50,
		})
		if lerr != nil {
			return nil, lerr
		}
		if page != nil {
			for _, ob := range page.List {
				if ob != nil && ob.SourceRef == sourceRef && ob.Status == "shipped" {
					outbound = ob
					break
				}
			}
		}
		if outbound == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}

	adj, err := ops.batchPort.ReverseOutbound(ctx, &inventorycontract.ReverseOutboundReq{
		ProjectID:     pid,
		OutboundID:    outbound.ID,
		Reason:        reason,
		AttachmentIDs: req.AttachmentIDs,
		OperatorID:    operatorIDText(req.OperatorID),
		OperatorName:  strings.TrimSpace(req.OperatorName),
	})
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if err := ops.runTx(ctx, func(tx *gorm.DB) error {
		e, lerr := ops.lockOrder(ctx, tx, pid, head.ID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		plans, perr := ops.listPackagePlans(ctx, tx, pid, e.ID)
		if perr != nil {
			return perr
		}
		remainingPacked := 0
		remainingPlanned := 0
		for _, p := range plans {
			if p.OutboundSourceRef == outbound.SourceRef && p.Status != "cancelled" {
				if uerr := ops.updatePlanStatus(ctx, tx, pid, p.ID, "cancelled"); uerr != nil {
					return uerr
				}
				p.Status = "cancelled"
			}
			switch p.Status {
			case "packed":
				remainingPacked++
			case "planned", "requested":
				remainingPlanned++
			}
		}
		nextStatus := e.Status
		if e.FrozenAt == nil && (e.Status == ordermodel.OrderStatusShipped || e.Status == orderStatusPartialShipped) {
			switch {
			case remainingPacked > 0:
				nextStatus = orderStatusPartialShipped
			case remainingPlanned > 0:
				nextStatus = orderStatusReadyToShip
			default:
				nextStatus = ordermodel.OrderStatusPaid
			}
			if nextStatus != e.Status {
				if uerr := ops.patchOrder(ctx, tx, pid, e.ID, map[string]any{
					"status":      nextStatus,
					"update_time": now,
				}); uerr != nil {
					return uerr
				}
			}
		}
		return ops.createLog(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     nextStatus,
			OperatorType: ordermodel.OperatorTypeAdmin,
			OperatorID:   req.OperatorID,
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       fmt.Sprintf("发货冲销[%s]：%s", outbound.SourceRef, reason),
			CreateTime:   now,
		})
	}); err != nil {
		return nil, err
	}
	return adj, nil
}

// OrderCostAdjustDrawer 组装成本调整或发货冲销抽屉渲染数据。
func (s *Service) OrderCostAdjustDrawer(ctx context.Context, projectID string, orderID uint64, mode, sourceRef string) (*OrderCostAdjustDrawerResp, error) {
	if orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return nil, err
	}
	det, err := s.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: pid, OrderID: orderID})
	if err != nil {
		return nil, err
	}
	if det == nil || det.Head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	m := strings.TrimSpace(mode)
	if m != "reverse" {
		m = "adjust"
	}
	defCurr := strings.ToUpper(strings.TrimSpace(det.Head.FXBaseCode))
	if defCurr == "" {
		defCurr = strings.ToUpper(strings.TrimSpace(det.Head.Currency))
	}
	if defCurr == "" {
		defCurr = "CNY"
	}
	seenSKU := make(map[string]struct{}, len(det.Items))
	skus := make([]string, 0, len(det.Items))
	for _, it := range det.Items {
		code := strings.ToUpper(strings.TrimSpace(it.SKU))
		if code == "" {
			continue
		}
		if _, ok := seenSKU[code]; ok {
			continue
		}
		seenSKU[code] = struct{}{}
		skus = append(skus, code)
	}
	resp := &OrderCostAdjustDrawerResp{
		SelectedProject: pid,
		OrderID:         det.Head.ID,
		OrderNo:         det.Head.OrderNo,
		Mode:            m,
		DefaultCurrency: defCurr,
		SKUOptions:      skus,
		SourceRef:       strings.TrimSpace(sourceRef),
	}
	if m == "reverse" {
		if !outboundBelongsToOrder(resp.SourceRef, det.Head.OrderNo) {
			return nil, orderenums.Err(orderenums.ErrActionDenied)
		}
		if s.inventory != nil {
			page, lerr := s.inventory.ListOutboundOrders(ctx, &inventorycontract.OutboundOrderQuery{
				ProjectID: pid,
				Keyword:   resp.SourceRef,
				Page:      1,
				Size:      50,
			})
			if lerr != nil {
				return nil, lerr
			}
			if page != nil {
				for _, ob := range page.List {
					if ob != nil && ob.SourceRef == resp.SourceRef && ob.Status == "shipped" {
						resp.OutboundID = ob.ID
						resp.OutboundCode = ob.Code
						resp.TrackingNo = ob.TrackingNo
						break
					}
				}
			}
		}
	}
	return resp, nil
}

// OrderCostAdjustHistory 组装订单显式成本调整与发货冲销历史片段数据。
func (s *Service) OrderCostAdjustHistory(ctx context.Context, projectID string, orderID uint64) (*OrderCostAdjustHistoryResp, error) {
	items, err := s.ListOrderCostAdjustments(ctx, projectID, orderID)
	if err != nil {
		return nil, err
	}
	return &OrderCostAdjustHistoryResp{
		SelectedProject: strings.TrimSpace(projectID),
		OrderID:         orderID,
		Items:           items,
	}, nil
}
