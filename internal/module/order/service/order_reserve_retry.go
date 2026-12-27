package orderservice

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

const (
	reserveFailureSKUPrefix = "库存不足，预占失败；缺货 SKU："
	reserveFailureBaseMsg   = "库存不足，预占失败"
	spOrderReserve          = "sp_order_reserve"
	spOrderRetryReserve     = "sp_order_retry_reserve"
)

func normalizeReserveStatus(raw string) string {
	switch strings.TrimSpace(raw) {
	case ordermodel.ReserveStatusFailed:
		return ordermodel.ReserveStatusFailed
	case ordermodel.ReserveStatusNone:
		return ordermodel.ReserveStatusNone
	default:
		return ordermodel.ReserveStatusReserved
	}
}

func isStockShortageError(err error) bool {
	if err == nil {
		return false
	}
	switch facing.KeyOf(err) {
	case orderenums.ErrStockInsufficient, "ErrStockLow", "ErrStkTooLow", "ErrStockMissing":
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "ErrStockLow") ||
		strings.Contains(msg, "ErrStkTooLow") ||
		strings.Contains(msg, "ErrStockMissing") ||
		strings.Contains(msg, orderenums.ErrStockInsufficient)
}

func buildOrderReserveLines(items []*ordermodel.OrderItemEntity) []inventorycontract.ReserveStockLine {
	lines := make([]inventorycontract.ReserveStockLine, 0, len(items))
	for _, it := range items {
		if it == nil || it.Quantity <= 0 {
			continue
		}
		decoded := ordermodel.DecodeSKULines(it.SKULines)
		if len(decoded) > 0 {
			for _, l := range decoded {
				lines = append(lines, inventorycontract.ReserveStockLine{
					ProductID: it.ProductID,
					VariantID: it.VariantID,
					SKUCode:   l.SKUCode,
					Quantity:  l.Qty * it.Quantity,
				})
			}
			continue
		}
		if sku := strings.TrimSpace(it.SKU); sku != "" {
			lines = append(lines, inventorycontract.ReserveStockLine{
				ProductID: it.ProductID,
				VariantID: it.VariantID,
				SKUCode:   sku,
				Quantity:  it.Quantity,
			})
		}
	}
	return lines
}

func extractShortageSKUs(lines []inventorycontract.ReserveStockLine, cause error) []string {
	var be facing.BlockedError
	if cause != nil && errors.As(cause, &be) {
		var fromErr []string
		seen := make(map[string]struct{})
		for _, item := range be.BlockedItems() {
			code := strings.ToUpper(strings.TrimSpace(item.Name))
			if code == "" {
				continue
			}
			if _, ok := seen[code]; ok {
				continue
			}
			seen[code] = struct{}{}
			fromErr = append(fromErr, code)
		}
		if len(fromErr) > 0 {
			return fromErr
		}
	}
	seen := make(map[string]struct{}, len(lines))
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}

func formatReserveFailureError(skus []string, _ error) string {
	clean := make([]string, 0, len(skus))
	seen := make(map[string]struct{}, len(skus))
	for _, raw := range skus {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		clean = append(clean, code)
	}
	if len(clean) == 0 {
		return reserveFailureBaseMsg
	}
	return reserveFailureSKUPrefix + strings.Join(clean, ", ")
}

// ParseMissingSKUsFromFulfillError 从 fulfill_error 解析缺货 SKU 编码列表（去重保序），供模板直接渲染仓库补货入口。
func ParseMissingSKUsFromFulfillError(fulfillError string) []string {
	raw := strings.TrimSpace(fulfillError)
	if raw == "" {
		return nil
	}
	segment := ""
	for _, marker := range []string{"缺货 SKU：", "缺货SKU：", "SKU：", "SKU:"} {
		if idx := strings.Index(raw, marker); idx >= 0 {
			segment = raw[idx+len(marker):]
			break
		}
	}
	if segment == "" {
		return nil
	}
	if cut := strings.IndexAny(segment, "；;\r\n"); cut >= 0 {
		segment = segment[:cut]
	}
	parts := strings.FieldsFunc(segment, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ' ' || r == '\t'
	})
	if len(parts) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		code := strings.ToUpper(strings.TrimSpace(p))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isRetryableReserveOrderStatus(status string) bool {
	switch status {
	case ordermodel.OrderStatusCancelled,
		ordermodel.OrderStatusRefunded,
		ordermodel.OrderStatusCompleted,
		ordermodel.OrderStatusFailed:
		return false
	default:
		return true
	}
}

