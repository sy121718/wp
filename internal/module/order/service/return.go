package orderservice

import (
	"context"
	"crypto/rand"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/database"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
)

const (
	maxReturnItems = 100

	maxReturnQuantity = 100000
)

var returnableOrderStatuses = map[string]bool{
	ordermodel.OrderStatusPaid:           true,
	ordermodel.OrderStatusReadyToShip:    true,
	ordermodel.OrderStatusPartialShipped: true,
	ordermodel.OrderStatusShipped:        true,
	ordermodel.OrderStatusReshipping:     true,
	ordermodel.OrderStatusCompleted:      true,
}

func (s *Service) RequestReturn(ctx context.Context, req *orderdto.ReturnRequestReq) (res *orderdto.VisitorReturnResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, orderenums.Err(orderenums.ErrReturnReasonRequired)
	}
	if len(req.Items) == 0 {
		return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	if len(req.Items) > maxReturnItems {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	seen := make(map[uint64]bool, len(req.Items))
	for _, line := range req.Items {
		if seen[line.OrderItemID] {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		seen[line.OrderItemID] = true
	}
	projectID := strings.TrimSpace(req.ProjectID)
	order, oerr := s.visitorOrderAtSite(ctx, projectID, req.SiteID, req.UserID, req.OrderID)
	if oerr != nil {
		return nil, oerr
	}

	if reqID := strings.TrimSpace(req.RequestID); reqID != "" {
		existing, gerr := s.returns.GetByRequestID(ctx, projectID, reqID)
		if gerr != nil {
			return nil, gerr
		}
		if existing != nil {
			if err := checkVisitorReturnReplay(existing, req); err != nil {
				return nil, err
			}
			items, ierr := s.returns.ItemsByReturnID(ctx, existing.ID)
			if ierr != nil {
				return nil, ierr
			}
			if !sameReturnRequest(existing, items, req) {
				return nil, orderenums.Err(orderenums.ErrReturnRequestConflict)
			}
			return toVisitorReturnResp(existing, items), nil
		}
	}

	if !returnableOrderStatuses[order.Status] {
		return nil, orderenums.Err(orderenums.ErrReturnOrderNotReturnable)
	}
	if order.CompletedAt != nil && order.ReturnWindowDaysSnapshot > 0 &&
		time.Now().After(order.CompletedAt.AddDate(0, 0, order.ReturnWindowDaysSnapshot)) {
		return nil, orderenums.Err(orderenums.ErrReturnOrderNotReturnable)
	}

	orderItems, ierr := s.items.ListByOrderID(ctx, order.ID)
	if ierr != nil {
		return nil, ierr
	}
	if len(orderItems) == 0 {
		return nil, orderenums.Err(orderenums.ErrOrderHasNoItems)
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(orderItems))
	for _, it := range orderItems {
		byID[it.ID] = it
	}

	returnNo, nerr := s.newReturnNo(ctx, projectID)
	if nerr != nil {
		return nil, nerr
	}
	now := time.Now()
	userID := req.UserID
	head := &ordermodel.ReturnEntity{
		ProjectID:     projectID,
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		ReturnNo:      returnNo,
		Status:        ordermodel.ReturnStatusRequested,
		Reason:        reason,
		UserID:        &userID,
		CustomerEmail: order.CustomerEmail,
		CustomerName:  order.CustomerName,
		RequestID:     strings.TrimSpace(req.RequestID),
		CreateTime:    now,
		UpdateTime:    now,
	}
	var items []*ordermodel.ReturnItemEntity
	var returnable map[uint64]int

	err = s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.orders.LockByIDTx(ctx, tx, order.ProjectID, order.ID)
		if lerr != nil {
			return lerr
		}
		if locked == nil || locked.UserID == nil || *locked.UserID != req.UserID {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if ptrString(locked.SourceSiteID) != req.SiteID {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if locked.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if locked.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if !returnableOrderStatuses[locked.Status] {
			return orderenums.Err(orderenums.ErrReturnOrderNotReturnable)
		}
		var prevQty map[uint64]int
		var prevAmt map[uint64]int64
		returnable, prevQty, prevAmt, lerr = s.returnableAndRefundedByItemTx(ctx, tx, locked.ProjectID, locked.ID, orderItems)
		if lerr != nil {
			return lerr
		}
		var total int64
		var taxRefund int64
		items = make([]*ordermodel.ReturnItemEntity, 0, len(req.Items))
		for _, line := range req.Items {
			it := byID[line.OrderItemID]
			if it == nil {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			if line.Quantity <= 0 || line.Quantity > maxReturnQuantity {
				return orderenums.Err(orderenums.ErrReturnQuantityInvalid)
			}
			if line.Quantity > returnable[it.ID] {
				return fmt.Errorf("%w: %s", orderenums.Err(orderenums.ErrReturnQuantityExceeded), it.ProductName)
			}
			amount := cumulativeLineRefundAmount(it, prevQty[it.ID], prevAmt[it.ID], line.Quantity)
			total += amount
			taxAmount := mulDivInt64(it.LineTax, int64(prevQty[it.ID]+line.Quantity), int64(it.Quantity)) - mulDivInt64(it.LineTax, int64(prevQty[it.ID]), int64(it.Quantity))
			taxRefund += taxAmount
			items = append(items, &ordermodel.ReturnItemEntity{
				TaxRefundAmount: taxAmount, OrderItemID: it.ID,
				ProductID:    it.ProductID,
				VariantID:    it.VariantID,
				ProductName:  it.ProductName,
				VariantLabel: it.VariantLabel,
				SKU:          it.SKU,
				UnitPrice:    it.UnitPrice,
				Quantity:     line.Quantity,
				RefundAmount: amount,
				CreateTime:   now,
			})
		}
		if err := s.checkRefundLimitTx(ctx, tx, locked, total); err != nil {
			return err
		}
		head.RefundAmount = total
		head.TaxRefundAmount = taxRefund
		if cerr := s.returns.CreateTx(ctx, tx, head); cerr != nil {
			return cerr
		}
		for _, it := range items {
			it.ReturnID = head.ID
		}
		return s.returns.CreateItemsTx(ctx, tx, items)
	})
	if err != nil {
		if reqID := strings.TrimSpace(req.RequestID); reqID != "" && database.IsUniqueViolation(err) {
			if existing, gerr := s.returns.GetByRequestID(ctx, projectID, reqID); gerr == nil && existing != nil {
				if err := checkVisitorReturnReplay(existing, req); err != nil {
					return nil, err
				}
				items, ierr := s.returns.ItemsByReturnID(ctx, existing.ID)
				if ierr != nil {
					return nil, ierr
				}
				if !sameReturnRequest(existing, items, req) {
					return nil, orderenums.Err(orderenums.ErrReturnRequestConflict)
				}
				return toVisitorReturnResp(existing, items), nil
			}
		}
		return nil, err
	}
	return toVisitorReturnResp(head, items), nil
}

func (s *Service) CancelReturn(ctx context.Context, req *orderdto.ReturnCancelReq) (err error) {
	if req == nil || req.ReturnID == 0 || req.UserID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
	if perr != nil {
		return perr
	}
	now := time.Now()
	return s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		e, lerr := s.returns.LockByIDTx(ctx, tx, projectID, req.ReturnID)
		if lerr != nil {
			return lerr
		}
		if e == nil || e.UserID == nil || *e.UserID != req.UserID {

			return orderenums.Err(orderenums.ErrReturnNotFound)
		}
		if e.Status != ordermodel.ReturnStatusRequested {

			return orderenums.Err(orderenums.ErrReturnNotCancellable)
		}
		return s.returns.UpdateFieldsTx(ctx, tx, e.ProjectID, e.ID, map[string]any{
			"status":      ordermodel.ReturnStatusCancelled,
			"admin_note":  strings.TrimSpace(req.Reason),
			"update_time": now,
		})
	})
}

func (s *Service) ListVisitorReturns(ctx context.Context, req *orderdto.VisitorReturnListReq) (res *orderdto.VisitorReturnListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if req.UserID == 0 || uuid.Validate(req.SiteID) != nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if req.OrderID != 0 {
		order, readErr := s.visitorOrderAtSite(ctx, req.ProjectID, req.SiteID, req.UserID, req.OrderID)
		if readErr != nil {
			return nil, readErr
		}
		if order == nil {
			return nil, orderenums.Err(orderenums.ErrOrderNotFound)
		}
	}
	uid := req.UserID
	_, resolve := orderListRange(0, req.Offset, req.Limit)
	list, total, lerr := s.returns.List(ctx, ordermodel.ReturnFilter{
		ProjectID:    req.ProjectID,
		SourceSiteID: req.SiteID,
		OrderID:      req.OrderID,
		UserID:       &uid,
	}, resolve)
	if lerr != nil {
		return nil, lerr
	}
	items, ierr := s.returns.ItemsByReturnIDs(ctx, idsOfReturns(list))
	if ierr != nil {
		return nil, ierr
	}
	byReturn := groupReturnItems(items)
	res = &orderdto.VisitorReturnListResp{List: make([]*orderdto.VisitorReturnResp, 0, len(list)), Total: total}
	for _, e := range list {
		res.List = append(res.List, toVisitorReturnResp(e, byReturn[e.ID]))
	}
	return res, nil
}

func (s *Service) returnableByItem(ctx context.Context, projectID string, orderID uint64, items []*ordermodel.OrderItemEntity) (map[uint64]int, error) {
	ids, err := s.returns.IDsByOrder(ctx, projectID, orderID, ordermodel.ReturnActiveStatuses)
	if err != nil {
		return nil, err
	}
	itemIDs := make([]uint64, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ID)
	}
	sums, serr := s.returns.SumQuantityByOrderItems(ctx, ids, itemIDs)
	if serr != nil {
		return nil, serr
	}
	return returnableFromSums(items, sums), nil
}

