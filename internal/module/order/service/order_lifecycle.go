package orderservice

import (
	"context"
	json "go_wp/pkg/jsonx"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"
	"go_wp/pkg/utils"
)

// 订单生命周期：状态流转、取消、退款、备注、超时过期与统计查询。
func isKnownStatus(s string) bool {
	for _, v := range []string{
		ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid,
		ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped,
		ordermodel.OrderStatusShipped, ordermodel.OrderStatusReshipping,
		ordermodel.OrderStatusCompleted, ordermodel.OrderStatusCancelled,
		ordermodel.OrderStatusRefunded, ordermodel.OrderStatusFailed,
	} {
		if s == v {
			return true
		}
	}
	return false
}

func canTransition(from, to string) bool {
	edges, ok := allowedTransitions[from]
	if !ok {
		return false
	}
	return edges[to]
}

// 通用变更不能替代专用结算、取消与退款流程。支付尝试失败不终止订单，
// 保留原状态后可以重试支付、主动取消，或由待付款超时流程释放预占。
func validateStatusChange(req *orderdto.ChangeStatusReq) (string, error) {
	if req == nil || req.OrderID == 0 {
		return "", orderenums.Err(orderenums.ErrInvalidParam)
	}
	to := strings.TrimSpace(req.ToStatus)
	if !isKnownStatus(to) {
		return "", orderenums.Err(orderenums.ErrStatusInvalid)
	}
	switch to {
	case ordermodel.OrderStatusCancelled, ordermodel.OrderStatusRefunded, ordermodel.OrderStatusCompleted, ordermodel.OrderStatusFailed:
		return "", orderenums.Err(orderenums.ErrStatusTransition)
	}
	return to, nil
}

func (s *Service) ChangeStatus(ctx context.Context, req *orderdto.ChangeStatusReq) (err error) {
	to, err := validateStatusChange(req)
	if err != nil {
		return err
	}
	projectID, perr := s.locateOrderProject(ctx, req.OrderID)
	if perr != nil {
		return perr
	}
	now := time.Now()
	if terr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		return s.changeStatusTx(ctx, tx, projectID, req, now)
	}); terr != nil {
		return terr
	}
	s.notifyOrderStatusMail(ctx, projectID, req.OrderID, to)
	return nil
}

func (s *Service) changeStatusTx(ctx context.Context, tx *gorm.DB, projectID string,
	req *orderdto.ChangeStatusReq, now time.Time) error {
	to := strings.TrimSpace(req.ToStatus)
	{
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		e, lerr := s.orders.LockByIDTx(ctx, tx, projectID, req.OrderID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if !canTransition(e.Status, to) {
			return orderenums.Err(transitionError(e.Status, to))
		}
		fields := map[string]any{
			"status":      to,
			"update_time": now,
		}

		switch to {
		case ordermodel.OrderStatusPaid:
			// 礼品卡支付必须与实际扣款同事务完成，不能通过人工改状态绕过。
			if giftMethod(e.PaymentMethod) {
				return orderenums.Err(orderenums.ErrStatusTransition)
			}
			fields["paid_at"] = now
		case ordermodel.OrderStatusShipped:
			fields["completed_at"] = nil
		}
		if uerr := s.orders.PatchTx(ctx, tx, e.ProjectID, e.ID, fields); uerr != nil {
			return uerr
		}
		// 人工收款、批量改状态与支付回调共用同一份订单权益事实。
		if err := s.syncBenefitFactTx(ctx, tx, e); err != nil {
			return err
		}
		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     to,
			OperatorType: defaultString(req.OperatorType, ordermodel.OperatorTypeAdmin),
			OperatorID:   req.OperatorID,
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       strings.TrimSpace(req.Remark),
			CreateTime:   now,
		})
	}
}

