package orderservice

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/rls"
)

const autoDispatchLogRemark = "库存充足自动推仓"

// collectOrderSKUList 收集订单中全部顶层待发行对应的 SKU 编码；
// 若没有可发行或存在无有效 SKU 的订单行，返回 (nil, false)。
func collectOrderSKUList(items []*ordermodel.OrderItemEntity) ([]string, bool) {
	seen := make(map[string]struct{}, len(items))
	skus := make([]string, 0, len(items))
	shippableCount := 0
	for _, it := range items {
		if it == nil || it.ParentItemID != nil || it.Quantity <= 0 {
			continue
		}
		shippableCount++
		decoded := ordermodel.DecodeSKULines(it.SKULines)
		if len(decoded) > 0 {
			lineValid := 0
			for _, l := range decoded {
				code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
				if code == "" || l.Qty <= 0 {
					return nil, false
				}
				lineValid++
				if _, ok := seen[code]; !ok {
					seen[code] = struct{}{}
					skus = append(skus, code)
				}
			}
			if lineValid == 0 {
				return nil, false
			}
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(it.SKU))
		if code == "" {
			return nil, false
		}
		if _, ok := seen[code]; !ok {
			seen[code] = struct{}{}
			skus = append(skus, code)
		}
	}
	if shippableCount == 0 || len(skus) == 0 {
		return nil, false
	}
	return skus, true
}

type autoDispatchStore interface {
	GetOrder(ctx context.Context, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	ListItems(ctx context.Context, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	AllSKUsNormal(ctx context.Context, projectID string, skuCodes []string) (bool, bool, error)
	Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error
	LockOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	ListPackagePlansTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) ([]*ordermodel.PackagePlanEntity, error)
	ListItemsTx(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	ShipmentProgressTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (shipmentProgress, error)
	CreateOutboundTx(ctx context.Context, tx *gorm.DB, draft *inventorycontract.OutboundDraft) error
	CreatePackagePlansTx(ctx context.Context, tx *gorm.DB, plans []*ordermodel.PackagePlanEntity, items []*ordermodel.PackagePlanItemEntity) error
	PatchOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	CreateLogTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderStatusLogEntity) error
	NotifyReadyToShip(ctx context.Context, projectID string, orderID uint64)
}

type serviceAutoDispatchStore struct {
	s *Service
}

func (st *serviceAutoDispatchStore) GetOrder(ctx context.Context, projectID string, orderID uint64) (*ordermodel.OrderEntity, error) {
	return st.s.orders.GetByID(ctx, orderID, projectID)
}

func (st *serviceAutoDispatchStore) ListItems(ctx context.Context, orderID uint64) ([]*ordermodel.OrderItemEntity, error) {
	return st.s.items.ListByOrderID(ctx, orderID)
}

func (st *serviceAutoDispatchStore) AllSKUsNormal(ctx context.Context, projectID string, skuCodes []string) (bool, bool, error) {
	checker, ok := st.s.inventory.(inventorycontract.WarehouseSKUNormalChecker)
	if !ok {
		return false, false, nil
	}
	normal, err := checker.AllSKUsNormal(ctx, projectID, skuCodes)
	return normal, true, err
}

func (st *serviceAutoDispatchStore) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return st.s.orders.Transaction(ctx, fn)
}

func (st *serviceAutoDispatchStore) LockOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	return st.s.orders.LockByIDTx(ctx, tx, projectID, orderID)
}

func (st *serviceAutoDispatchStore) ListPackagePlansTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) ([]*ordermodel.PackagePlanEntity, error) {
	return st.s.orders.ListPackagePlansTx(ctx, tx, projectID, orderID)
}

func (st *serviceAutoDispatchStore) ListItemsTx(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error) {
	return st.s.items.ListByOrderIDTx(ctx, tx, orderID)
}