func (s *Service) returnableByItemTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, items []*ordermodel.OrderItemEntity) (map[uint64]int, error) {
	returnable, _, _, err := s.returnableAndRefundedByItemTx(ctx, tx, projectID, orderID, items)
	return returnable, err
}

func (s *Service) returnableAndRefundedByItemTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, items []*ordermodel.OrderItemEntity) (map[uint64]int, map[uint64]int, map[uint64]int64, error) {
	ids, err := s.returns.IDsByOrderTx(ctx, tx, projectID, orderID, ordermodel.ReturnActiveStatuses)
	if err != nil {
		return nil, nil, nil, err
	}
	itemIDs := make([]uint64, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ID)
	}
	sums, amts, serr := s.returns.SumQuantityAndAmountByOrderItemsTx(ctx, tx, ids, itemIDs)
	if serr != nil {
		return nil, nil, nil, serr
	}
	return returnableFromSums(items, sums), sums, amts, nil
}

// cumulativeLineRefundAmount 按累计退货件数分摊行总额，保证分批退完后累计退款精确等于 LineTotal。
func cumulativeLineRefundAmount(it *ordermodel.OrderItemEntity, prevQty int, prevAmt int64, qty int) int64 {
	if it == nil || qty <= 0 || it.Quantity <= 0 {
		return 0
	}
	newQty := prevQty + qty
	if newQty > it.Quantity {
		newQty = it.Quantity
	}
	target := mulDivInt64(it.LineTotal, int64(newQty), int64(it.Quantity))
	amount := target - prevAmt
	if amount < 0 {
		return 0
	}
	return amount
}