func (s *Service) ChangeStatusBatch(ctx context.Context, reqs []*orderdto.ChangeStatusReq) (err error) {
	if len(reqs) == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	sorted := append([]*orderdto.ChangeStatusReq(nil), reqs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i] == nil {
			return true
		}
		if sorted[j] == nil {
			return false
		}
		return sorted[i].OrderID < sorted[j].OrderID
	})
	type mailNotice struct {
		projectID string
		orderID   uint64
		status    string
	}
	notices := make([]mailNotice, 0, len(sorted))
	now := time.Now()
	if terr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		for _, req := range sorted {
			to, err := validateStatusChange(req)
			if err != nil {
				return err
			}
			projectID, perr := s.locateOrderProject(ctx, req.OrderID)
			if perr != nil {
				return perr
			}
			if terr := s.changeStatusTx(ctx, tx, projectID, req, now); terr != nil {
				return terr
			}
			notices = append(notices, mailNotice{projectID: projectID, orderID: req.OrderID, status: to})
		}
		return nil
	}); terr != nil {
		return terr
	}
	for _, n := range notices {
		s.notifyOrderStatusMail(ctx, n.projectID, n.orderID, n.status)
	}
	return nil
}

func (s *Service) CancelOrder(ctx context.Context, req *orderdto.CancelOrderReq) (res *orderdto.CancelOrderResp, err error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, orderenums.Err(orderenums.ErrCancelReasonRequired)
	}

	scopeProjectID, perr := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now()
	err = s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		return s.cancelOrderTx(ctx, tx, scopeProjectID, req, reason, scopeProjectID, now)
	})
	if err != nil {
		return nil, err
	}
	s.notifyLifecycleAfterCommit(ctx, scopeProjectID, req.OrderID, ordermodel.OrderStatusCancelled)
	return &orderdto.CancelOrderResp{}, nil
}

func (s *Service) cancelOrderTx(ctx context.Context, tx *gorm.DB, scopeProjectID string,
	req *orderdto.CancelOrderReq, reason, _ string, now time.Time) error {
	{
		if serr := rls.ScopeTx(tx, scopeProjectID); serr != nil {
			return serr
		}
		e, lerr := s.orders.LockByIDTx(ctx, tx, scopeProjectID, req.OrderID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if !canTransition(e.Status, ordermodel.OrderStatusCancelled) {
			return orderenums.Err(transitionError(e.Status, ordermodel.OrderStatusCancelled))
		}
		if uerr := s.orders.PatchTx(ctx, tx, e.ProjectID, e.ID, map[string]any{
			"status":        ordermodel.OrderStatusCancelled,
			"cancel_reason": reason,
			"update_time":   now,
		}); uerr != nil {
			return uerr
		}
		if lerr := s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     ordermodel.OrderStatusCancelled,
			OperatorType: defaultString(req.OperatorType, ordermodel.OperatorTypeAdmin),
			OperatorID:   req.OperatorID,
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       reason,
			CreateTime:   now,
		}); lerr != nil {
			return lerr
		}

		if cerr := s.cancelOrderOutboundsTx(ctx, tx, e); cerr != nil {
			return cerr
		}

		if rerr := s.releaseOrderReservationTx(ctx, tx, e, "取消订单释放预占："+reason); rerr != nil {
			return rerr
		}

		if s.coupons != nil {
			if _, crerr := s.coupons.ReleaseRedemptionByOrderTx(ctx, tx, e.ID); crerr != nil {
				return crerr
			}
		}
		if giftMethod(e.PaymentMethod) && e.PaidAt != nil {
			amount, err := s.remainingGiftRefundTx(ctx, tx, e)
			if err != nil {
				return err
			}
			if amount > 0 {
				return s.recordRefundFeeTx(ctx, tx, e, amount, reason, req.OperatorID, req.OperatorName, now)
			}
		}
		return s.syncBenefitFactTx(ctx, tx, e)
	}
}