func canRetryReserve(head *ordermodel.OrderEntity) bool {
	if head == nil || head.FrozenAt != nil {
		return false
	}
	if normalizeReserveStatus(head.ReserveStatus) == ordermodel.ReserveStatusReserved {
		return false
	}
	return isRetryableReserveOrderStatus(head.Status)
}

type draftReserveOps struct {
	reserve    func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	savePoint  func(tx *gorm.DB, name string) error
	rollbackTo func(tx *gorm.DB, name string) error
	patchOrder func(ctx context.Context, tx *gorm.DB, projectID string, id uint64, fields map[string]any) error
	createLog  func(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderStatusLogEntity) error
}

// reserveOrderDraftTx 在建单/导入事务内执行库存预占；若开启 allow_unreserved_order 且遇库存不足，
// 则回滚预占保存点、保留订单并写入 reserve_status='failed'、缺货 SKU 说明及状态日志。
func (s *Service) reserveOrderDraftTx(ctx context.Context, tx *gorm.DB, d *orderDraft) error {
	if s.inventory == nil || d == nil || d.head == nil {
		return nil
	}
	return reserveOrderDraftWithOps(ctx, tx, d, draftReserveOps{
		reserve: s.inventory.ReserveStockTx,
		savePoint: func(tx *gorm.DB, name string) error {
			if tx == nil {
				return nil
			}
			return tx.SavePoint(name).Error
		},
		rollbackTo: func(tx *gorm.DB, name string) error {
			if tx == nil {
				return nil
			}
			return tx.RollbackTo(name).Error
		},
		patchOrder: s.orders.PatchTx,
		createLog:  s.logs.CreateTx,
	})
}

func reserveOrderDraftWithOps(ctx context.Context, tx *gorm.DB, d *orderDraft, ops draftReserveOps) error {
	if d == nil || d.head == nil || ops.reserve == nil {
		return nil
	}
	lines := buildOrderReserveLines(d.items)
	if len(lines) == 0 {
		return nil
	}
	if d.allowUnreserved && ops.savePoint != nil {
		if spErr := ops.savePoint(tx, spOrderReserve); spErr != nil {
			return spErr
		}
	}
	rawErr := ops.reserve(ctx, tx, &inventorycontract.ReserveStockReq{
		ProjectID:  d.projectID,
		SourceType: "order",
		SourceRef:  d.head.OrderNo,
		Remark:     "订单预占",
		Lines:      lines,
	})
	if rawErr == nil {
		d.head.ReserveStatus = ordermodel.ReserveStatusReserved
		d.head.FulfillError = ""
		return nil
	}
	if !d.allowUnreserved || !isStockShortageError(rawErr) {
		return mapStockError(rawErr)
	}
	if ops.rollbackTo != nil {
		if rbErr := ops.rollbackTo(tx, spOrderReserve); rbErr != nil {
			return errors.Join(rawErr, rbErr)
		}
	}
	errMsg := formatReserveFailureError(extractShortageSKUs(lines, rawErr), rawErr)
	if uerr := ops.patchOrder(ctx, tx, d.projectID, d.head.ID, map[string]any{
		"reserve_status": ordermodel.ReserveStatusFailed,
		"fulfill_error":  errMsg,
		"update_time":    d.now,
	}); uerr != nil {
		return uerr
	}
	d.head.ReserveStatus = ordermodel.ReserveStatusFailed
	d.head.FulfillError = errMsg
	return ops.createLog(ctx, tx, &ordermodel.OrderStatusLogEntity{
		OrderID:      d.head.ID,
		FromStatus:   d.head.Status,
		ToStatus:     d.head.Status,
		OperatorType: operatorTypeOf(d.head.CreatedVia),
		OperatorID:   d.head.CreateBy,
		Remark:       "库存预占异常：" + errMsg,
		CreateTime:   d.now,
	})
}