func returnableFromSums(items []*ordermodel.OrderItemEntity, sums map[uint64]int) map[uint64]int {
	out := make(map[uint64]int, len(items))
	for _, it := range items {
		left := it.Quantity - sums[it.ID]
		if left < 0 {
			left = 0
		}
		out[it.ID] = left
	}
	return out
}

func (s *Service) newReturnNo(ctx context.Context, projectID string) (no string, err error) {
	const attempts = 5
	buf := make([]byte, 4)
	for i := 0; i < attempts; i++ {
		if _, rerr := rand.Read(buf); rerr != nil {
			return "", rerr
		}
		no = fmt.Sprintf("RTR%s%08X", time.Now().Format("20060102"),
			uint32(buf[0])<<24|uint32(buf[1])<<16|uint32(buf[2])<<8|uint32(buf[3]))
		list, _, lerr := s.returns.List(ctx, ordermodel.ReturnFilter{ProjectID: projectID, Keyword: no}, pagination.ByOffset(0, 1))
		if lerr != nil {
			return "", lerr
		}
		if len(list) == 0 {
			return no, nil
		}
	}
	return "", orderenums.Err(orderenums.ErrOrderNoTaken)
}

func idsOfReturns(list []*ordermodel.ReturnEntity) []uint64 {
	ids := make([]uint64, 0, len(list))
	for _, e := range list {
		ids = append(ids, e.ID)
	}
	return ids
}

func groupReturnItems(items []*ordermodel.ReturnItemEntity) map[uint64][]*ordermodel.ReturnItemEntity {
	out := make(map[uint64][]*ordermodel.ReturnItemEntity)
	for _, it := range items {
		out[it.ReturnID] = append(out[it.ReturnID], it)
	}
	return out
}

func toReturnResp(e *ordermodel.ReturnEntity, items []*ordermodel.ReturnItemEntity, returnable map[uint64]int) *orderdto.ReturnResp {
	if e == nil {
		return nil
	}
	res := &orderdto.ReturnResp{
		ID: e.ID, ProjectID: e.ProjectID,
		OrderID: e.OrderID, OrderNo: e.OrderNo, ReturnNo: e.ReturnNo,
		Status:        e.Status,
		ServiceType:   e.ServiceType,
		Stage:         e.OrderStage,
		Unified:       e.ReturnInboundRef != "" || e.OutboundSourceRef != "" || e.ServiceType == afterRefundOnly,
		Reason:        e.Reason,
		RefundAmount:  e.RefundAmount,
		UserID:        e.UserID,
		CustomerEmail: e.CustomerEmail,
		CustomerName:  e.CustomerName,
		AdminNote:     e.AdminNote,
		ReviewerName:  e.ReviewerName,
		ReviewedAt:    utils.NewJSONTimePtr(e.ReviewedAt),
		ReceivedAt:    utils.NewJSONTimePtr(e.ReceivedAt),
		RefundedAt:    utils.NewJSONTimePtr(e.RefundedAt),
		TransactionID: e.TransactionID,
		CreateTime:    utils.NewJSONTime(e.CreateTime),
		UpdateTime:    utils.NewJSONTime(e.UpdateTime),
		Items:         make([]*orderdto.ReturnItemResp, 0, len(items)),
	}
	if !res.Unified {
		res.CanApprove = e.Status == ordermodel.ReturnStatusRequested
		res.CanReject = e.Status == ordermodel.ReturnStatusRequested
		res.CanReceive = e.Status == ordermodel.ReturnStatusApproved
		res.CanRetryRefund = e.Status == ordermodel.ReturnStatusReceived
	}
	for _, it := range items {
		line := &orderdto.ReturnItemResp{
			OrderItemID: it.OrderItemID,
			ProductID:   it.ProductID,
			VariantID:   it.VariantID,
			ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKU: it.SKU,
			UnitPrice: it.UnitPrice,
			Quantity:  it.Quantity, ReceivedQuantity: it.ReceivedQuantity,
			RefundAmount: it.RefundAmount,
		}
		if returnable != nil {
			line.Returnable = returnable[it.OrderItemID]
		}
		res.Items = append(res.Items, line)
	}

	for _, it := range items {
		if it.ReceivedQuantity < it.Quantity {
			res.PendingInboundLines++
		}
	}
	return res
}

func (s *Service) attachReturnWarehouses(ctx context.Context, projectID string, resps []*orderdto.ReturnResp, itemsByReturn map[uint64][]*ordermodel.ReturnItemEntity) {
	if len(resps) == 0 {
		return
	}
	itemIDs := make([]uint64, 0, len(resps)*2)
	for _, r := range resps {
		for _, it := range itemsByReturn[r.ID] {
			itemIDs = append(itemIDs, it.OrderItemID)
		}
	}
	if len(itemIDs) == 0 {
		return
	}

	byShipment := map[uint64]string{}
	if s.shipments != nil {
		if got, err := s.shipments.WarehouseByOrderItem(ctx, itemIDs); err == nil {
			byShipment = got
		}
	}

	byItem := map[uint64]string{}
	names := s.warehouseNames(ctx, projectID)
	for _, r := range resps {
		for _, it := range itemsByReturn[r.ID] {
			whID := byShipment[it.OrderItemID]
			if whID == "" {
				whID = byItem[it.OrderItemID]
			}
			if whID == "" {
				continue
			}
			r.OriginalWarehouseName = names[whID]
			break
		}
	}
}