func (s *Service) CancelOrderBatch(ctx context.Context, reqs []*orderdto.CancelOrderReq) (err error) {
	if len(reqs) == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	sorted := append([]*orderdto.CancelOrderReq(nil), reqs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i] == nil {
			return true
		}
		if sorted[j] == nil {
			return false
		}
		return sorted[i].OrderID < sorted[j].OrderID
	})
	type mailNotice struct {
		projectID string
		orderID   uint64
	}
	notices := make([]mailNotice, 0, len(sorted))
	now := time.Now()
	if terr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		for _, req := range sorted {
			if req == nil || req.OrderID == 0 {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			reason := strings.TrimSpace(req.Reason)
			if reason == "" {
				return orderenums.Err(orderenums.ErrCancelReasonRequired)
			}
			scopeProjectID, perr := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
			if perr != nil {
				return perr
			}
			if cerr := s.cancelOrderTx(ctx, tx, scopeProjectID, req, reason, scopeProjectID, now); cerr != nil {
				return cerr
			}
			notices = append(notices, mailNotice{projectID: scopeProjectID, orderID: req.OrderID})
		}
		return nil
	}); terr != nil {
		return terr
	}
	for _, n := range notices {
		s.notifyLifecycleAfterCommit(ctx, n.projectID, n.orderID, ordermodel.OrderStatusCancelled)
	}
	return nil
}

func (s *Service) RefundOrder(ctx context.Context, req *orderdto.RefundOrderReq) (err error) {
	if req == nil || req.OrderID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}

	projectID, perr := s.locateOrderProject(ctx, req.OrderID)
	if perr != nil {
		return perr
	}
	if req.Original {
		return s.requestOriginalRefund(ctx, projectID, nil, req)
	}
	if terr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		return s.refundOrderTx(ctx, tx, projectID, req, true)
	}); terr != nil {
		return terr
	}
	s.notifyLifecycleAfterCommit(ctx, projectID, req.OrderID, ordermodel.OrderStatusRefunded)
	return nil
}

func (s *Service) refundOrderTx(ctx context.Context, tx *gorm.DB, projectID string,
	req *orderdto.RefundOrderReq, restock bool) error {
	now := time.Now()
	e, lerr := s.orders.LockByIDTx(ctx, tx, projectID, req.OrderID)
	if lerr != nil {
		return lerr
	}
	if e == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if e.OriginalRefundRef != "" && !req.Original {
		return orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if req.Original && e.Status == ordermodel.OrderStatusRefunded {
		return nil
	}
	if e.FrozenAt != nil {
		return orderenums.Err(orderenums.ErrOrderFrozen)
	}
	amount := e.Total
	if restock && giftMethod(e.PaymentMethod) {
		var err error
		amount, err = s.remainingGiftRefundTx(ctx, tx, e)
		if err != nil {
			return err
		}
	} else if restock {
		if err := s.checkRefundLimitTx(ctx, tx, e, amount); err != nil {
			return err
		}
	}
	if !canTransition(e.Status, ordermodel.OrderStatusRefunded) {
		return orderenums.Err(transitionError(e.Status, ordermodel.OrderStatusRefunded))
	}

	hasUnshipped := e.Status == ordermodel.OrderStatusPaid || e.Status == ordermodel.OrderStatusReadyToShip ||
		e.Status == ordermodel.OrderStatusPartialShipped || e.Status == ordermodel.OrderStatusReshipping
	fields := map[string]any{
		"status":              ordermodel.OrderStatusRefunded,
		"original_refund_ref": "",
		"update_time":         now,
	}
	if tid := strings.TrimSpace(req.TransactionID); tid != "" && !giftMethod(e.PaymentMethod) {
		fields["transaction_id"] = tid
	}
	if uerr := s.orders.PatchTx(ctx, tx, e.ProjectID, e.ID, fields); uerr != nil {
		return uerr
	}

	if restock && amount > 0 {
		if err := s.recordRefundFeeTx(ctx, tx, e, amount, req.Reason, req.OperatorID, req.OperatorName, now); err != nil {
			return err
		}
	}

	if restock && hasUnshipped {
		if cerr := s.cancelOrderOutboundsTx(ctx, tx, e); cerr != nil {
			return cerr
		}
		if rerr := s.releaseOrderReservationTx(ctx, tx, e, strings.TrimSpace(req.Reason)); rerr != nil {
			return rerr
		}
	}
	if err := s.syncBenefitFactTx(ctx, tx, e); err != nil {
		return err
	}
	return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
		OrderID:      e.ID,
		FromStatus:   e.Status,
		ToStatus:     ordermodel.OrderStatusRefunded,
		OperatorType: defaultString(req.OperatorType, ordermodel.OperatorTypeAdmin),
		OperatorID:   req.OperatorID,
		OperatorName: strings.TrimSpace(req.OperatorName),
		Remark:       strings.TrimSpace(req.Reason),
		CreateTime:   now,
	})
}