func (st *serviceAutoDispatchStore) ShipmentProgressTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (shipmentProgress, error) {
	if st.s.shipments == nil {
		return shipmentProgress{allocated: map[uint64]int{}, shipped: map[uint64]int{}, latest: map[uint64]string{}}, nil
	}
	return st.s.shipmentProgressTx(ctx, tx, projectID, orderID)
}

func (st *serviceAutoDispatchStore) CreateOutboundTx(ctx context.Context, tx *gorm.DB, draft *inventorycontract.OutboundDraft) error {
	_, err := st.s.inventory.CreateOutboundTx(ctx, tx, draft)
	return err
}

func (st *serviceAutoDispatchStore) CreatePackagePlansTx(ctx context.Context, tx *gorm.DB, plans []*ordermodel.PackagePlanEntity, items []*ordermodel.PackagePlanItemEntity) error {
	return st.s.orders.CreatePackagePlansTx(ctx, tx, plans, items)
}

func (st *serviceAutoDispatchStore) PatchOrderTx(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error {
	return st.s.orders.PatchTx(ctx, tx, projectID, orderID, fields)
}

func (st *serviceAutoDispatchStore) CreateLogTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderStatusLogEntity) error {
	return st.s.logs.CreateTx(ctx, tx, e)
}

func (st *serviceAutoDispatchStore) NotifyReadyToShip(ctx context.Context, projectID string, orderID uint64) {
	st.s.notifyOrderStatusMail(ctx, projectID, orderID, ordermodel.OrderStatusReadyToShip)
}

// TryAutoDispatch 在订单满足「已支付 + 已预占 + 尚无有效分包 + 全行 SKU 有效 + 仓库 SKU 状态全部正常」时，
// 自动按全量未分配行生成默认 1 号包裹方案、向仓库创建待发包，并将订单推进至 ready_to_ship。
// 不满足任一前置条件时静默跳过，不报错。
func (s *Service) TryAutoDispatch(ctx context.Context, projectID string, orderID uint64, operatorID uint64, operatorName string) error {
	if orderID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if s == nil || s.inventory == nil || s.orders == nil || s.items == nil || s.logs == nil {
		return nil
	}
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return err
	}
	return tryAutoDispatchWithStore(ctx, &serviceAutoDispatchStore{s: s}, pid, orderID, operatorID, operatorName)
}