func (s *Service) ReturnableOfOrder(ctx context.Context, req *orderdto.VisitorOrderDetailReq) (res *orderdto.ReturnableResp, err error) {
	if req == nil || req.OrderID == 0 || req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	order, oerr := s.visitorOrderAtSite(ctx, req.ProjectID, req.SiteID, req.UserID, req.OrderID)
	if oerr != nil {
		return nil, oerr
	}
	if order == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	orderItems, ierr := s.items.ListByOrderID(ctx, order.ID)
	if ierr != nil {
		return nil, ierr
	}
	returnable, rerr := s.returnableByItem(ctx, order.ProjectID, order.ID, orderItems)
	if rerr != nil {
		return nil, rerr
	}
	res = &orderdto.ReturnableResp{Items: make([]*orderdto.ReturnableItem, 0, len(orderItems))}
	for _, it := range orderItems {
		left := returnable[it.ID]
		res.Items = append(res.Items, &orderdto.ReturnableItem{
			OrderItemID: it.ID, Returnable: left, Quantity: it.Quantity,
		})
		res.ReturnableTotal += left
	}
	res.CanRequest = res.ReturnableTotal > 0 && order.FrozenAt == nil && order.OriginalRefundRef == "" && returnableOrderStatuses[order.Status]
	return res, nil
}

func (s *Service) ListReturns(ctx context.Context, req *orderdto.ReturnListReq) (res *orderdto.ReturnListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	limit, resolve := orderListRange(req.Page, req.Offset, req.Limit)
	filter := ordermodel.ReturnFilter{
		ProjectID: req.ProjectID,
		Status:    strings.TrimSpace(req.Status),
		Keyword:   req.Keyword,
		OrderID:   req.OrderID,
		ProductID: strings.TrimSpace(req.ProductID),
	}
	list, total, lerr := s.returns.List(ctx, filter, resolve)
	if lerr != nil {
		return nil, lerr
	}
	counts, cerr := s.returns.CountByStatus(ctx, req.ProjectID)
	if cerr != nil {
		return nil, cerr
	}
	items, ierr := s.returns.ItemsByReturnIDs(ctx, idsOfReturns(list))
	if ierr != nil {
		return nil, ierr
	}
	byReturn := groupReturnItems(items)
	res = &orderdto.ReturnListResp{Pagination: pagination.NewPage(total, req.Page, limit),
		List: make([]*orderdto.ReturnResp, 0, len(list)), Total: total, Counts: counts,
	}
	if req.Page > 0 {
		res.Page, res.Limit = res.Pagination.Page, limit
	}
	for _, e := range list {
		res.List = append(res.List, toReturnResp(e, byReturn[e.ID], nil))
	}

	s.attachReturnWarehouses(ctx, req.ProjectID, res.List, byReturn)
	return res, nil
}

func (s *Service) GetReturn(ctx context.Context, returnID uint64) (res *orderdto.ReturnDetailResp, err error) {
	if returnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateReturnProject(ctx, returnID)
	if perr != nil {
		return nil, perr
	}
	e, gerr := s.returns.GetByID(ctx, projectID, returnID)
	if gerr != nil {
		return nil, gerr
	}
	if e == nil {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}
	items, ierr := s.returns.ItemsByReturnID(ctx, e.ID)
	if ierr != nil {
		return nil, ierr
	}
	order, oerr := s.orders.GetByID(ctx, e.OrderID, e.ProjectID)
	if oerr != nil {
		return nil, oerr
	}
	var returnable map[uint64]int
	var orderResp *orderdto.OrderResp
	if order != nil {
		orderResp = toOrderResp(order)
		orderResp.CostTotal, orderResp.ShipCostTotal, orderResp.FeeTotal, orderResp.ProfitAmount = 0, 0, 0, 0
		orderResp.ProfitIsEstimated = false
		orderItems, lerr := s.items.ListByOrderID(ctx, order.ID)
		if lerr != nil {
			return nil, lerr
		}
		if returnable, lerr = s.returnableByItem(ctx, order.ProjectID, order.ID, orderItems); lerr != nil {
			return nil, lerr
		}
	}
	head := toReturnResp(e, items, returnable)
	head.CanCancel, head.CanRefund, gerr = s.aftersaleActions(ctx, e)
	if gerr != nil {
		return nil, gerr
	}

	s.attachReturnWarehouses(ctx, e.ProjectID, []*orderdto.ReturnResp{head},
		map[uint64][]*ordermodel.ReturnItemEntity{e.ID: items})
	return NewReturnDetail(head, orderResp), nil
}

// NewReturnDetail 只解析本次详情中的状态，未知值仍由枚举提供回退。
func NewReturnDetail(head *orderdto.ReturnResp, order *orderdto.OrderResp) *orderdto.ReturnDetailResp {
	detail := &orderdto.ReturnDetailResp{Return: head, Order: order}
	if head != nil {
		detail.ReturnStatusFact.Key, detail.ReturnStatusFact.Fallback = orderenums.ReturnStatusLabel(head.Status)
	}
	if order != nil {
		detail.OrderStatusFact.Key, detail.OrderStatusFact.Fallback = orderenums.OrderStatusLabel(order.Status)
	}
	return detail
}

func (s *Service) ApproveReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error) {
	if req == nil || req.ReturnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now()
	err = s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		return s.approveReturnTx(ctx, tx, projectID, req, now)
	})
	if err != nil {
		return nil, err
	}

	if !req.AutoReceive {
		return s.returnRespOf(ctx, req.ReturnID)
	}

	return s.ReceiveReturn(ctx, &orderdto.ReturnReceiveReq{
		ReturnID:      req.ReturnID,
		WarehouseID:   req.WarehouseID,
		TransactionID: req.TransactionID,
		Remark:        strings.TrimSpace(req.Remark),
		OperatorType:  req.OperatorType,
		OperatorID:    req.OperatorID,
		OperatorName:  req.OperatorName,
	})
}