// cancelOrderOutboundsTx 在订单取消/未发货退款同一事务内撤销所有待出库单并将分包方案置为 cancelled；
// 任一包裹已被仓库发包冻结时返回 ErrOutboundStatusInvalid，整笔取消回滚。
func (s *Service) cancelOrderOutboundsTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) error {
	if s.inventory == nil {
		return nil
	}
	plans, err := s.orders.ListPackagePlansTx(ctx, tx, e.ProjectID, e.ID)
	if err != nil {
		return err
	}
	if len(plans) == 0 {
		return nil
	}
	refs := make([]string, 0, len(plans))
	toCancel := make([]*ordermodel.PackagePlanEntity, 0, len(plans))
	for _, p := range plans {
		// 已发包（packed）或已取消（cancelled）的包裹不再撤销出库单，仅撤销待发包。
		if p.Status == "cancelled" || p.Status == "packed" {
			continue
		}
		toCancel = append(toCancel, p)
		if p.OutboundSourceRef != "" {
			refs = append(refs, p.OutboundSourceRef)
		}
	}
	if len(refs) > 0 {
		if err := s.inventory.CancelOutboundDraftsTx(ctx, tx, e.ProjectID, refs); err != nil {
			return err
		}
	}
	for _, p := range toCancel {
		if err := s.orders.UpdatePackagePlanStatusTx(ctx, tx, e.ProjectID, p.ID, "cancelled"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) releaseOrderReservationTx(ctx context.Context, tx *gorm.DB,
	e *ordermodel.OrderEntity, remark string) error {
	if e != nil && (e.ReserveStatus == ordermodel.ReserveStatusFailed || e.ReserveStatus == ordermodel.ReserveStatusNone) {
		return nil
	}
	items, ierr := s.items.ListByOrderIDTx(ctx, tx, e.ID)
	if ierr != nil {
		return ierr
	}
	if len(items) == 0 {
		return nil
	}
	itemIDs := make([]uint64, 0, len(items))
	for _, it := range items {
		itemIDs = append(itemIDs, it.ID)
	}
	progress, err := s.shipmentProgressTx(ctx, tx, e.ProjectID, e.ID)
	if err != nil {
		return err
	}
	// 已退货（received）的件数不再释放：其预占在退货收货时已释放/回库。
	received := map[uint64]int{}
	if s.returns != nil {
		got, rerr := s.returns.SumReceivedQuantityByOrderItemsTx(ctx, tx, e.ProjectID, e.ID, itemIDs)
		if rerr != nil {
			return rerr
		}
		received = got
	}
	if s.inventory == nil {
		return nil
	}
	lines := make([]inventorycontract.ReserveStockLine, 0, len(items))
	for _, it := range items {
		remaining := it.Quantity - progress.shipped[it.ID] - received[it.ID]
		if remaining <= 0 {
			continue
		}
		for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
			lines = append(lines, inventorycontract.ReserveStockLine{
				ProductID: it.ProductID, VariantID: it.VariantID, SKUCode: l.SKUCode,
				Quantity: l.Qty * remaining,
			})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	logger.Scene("order").With("order_id", e.ID).With("lines", len(lines)).
		Info("release reservations")
	if remark == "" {
		remark = "订单取消 / 退款释放预占"
	}
	if rerr := s.inventory.ReleaseStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
		ProjectID:  e.ProjectID,
		SourceType: "order", SourceRef: e.OrderNo, Remark: remark, Lines: lines,
	}); rerr != nil {

		return mapStockError(rerr)
	}
	return nil
}

func transitionError(from, to string) string {
	switch from {
	case ordermodel.OrderStatusCancelled:
		return orderenums.ErrAlreadyCancelled
	case ordermodel.OrderStatusRefunded:
		return orderenums.ErrAlreadyRefunded
	case ordermodel.OrderStatusCompleted:
		if to == ordermodel.OrderStatusCancelled {
			return orderenums.ErrOrderNotCancellable
		}
	case ordermodel.OrderStatusShipped:
		if to == ordermodel.OrderStatusCancelled {
			return orderenums.ErrOrderNotCancellable
		}
	case ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid:
		if to == ordermodel.OrderStatusRefunded {
			return orderenums.ErrOrderNotRefundable
		}
	}
	return orderenums.ErrStatusTransition
}

const maxAdminNoteLen = 500

func (s *Service) UpdateOrderNote(ctx context.Context, req *orderdto.UpdateOrderNoteReq) (res *orderdto.OrderResp, err error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	note := strings.TrimSpace(req.AdminNote)
	if len(note) > maxAdminNoteLen {
		return nil, orderenums.Err(orderenums.ErrNoteTooLong)
	}

	projectID, perr := s.locateOrderProject(ctx, req.OrderID)
	if perr != nil {
		return nil, perr
	}
	head, err := s.orders.GetByID(ctx, req.OrderID, projectID)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if err = rls.InProjectScope(ctx, s.orders.DB(ctx), head.ProjectID, func(tx *gorm.DB) error {
		return s.orders.PatchTx(ctx, tx, head.ProjectID, head.ID, map[string]any{
			"admin_note":  note,
			"update_time": time.Now(),
		})
	}); err != nil {
		return nil, err
	}
	updated, err := s.orders.GetByID(ctx, head.ID, head.ProjectID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if note != "" {
		if st, serr := s.GetOrderNotifySettings(ctx, head.ProjectID); serr == nil {
			s.sendOrderMail(ctx, head.ProjectID, head.ID, st.NoteTemplate, map[string]any{"note": note})
		}
	}
	return toOrderResp(updated), nil
}

const (
	pendingOrderTTL = 30 * time.Minute

	pendingOrderExpiryInterval = 15 * time.Minute

	pendingOrderExpiryBatch = 100
)

func (s *Service) ExpirePendingOrders(ctx context.Context, olderThan time.Duration, batchSize int) (expired int, err error) {
	useProjectSettings := olderThan <= 0
	if batchSize <= 0 {
		batchSize = pendingOrderExpiryBatch
	}

	projectIDs, perr := s.projectIDs(ctx)
	if perr != nil {
		return 0, perr
	}
	now := time.Now()
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ttl := olderThan
		if useProjectSettings {
			ttl = pendingOrderTTL
			if st, serr := s.GetOrderSettings(ctx, projectID); serr == nil && st != nil && st.UnpaidCancelMinutes > 0 {
				ttl = time.Duration(st.UnpaidCancelMinutes) * time.Minute
			}
		}
		cutoff := now.Add(-ttl)
		list, lerr := s.orders.ListPendingCreatedBefore(ctx, projectID, cutoff, batchSize)
		if lerr != nil {
			return expired, lerr
		}
		for _, o := range list {
			if ctx.Err() != nil {
				return expired, nil
			}
			_, cerr := s.CancelOrder(ctx, &orderdto.CancelOrderReq{
				OrderID:      o.ID,
				ProjectID:    projectID,
				Reason:       "待付款超时自动取消",
				OperatorType: ordermodel.OperatorTypeSystem,
			})
			if cerr != nil {
				logger.Scene("order").With("order_id", o.ID).With("order_no", o.OrderNo).
					Warn("待付款超时取消失败（下轮重试）: " + cerr.Error())
				continue
			}
			expired++
		}
	}
	if expired > 0 {
		logger.Scene("order").With("expired", expired).Info("待付款超时订单已自动取消")
	}
	return expired, nil
}

func StartPendingOrderExpiryScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() || svc == nil {
		return func() {}
	}
	return lifecycle.PeriodicTask{
		Round: func(roundCtx context.Context) {
			// olderThan 传 0 启用各工程 order_settings.unpaid_cancel_minutes 配置。
			_, _ = svc.ExpirePendingOrders(roundCtx, 0, pendingOrderExpiryBatch)
		},
		Interval: pendingOrderExpiryInterval,
		Timeout:  2 * time.Minute,
	}.Start(ctx)
}