// OrderReserveDrawerData 组装预占异常处理抽屉数据（缺货原因、缺货 SKU 编码及重试资格）。
func (s *Service) OrderReserveDrawerData(ctx context.Context, projectID string, orderID uint64) (*orderdto.OrderReserveDrawerResp, error) {
	if orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return nil, err
	}
	head, err := s.orders.GetByID(ctx, orderID, pid)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	items, err := s.items.ListByOrderID(ctx, head.ID)
	if err != nil {
		return nil, err
	}
	return buildOrderReserveDrawerResp(pid, head, items), nil
}

func buildOrderReserveDrawerResp(projectID string, head *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity) *orderdto.OrderReserveDrawerResp {
	reserveStatus := normalizeReserveStatus(head.ReserveStatus)
	missing := ParseMissingSKUsFromFulfillError(head.FulfillError)
	if len(missing) == 0 && reserveStatus == ordermodel.ReserveStatusFailed {
		missing = extractShortageSKUs(buildOrderReserveLines(items), nil)
	}
	return &orderdto.OrderReserveDrawerResp{
		SelectedProject: projectID,
		OrderID:         head.ID,
		OrderNo:         head.OrderNo,
		Status:          head.Status,
		ReserveStatus:   reserveStatus,
		FulfillError:    head.FulfillError,
		MissingSKUs:     missing,
		CanRetry:        canRetryReserve(head),
	}
}

type retryReserveStore interface {
	Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error
	LockOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	ListItemsTx(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	SavePoint(tx *gorm.DB, name string) error
	RollbackTo(tx *gorm.DB, name string) error
	ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	PatchOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	CreateLogTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderStatusLogEntity) error
	AutoDispatchEnabled(ctx context.Context, projectID string) bool
	TryAutoDispatch(ctx context.Context, projectID string, orderID uint64, operatorID uint64, operatorName string) error
}

type serviceRetryReserveStore struct {
	s *Service
}

func (st *serviceRetryReserveStore) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return st.s.orders.Transaction(ctx, fn)
}

func (st *serviceRetryReserveStore) LockOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	return st.s.orders.LockByIDTx(ctx, tx, projectID, orderID)
}

func (st *serviceRetryReserveStore) ListItemsTx(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error) {
	return st.s.items.ListByOrderIDTx(ctx, tx, orderID)
}

func (st *serviceRetryReserveStore) SavePoint(tx *gorm.DB, name string) error {
	if tx == nil {
		return nil
	}
	return tx.SavePoint(name).Error
}

func (st *serviceRetryReserveStore) RollbackTo(tx *gorm.DB, name string) error {
	if tx == nil {
		return nil
	}
	return tx.RollbackTo(name).Error
}

func (st *serviceRetryReserveStore) ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error {
	if st.s.inventory == nil {
		return orderenums.Err(orderenums.ErrStockUnavailable)
	}
	return st.s.inventory.ReserveStockTx(ctx, tx, req)
}

func (st *serviceRetryReserveStore) PatchOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error {
	return st.s.orders.PatchTx(ctx, tx, projectID, orderID, fields)
}

func (st *serviceRetryReserveStore) CreateLogTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderStatusLogEntity) error {
	return st.s.logs.CreateTx(ctx, tx, e)
}

func (st *serviceRetryReserveStore) AutoDispatchEnabled(ctx context.Context, projectID string) bool {
	settings, err := st.s.GetOrderSettings(ctx, projectID)
	return err == nil && settings != nil && settings.AutoDispatchOnReserved
}

func (st *serviceRetryReserveStore) TryAutoDispatch(ctx context.Context, projectID string, orderID uint64, operatorID uint64, operatorName string) error {
	return st.s.TryAutoDispatch(ctx, projectID, orderID, operatorID, operatorName)
}

// RetryReserve 对库存预占异常订单执行一键重试预占：
// 锁单校验状态 -> 幂等放行已预占 -> 重试库存预占 -> 失败写回最新缺货 SKU 原因；
// 成功后转 reserved 并写日志；若已支付且开启自动推仓开关，立即触发 TryAutoDispatch。
func (s *Service) RetryReserve(ctx context.Context, projectID string, orderID uint64, operatorID uint64, operatorName string) error {
	if orderID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return err
	}
	return retryReserveWithStore(ctx, &serviceRetryReserveStore{s: s}, pid, orderID, operatorID, operatorName)
}