func (s *Service) approveReturnTx(ctx context.Context, tx *gorm.DB, projectID string,
	req *orderdto.ReturnReviewReq, now time.Time) error {
	{
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		e, lerr := s.returns.LockByIDTx(ctx, tx, projectID, req.ReturnID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrReturnNotFound)
		}
		if e.Status != ordermodel.ReturnStatusRequested {
			return orderenums.Err(orderenums.ErrReturnNotReviewable)
		}
		return s.returns.UpdateFieldsTx(ctx, tx, e.ProjectID, e.ID, map[string]any{
			"status":        ordermodel.ReturnStatusApproved,
			"admin_note":    strings.TrimSpace(req.Remark),
			"reviewer_id":   req.OperatorID,
			"reviewer_name": strings.TrimSpace(req.OperatorName),
			"reviewed_at":   now,
			"update_time":   now,
		})
	}
}

func (s *Service) ApproveReturnBatch(ctx context.Context, reqs []*orderdto.ReturnReviewReq) (err error) {
	type located struct {
		projectID string
		req       *orderdto.ReturnReviewReq
	}
	plan := make([]located, 0, len(reqs))
	for _, req := range reqs {
		if req == nil || req.ReturnID == 0 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
		if perr != nil {
			return perr
		}
		req.AutoReceive = false
		plan = append(plan, located{projectID: projectID, req: req})
	}
	now := time.Now()
	return s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		for _, p := range plan {
			if terr := s.approveReturnTx(ctx, tx, p.projectID, p.req, now); terr != nil {
				return terr
			}
		}
		return nil
	})
}

func (s *Service) RejectReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error) {
	if req == nil || req.ReturnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {

		return nil, orderenums.Err(orderenums.ErrReturnRejectReasonRequired)
	}

	projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now()
	err = s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		return s.rejectReturnTx(ctx, tx, projectID, req, remark, now)
	})
	if err != nil {
		return nil, err
	}
	return s.returnRespOf(ctx, req.ReturnID)
}

func (s *Service) rejectReturnTx(ctx context.Context, tx *gorm.DB, projectID string,
	req *orderdto.ReturnReviewReq, remark string, now time.Time) error {
	{
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		e, lerr := s.returns.LockByIDTx(ctx, tx, projectID, req.ReturnID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrReturnNotFound)
		}
		if e.Status != ordermodel.ReturnStatusRequested {
			return orderenums.Err(orderenums.ErrReturnNotReviewable)
		}
		return s.returns.UpdateFieldsTx(ctx, tx, e.ProjectID, e.ID, map[string]any{
			"status":        ordermodel.ReturnStatusRejected,
			"admin_note":    remark,
			"reviewer_id":   req.OperatorID,
			"reviewer_name": strings.TrimSpace(req.OperatorName),
			"reviewed_at":   now,
			"update_time":   now,
		})
	}
}

func (s *Service) RejectReturnBatch(ctx context.Context, reqs []*orderdto.ReturnReviewReq) (err error) {
	type located struct {
		projectID string
		req       *orderdto.ReturnReviewReq
		remark    string
	}
	plan := make([]located, 0, len(reqs))
	for _, req := range reqs {
		if req == nil || req.ReturnID == 0 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		remark := strings.TrimSpace(req.Remark)
		if remark == "" {

			return orderenums.Err(orderenums.ErrReturnRejectReasonRequired)
		}
		projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
		if perr != nil {
			return perr
		}
		plan = append(plan, located{projectID: projectID, req: req, remark: remark})
	}
	now := time.Now()
	return s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		for _, p := range plan {
			if terr := s.rejectReturnTx(ctx, tx, p.projectID, p.req, p.remark, now); terr != nil {
				return terr
			}
		}
		return nil
	})
}

func (s *Service) ReceiveReturn(ctx context.Context, req *orderdto.ReturnReceiveReq) (res *orderdto.ReturnResp, err error) {
	if req == nil || req.ReturnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateReturnProject(ctx, req.ReturnID)
	if perr != nil {
		return nil, perr
	}

	rt, admitted, inboundLines, aerr := s.admitReceive(ctx, projectID, req.ReturnID, req.WarehouseID, req.Remark)
	if aerr != nil {
		return nil, aerr
	}
	if !admitted && rt.Status == ordermodel.ReturnStatusCompleted {

		return s.returnRespOf(ctx, rt.ID)
	}

	// 实际收货已提交，仓库验货不应因渠道待确认而丢失；原路退款失败重试时按唯一 SourceRef 幂等补建缺失的入库单。
	if admitted && len(inboundLines) > 0 {
		s.createReturnInboundForReturn(ctx, projectID, rt.ID, inboundLines)
	} else if !admitted && rt.Status == ordermodel.ReturnStatusReceived && s.inventory != nil {
		s.ensureReturnInboundForReceivedReturn(ctx, projectID, rt)
	}
	if req.Original && rt.RefundAmount > 0 {
		if err := s.requestOriginalRefund(ctx, rt.ProjectID, rt, &orderdto.RefundOrderReq{OrderID: rt.OrderID, Reason: req.Remark, OperatorType: req.OperatorType, OperatorID: req.OperatorID, OperatorName: req.OperatorName}); err != nil {
			return nil, err
		}
		return s.returnRespOf(ctx, rt.ID)
	}
	var full bool
	err = s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		order, e, lerr := s.lockAftersaleTx(ctx, tx, rt)
		if lerr != nil || e.Status == ordermodel.ReturnStatusCompleted {
			return lerr
		}
		full, lerr = s.completeReturnTx(ctx, tx, order, e, req)
		return lerr
	})
	if err != nil {
		return nil, err
	}
	if full {
		s.DispatchOrderRefunded(ctx, rt.ProjectID, rt.OrderID)
	}
	return s.returnRespOf(ctx, rt.ID)
}