func tryAutoDispatchWithStore(ctx context.Context, store autoDispatchStore, projectID string, orderID uint64,
	operatorID uint64, operatorName string) error {
	if orderID == 0 || strings.TrimSpace(projectID) == "" || store == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}

	head, err := store.GetOrder(ctx, projectID, orderID)
	if err != nil || head == nil {
		return err
	}
	if head.FrozenAt != nil || head.Status != ordermodel.OrderStatusPaid ||
		normalizeReserveStatus(head.ReserveStatus) != ordermodel.ReserveStatusReserved {
		return nil
	}

	items, err := store.ListItems(ctx, head.ID)
	if err != nil {
		return err
	}
	skuCodes, ok := collectOrderSKUList(items)
	if !ok {
		return nil
	}
	normal, supported, err := store.AllSKUsNormal(ctx, projectID, skuCodes)
	if err != nil {
		return err
	}
	if !supported || !normal {
		return nil
	}

	opName := strings.TrimSpace(operatorName)
	opType := ordermodel.OperatorTypeSystem
	if operatorID > 0 || opName != "" {
		opType = ordermodel.OperatorTypeAdmin
	}

	now := time.Now()
	dispatched := false
	if err := store.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := store.LockOrderTx(ctx, tx, projectID, orderID)
		if lerr != nil || e == nil {
			return lerr
		}
		if e.FrozenAt != nil || e.Status != ordermodel.OrderStatusPaid ||
			normalizeReserveStatus(e.ReserveStatus) != ordermodel.ReserveStatusReserved {
			return nil
		}

		plans, perr := store.ListPackagePlansTx(ctx, tx, projectID, e.ID)
		if perr != nil {
			return perr
		}
		lastNo := 0
		for _, p := range plans {
			if p == nil {
				continue
			}
			if p.PackageNo > lastNo {
				lastNo = p.PackageNo
			}
			if p.Status != "cancelled" {
				// 已有有效分包方案，避免重复推仓。
				return nil
			}
		}

		txItems, ierr := store.ListItemsTx(ctx, tx, e.ID)
		if ierr != nil {
			return ierr
		}
		if _, valid := collectOrderSKUList(txItems); !valid {
			return nil
		}

		progress, serr := store.ShipmentProgressTx(ctx, tx, projectID, e.ID)
		if serr != nil {
			return serr
		}

		pkgNo := lastNo + 1
		planID := uuid.NewString()
		plan := &ordermodel.PackagePlanEntity{
			ID:                planID,
			ProjectID:         projectID,
			OrderID:           e.ID,
			PackageNo:         pkgNo,
			Sort:              len(plans),
			Status:            "planned",
			OutboundSourceRef: fmt.Sprintf("%s/P%d", e.OrderNo, pkgNo),
			Remark:            autoDispatchLogRemark,
			CreateTime:        now,
			UpdateTime:        now,
		}

		planItems := make([]*ordermodel.PackagePlanItemEntity, 0, len(txItems))
		outboundLines := make([]inventorycontract.OutboundLine, 0, len(txItems))
		for _, it := range txItems {
			if it == nil || it.ParentItemID != nil || it.Quantity <= 0 {
				continue
			}
			remain := it.Quantity - progress.allocated[it.ID]
			if remain <= 0 {
				continue
			}
			planItems = append(planItems, &ordermodel.PackagePlanItemEntity{
				ID:            uuid.NewString(),
				ProjectID:     projectID,
				PackagePlanID: planID,
				OrderItemID:   it.ID,
				Quantity:      remain,
				CreateTime:    now,
			})
			outboundLines = append(outboundLines, skuLinesToOutbound(it, remain)...)
		}
		if len(planItems) == 0 || len(outboundLines) == 0 {
			return nil
		}

		if cerr := store.CreateOutboundTx(ctx, tx, &inventorycontract.OutboundDraft{
			ProjectID:        projectID,
			SourceRef:        plan.OutboundSourceRef,
			ReservationRef:   e.OrderNo,
			ReceiverName:     e.ShipName,
			ReceiverPhone:    e.ShipPhone,
			ReceiverCountry:  e.ShipCountry,
			ReceiverProvince: e.ShipProvince,
			ReceiverCity:     e.ShipCity,
			ReceiverDistrict: e.ShipDistrict,
			ReceiverAddress:  e.ShipAddress,
			ReceiverZip:      e.ShipZip,
			Currency:         e.Currency,
			Remark:           autoDispatchLogRemark,
			OperatorID:       operatorIDText(operatorID),
			OperatorName:     opName,
			Lines:            outboundLines,
		}); cerr != nil {
			return cerr
		}

		if cerr := store.CreatePackagePlansTx(ctx, tx, []*ordermodel.PackagePlanEntity{plan}, planItems); cerr != nil {
			return cerr
		}
		if uerr := store.PatchOrderTx(ctx, tx, projectID, e.ID, map[string]any{
			"status":      ordermodel.OrderStatusReadyToShip,
			"update_time": now,
		}); uerr != nil {
			return uerr
		}
		if lerr := store.CreateLogTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     ordermodel.OrderStatusReadyToShip,
			OperatorType: opType,
			OperatorID:   operatorID,
			OperatorName: opName,
			Remark:       autoDispatchLogRemark,
			CreateTime:   now,
		}); lerr != nil {
			return lerr
		}
		dispatched = true
		return nil
	}); err != nil {
		return err
	}
	if dispatched {
		store.NotifyReadyToShip(ctx, projectID, orderID)
	}
	return nil
}