var _ productcontract.PurchaseChecker = (*Service)(nil)

func (s *Service) HasPurchasedProduct(ctx context.Context, projectID string, userID uint64, productID string) (purchased bool, err error) {
	productID = strings.TrimSpace(productID)
	if userID == 0 || productID == "" {
		return false, nil
	}
	if _, perr := uuid.Parse(productID); perr != nil {
		return false, nil
	}
	return s.orders.HasPurchasedProduct(ctx, strings.TrimSpace(projectID), userID, productID)
}

var _ membershipcontract.PurchaseSource = (*Service)(nil)

func (s *Service) PurchaseStatsByUserTx(ctx context.Context, tx *gorm.DB, projectID string, query membershipcontract.PurchaseStatsQuery) (map[int]map[uint64]membershipcontract.PurchaseStats, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if _, err := uuid.Parse(pid); err != nil || tx == nil || query.AsOf.IsZero() {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	windows := make([]int, 0, len(query.WindowDays))
	stats := make(map[int]map[uint64]membershipcontract.PurchaseStats, len(query.WindowDays))
	for _, days := range query.WindowDays {
		if days < 0 || days > 36500 {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if _, exists := stats[days]; exists {
			continue
		}
		windows = append(windows, days)
		stats[days] = map[uint64]membershipcontract.PurchaseStats{}
	}
	for _, userID := range query.UserIDs {
		if userID == 0 {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	rows, err := s.orders.MembershipPurchaseStatsTx(ctx, tx, pid, windows, query.AsOf, query.UserIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		stats[row.WindowDays][row.UserID] = membershipcontract.PurchaseStats{Amount: row.Amount, Orders: row.Orders}
	}
	return stats, nil
}

// encodeSnapshotSKULines 把契约快照构成编码为订单行 JSON。
func encodeSnapshotSKULines(lines []productcontract.SKUVariantLine) json.RawMessage {
	out := make([]ordermodel.SKULine, 0, len(lines))
	for _, l := range lines {
		out = append(out, ordermodel.SKULine{SKUCode: l.SKUCode, Qty: l.Qty})
	}
	return ordermodel.EncodeSKULines(out)
}

// notifyLifecycleAfterCommit 遵守真实外层事务，提交前不向客户发出取消/退款通知。
func (s *Service) notifyLifecycleAfterCommit(ctx context.Context, project string, id uint64, status string) {
	if task.InTxScope(ctx) {
		after := func() {
			mailCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			s.notifyOrderStatusMail(mailCtx, project, id, status)
		}
		if !task.AfterCommit(ctx, after) {
			after()
		}
		return
	}
	s.notifyOrderStatusMail(ctx, project, id, status)
}