func (s *Service) completeReturnTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, e *ordermodel.ReturnEntity, req *orderdto.ReturnReceiveReq) (bool, error) {
	original := req.Original && e.RefundAmount > 0
	if err := s.refundReturnTx(ctx, tx, order, e, req.TransactionID, req.OperatorType, req.OperatorID, req.OperatorName, original); err != nil {
		return false, err
	}
	now := time.Now()
	fields := map[string]any{"status": ordermodel.ReturnStatusCompleted, "refunded_at": now, "update_time": now}
	if tid := strings.TrimSpace(req.TransactionID); tid != "" {
		fields["transaction_id"] = tid
	}
	if note := strings.TrimSpace(req.Remark); note != "" {
		fields["admin_note"] = note
	}
	if err := s.returns.UpdateFieldsTx(ctx, tx, e.ProjectID, e.ID, fields); err != nil {
		return false, err
	}
	current, err := s.orders.LockByIDTx(ctx, tx, e.ProjectID, e.OrderID)
	if err != nil {
		return false, err
	}
	if current == nil {
		return false, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if original && current.OriginalRefundRef != "" {
		if err := s.orders.PatchTx(ctx, tx, e.ProjectID, e.OrderID, map[string]any{"original_refund_ref": ""}); err != nil {
			return false, err
		}
	}
	return current.Status == ordermodel.OrderStatusRefunded, nil
}

// createReturnInboundForReturn 按已发货退货明细向仓库建退货入库单（良品/报废由仓库验货时定）。
// 仓库单失败只记日志，可另行人工补建。
func (s *Service) createReturnInboundForReturn(ctx context.Context, projectID string, returnID uint64, lines []inventorycontract.ReturnInboundLine) {
	if s.inventory == nil || len(lines) == 0 {
		return
	}
	rt, gerr := s.returns.GetByID(ctx, projectID, returnID)
	if gerr != nil || rt == nil {
		return
	}
	order, oerr := s.orders.GetByID(ctx, rt.OrderID, projectID)
	if oerr != nil || order == nil {
		return
	}
	if _, berr := s.inventory.CreateReturnInbound(ctx, &inventorycontract.ReturnInboundDraft{
		ProjectID: projectID, SourceRef: visitorReturnInboundSourceRef(order.OrderNo, rt.ReturnNo),
		Remark: "退货 " + rt.ReturnNo, Lines: lines,
	}); berr != nil {
		logger.Scene("order").With("return_no", rt.ReturnNo).Error(berr, "退货收货后建退货入库单失败")
	}
}

// ensureReturnInboundForReceivedReturn 在重试收货/退款时补建缺失的退货入库单（按单据唯一 SourceRef 幂等）。
func (s *Service) ensureReturnInboundForReceivedReturn(ctx context.Context, projectID string, rt *ordermodel.ReturnEntity) {
	if s.inventory == nil || rt == nil {
		return
	}
	order, oerr := s.orders.GetByID(ctx, rt.OrderID, projectID)
	if oerr != nil || order == nil {
		return
	}
	ref := visitorReturnInboundSourceRef(order.OrderNo, rt.ReturnNo)
	if facts, ferr := s.inventory.ReturnInboundFactsBySourceRef(ctx, projectID, ref); ferr == nil && facts != nil {
		return
	}
	var lines []inventorycontract.ReturnInboundLine
	terr := s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		items, ierr := s.returns.ItemsByReturnIDTx(ctx, tx, rt.ID)
		if ierr != nil || len(items) == 0 {
			return ierr
		}
		var cerr error
		_, lines, cerr = s.splitReturnLinesTx(ctx, tx, rt, items)
		return cerr
	})
	if terr != nil {
		logger.Scene("order").With("return_no", rt.ReturnNo).Error(terr, "补建退货入库单拆行失败")
		return
	}
	if len(lines) > 0 {
		s.createReturnInboundForReturn(ctx, projectID, rt.ID, lines)
	}
}