func retryReserveWithStore(ctx context.Context, store retryReserveStore, projectID string, orderID uint64,
	operatorID uint64, operatorName string) error {
	if orderID == 0 || strings.TrimSpace(projectID) == "" || store == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	opName := strings.TrimSpace(operatorName)
	opType := ordermodel.OperatorTypeAdmin
	if operatorID == 0 && opName == "" {
		opType = ordermodel.OperatorTypeSystem
	}

	var (
		reserveFailErr          error
		shouldCheckAutoDispatch bool
	)
	now := time.Now()
	err := store.Transaction(ctx, func(tx *gorm.DB) error {
		txCtx := ctx
		if tx != nil && !database.InTx(ctx) {
			txCtx = database.WithTxCtx(ctx, tx, projectID)
		}
		e, lerr := store.LockOrderTx(txCtx, tx, projectID, orderID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if normalizeReserveStatus(e.ReserveStatus) == ordermodel.ReserveStatusReserved {
			return nil
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if !isRetryableReserveOrderStatus(e.Status) {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}

		items, ierr := store.ListItemsTx(txCtx, tx, e.ID)
		if ierr != nil {
			return ierr
		}
		lines := buildOrderReserveLines(items)
		if len(lines) > 0 {
			if spErr := store.SavePoint(tx, spOrderRetryReserve); spErr != nil {
				return spErr
			}
			rErr := store.ReserveStockTx(txCtx, tx, &inventorycontract.ReserveStockReq{
				ProjectID:  projectID,
				SourceType: "order",
				SourceRef:  e.OrderNo,
				Remark:     "重试订单预占",
				Lines:      lines,
			})
			if rErr != nil {
				if rbErr := store.RollbackTo(tx, spOrderRetryReserve); rbErr != nil {
					return errors.Join(rErr, rbErr)
				}
				if isStockShortageError(rErr) {
					errMsg := formatReserveFailureError(extractShortageSKUs(lines, rErr), rErr)
					if uerr := store.PatchOrderTx(txCtx, tx, projectID, e.ID, map[string]any{
						"reserve_status": ordermodel.ReserveStatusFailed,
						"fulfill_error":  errMsg,
						"update_time":    now,
					}); uerr != nil {
						return uerr
					}
					if cerr := store.CreateLogTx(txCtx, tx, &ordermodel.OrderStatusLogEntity{
						OrderID:      e.ID,
						FromStatus:   e.Status,
						ToStatus:     e.Status,
						OperatorType: opType,
						OperatorID:   operatorID,
						OperatorName: opName,
						Remark:       "重试库存预占失败：" + errMsg,
						CreateTime:   now,
					}); cerr != nil {
						return cerr
					}
					reserveFailErr = mapStockError(rErr)
					return nil
				}
				return mapStockError(rErr)
			}
		}

		if uerr := store.PatchOrderTx(txCtx, tx, projectID, e.ID, map[string]any{
			"reserve_status": ordermodel.ReserveStatusReserved,
			"fulfill_error":  "",
			"update_time":    now,
		}); uerr != nil {
			return uerr
		}
		if cerr := store.CreateLogTx(txCtx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     e.Status,
			OperatorType: opType,
			OperatorID:   operatorID,
			OperatorName: opName,
			Remark:       "重试库存预占成功",
			CreateTime:   now,
		}); cerr != nil {
			return cerr
		}
		shouldCheckAutoDispatch = e.Status == ordermodel.OrderStatusPaid
		return nil
	})
	if err != nil {
		return err
	}
	if reserveFailErr != nil {
		return reserveFailErr
	}
	if shouldCheckAutoDispatch && store.AutoDispatchEnabled(ctx, projectID) {
		if derr := store.TryAutoDispatch(ctx, projectID, orderID, operatorID, opName); derr != nil {
			logger.Scene("order").With("order_id", orderID).Error(derr, "预占恢复后自动推仓失败（预占已生效）")
		}
	}
	return nil
}