func (s *Service) admitReceive(ctx context.Context, projectID string, returnID uint64, warehouseID, remark string) (
	rt *ordermodel.ReturnEntity, admitted bool, inboundLines []inventorycontract.ReturnInboundLine, err error) {
	now := time.Now()
	// 先无锁读出 OrderID，事务内统一按 orders -> order_returns 加锁，与 lockAftersaleTx 对齐避免 AB/BA 死锁。
	peek, perr := s.returns.GetByID(ctx, projectID, returnID)
	if perr != nil {
		return nil, false, nil, perr
	}
	if peek == nil {
		return nil, false, nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}
	err = s.returns.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		order, oerr := s.orders.LockByIDTx(ctx, tx, peek.ProjectID, peek.OrderID)
		if oerr != nil {
			return oerr
		}
		e, lerr := s.returns.LockByIDTx(ctx, tx, projectID, returnID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrReturnNotFound)
		}
		if e.ReturnInboundRef != "" || e.OutboundSourceRef != "" || e.ServiceType == afterRefundOnly {
			return orderenums.Err(orderenums.ErrReturnNotReceivable)
		}
		rt = e
		switch e.Status {
		case ordermodel.ReturnStatusApproved:
			if order == nil {
				return orderenums.Err(orderenums.ErrOrderNotFound)
			}
			if order.FrozenAt != nil {
				return orderenums.Err(orderenums.ErrOrderFrozen)
			}
			if order.OriginalRefundRef != "" {
				return orderenums.Err(orderenums.ErrOriginalRefundPending)
			}
			if err := s.checkRefundLimitTx(ctx, tx, order, 0); err != nil {
				return err
			}
			if !returnableOrderStatuses[order.Status] {
				return orderenums.Err(orderenums.ErrReturnOrderNotReturnable)
			}
			admitted = true
			fields := map[string]any{
				"status":      ordermodel.ReturnStatusReceived,
				"received_at": now,
				"update_time": now,
			}
			if note := strings.TrimSpace(remark); note != "" {
				fields["admin_note"] = note
			}
			if uerr := s.returns.UpdateFieldsTx(ctx, tx, e.ProjectID, e.ID, fields); uerr != nil {
				return uerr
			}

			items, ierr := s.returns.ItemsByReturnIDTx(ctx, tx, e.ID)
			if ierr != nil {
				return ierr
			}
			if len(items) == 0 {
				return orderenums.Err(orderenums.ErrReturnItemsRequired)
			}

			var serr error
			inboundLines, serr = s.stockInReturnTx(ctx, tx, e, items, warehouseID)
			if serr != nil {
				return serr
			}

			for _, it := range items {
				refundAmt := it.RefundAmount
				if refundAmt <= 0 {
					refundAmt = it.UnitPrice * int64(it.Quantity)
				}
				if uerr := s.returns.UpdateItemReceivedTx(ctx, tx, it.ID, it.Quantity, refundAmt); uerr != nil {
					return uerr
				}
			}

			return nil
		case ordermodel.ReturnStatusReceived, ordermodel.ReturnStatusCompleted:

			return nil
		default:
			return orderenums.Err(orderenums.ErrReturnNotReceivable)
		}
	})
	if err != nil {
		return nil, false, nil, err
	}
	return rt, admitted, inboundLines, nil
}

// stockInReturnTx 按订单行实际发货数量扣除历史已退量后拆分退货：
//   - 未发货部分：立即释放库存预占（不造退货入库单）；
//   - 已发货部分：返回待验货的退货入库明细，由仓库 ReceiveReturnInbound 验货后判良品单次入库（不在此处提前 RestockStockTx）。
func (s *Service) stockInReturnTx(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity,
	items []*ordermodel.ReturnItemEntity, warehouseID string) ([]inventorycontract.ReturnInboundLine, error) {
	if s.inventory == nil {
		return nil, nil
	}
	_ = strings.TrimSpace(warehouseID)
	releaseLines, inboundLines, err := s.splitReturnLinesTx(ctx, tx, rt, items)
	if err != nil {
		return nil, err
	}

	if len(releaseLines) > 0 {
		if rerr := s.inventory.ReleaseStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
			ProjectID:  rt.ProjectID,
			SourceType: "order",
			SourceRef:  rt.OrderNo,
			Remark:     "未发货退货释放预占，订单 " + rt.OrderNo,
			Lines:      releaseLines,
		}); rerr != nil {
			return nil, mapStockError(rerr)
		}
	}
	return inboundLines, nil
}

func (s *Service) splitReturnLinesTx(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity,
	items []*ordermodel.ReturnItemEntity) ([]inventorycontract.ReserveStockLine, []inventorycontract.ReturnInboundLine, error) {
	orderItems, oerr := s.items.ListByOrderIDTx(ctx, tx, rt.OrderID)
	if oerr != nil {
		return nil, nil, oerr
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(orderItems))
	itemIDs := make([]uint64, 0, len(items))
	for _, oit := range orderItems {
		byID[oit.ID] = oit
	}
	for _, it := range items {
		itemIDs = append(itemIDs, it.OrderItemID)
	}
	progress, err := s.shipmentProgressTx(ctx, tx, rt.ProjectID, rt.OrderID)
	if err != nil {
		return nil, nil, err
	}
	// 扣除同订单下其他退货单已收货/已完结数量，避免分批退货重复计算已发货可退量。
	priorReceived, err := s.returns.SumReceivedQuantityExcludingReturnTx(ctx, tx, rt.ProjectID, rt.OrderID, rt.ID, itemIDs)
	if err != nil {
		return nil, nil, err
	}
	releaseLines := make([]inventorycontract.ReserveStockLine, 0, len(items))
	inboundLines := make([]inventorycontract.ReturnInboundLine, 0, len(items))
	for _, it := range items {
		oit := byID[it.OrderItemID]
		if oit == nil || it.Quantity <= 0 {
			continue
		}
		availShipped := progress.shipped[it.OrderItemID] - priorReceived[it.OrderItemID]
		if availShipped < 0 {
			availShipped = 0
		}
		shippedQty := it.Quantity
		if shippedQty > availShipped {
			shippedQty = availShipped
		}
		priorReceived[it.OrderItemID] += shippedQty
		unshippedQty := it.Quantity - shippedQty
		for _, l := range ordermodel.DecodeSKULines(oit.SKULines) {
			if unshippedQty > 0 {
				releaseLines = append(releaseLines, inventorycontract.ReserveStockLine{
					ProductID: it.ProductID, VariantID: it.VariantID, SKUCode: l.SKUCode,
					Quantity: l.Qty * unshippedQty,
				})
			}
			if shippedQty > 0 {
				inboundLines = append(inboundLines, inventorycontract.ReturnInboundLine{
					SKUCode: l.SKUCode, Quantity: l.Qty * shippedQty,
				})
			}
		}
	}
	return releaseLines, inboundLines, nil
}

func (s *Service) receivedByItemTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64,
	items []*ordermodel.OrderItemEntity) (map[uint64]int, error) {
	itemIDs := make([]uint64, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ID)
	}
	return s.returns.SumReceivedQuantityByOrderItemsTx(ctx, tx, projectID, orderID, itemIDs)
}

func (s *Service) refundReturnTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity,
	transactionID, operatorType string, operatorID uint64, operatorName string, original bool) error {
	if order.FrozenAt != nil {
		return orderenums.Err(orderenums.ErrOrderFrozen)
	}
	if rt.OrderID != order.ID || rt.Status != ordermodel.ReturnStatusReceived {
		return orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	if order.Status == ordermodel.OrderStatusRefunded {
		booked, err := s.orders.HasReturnRefundTx(ctx, tx, rt)
		if err != nil || booked {
			return err
		}
		return orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	if !returnableOrderStatuses[order.Status] {
		return orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	if err := s.checkRefundLimitTx(ctx, tx, order, 0); err != nil {
		return err
	}
	if order.OriginalRefundRef != "" && (!original || order.OriginalRefundRef != "return-"+rt.ReturnNo) {
		return orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if rt.RefundAmount > 0 {
		if err := s.recordRefundFeeTx(ctx, tx, order, rt.RefundAmount, rt.ReturnNo, operatorID, operatorName, time.Now()); err != nil {
			return err
		}
	}

	orderItems, ierr := s.items.ListByOrderIDTx(ctx, tx, rt.OrderID)
	if ierr != nil {
		return ierr
	}
	received, rerr := s.receivedByItemTx(ctx, tx, rt.ProjectID, rt.OrderID, orderItems)
	if rerr != nil {
		return rerr
	}
	full := len(orderItems) > 0
	for _, it := range orderItems {
		if received[it.ID] < it.Quantity {
			full = false
			break
		}
	}

	if !full {

		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      order.ID,
			FromStatus:   order.Status,
			ToStatus:     order.Status,
			OperatorType: defaultString(operatorType, ordermodel.OperatorTypeAdmin),
			OperatorID:   operatorID,
			OperatorName: strings.TrimSpace(operatorName),
			Remark:       fmt.Sprintf("部分退货退款 %s（%s）", money.FormatCentsFixed(rt.RefundAmount), rt.ReturnNo),
			CreateTime:   time.Now(),
		})
	}

	// 其他已收货的退款仍可能待确认，只有最后一笔入账才能关闭订单。
	pending, err := s.returns.CountByOrderAndStatusesTx(ctx, tx, order.ProjectID, order.ID, []string{ordermodel.ReturnStatusReceived})
	if err != nil || pending > 1 {
		return err
	}

	return s.refundOrderTx(ctx, tx, rt.ProjectID, &orderdto.RefundOrderReq{
		OrderID:       rt.OrderID,
		Original:      original,
		Reason:        "退货入库后退款（" + rt.ReturnNo + "）",
		TransactionID: strings.TrimSpace(transactionID),
		OperatorType:  operatorType,
		OperatorID:    operatorID,
		OperatorName:  operatorName,
	}, false)
}

func (s *Service) returnRespOf(ctx context.Context, returnID uint64) (*orderdto.ReturnResp, error) {
	projectID, perr := s.locateReturnProject(ctx, returnID)
	if perr != nil {
		return nil, perr
	}
	e, err := s.returns.GetByID(ctx, projectID, returnID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}
	items, ierr := s.returns.ItemsByReturnID(ctx, e.ID)
	if ierr != nil {
		return nil, ierr
	}
	return toReturnResp(e, items, nil), nil
}

func checkVisitorReturnReplay(existing *ordermodel.ReturnEntity, req *orderdto.ReturnRequestReq) error {
	if existing.UserID == nil || *existing.UserID != req.UserID || existing.OrderID != req.OrderID {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return nil
}

func toVisitorReturnResp(e *ordermodel.ReturnEntity, items []*ordermodel.ReturnItemEntity) *orderdto.VisitorReturnResp {
	r := &orderdto.VisitorReturnResp{ID: e.ID, OrderID: e.OrderID, OrderNo: e.OrderNo, ReturnNo: e.ReturnNo, Status: e.Status, Reason: e.Reason, RefundAmount: e.RefundAmount,
		Items: make([]*orderdto.VisitorReturnItemResp, 0, len(items)), ReviewedAt: utils.NewJSONTimePtr(e.ReviewedAt), ReceivedAt: utils.NewJSONTimePtr(e.ReceivedAt), RefundedAt: utils.NewJSONTimePtr(e.RefundedAt), CreateTime: utils.NewJSONTime(e.CreateTime)}
	for _, it := range items {
		r.Items = append(r.Items, &orderdto.VisitorReturnItemResp{OrderItemID: it.OrderItemID, ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKU: it.SKU, Quantity: it.Quantity, ReceivedQuantity: it.ReceivedQuantity, UnitPrice: it.UnitPrice, RefundAmount: it.RefundAmount})
	}
	return r
}

func sameReturnRequest(existing *ordermodel.ReturnEntity, items []*ordermodel.ReturnItemEntity, req *orderdto.ReturnRequestReq) bool {
	if existing.Reason != strings.TrimSpace(req.Reason) || len(items) != len(req.Items) {
		return false
	}
	quantities := make(map[uint64]int, len(items))
	for _, item := range items {
		quantities[item.OrderItemID] = item.Quantity
	}
	for _, item := range req.Items {
		if quantities[item.OrderItemID] != item.Quantity {
			return false
		}
	}
	return true
}
