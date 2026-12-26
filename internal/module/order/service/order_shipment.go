package orderservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/facing"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
)

func (s *Service) ShipOrder(ctx context.Context, req *orderdto.ShipOrderReq) (res *orderdto.ShipmentResp, err error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if s.shipments == nil || s.carriers == nil {

		return nil, orderenums.Err(orderenums.ErrStatusTransition)
	}
	projectID, perr := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	requestID := strings.TrimSpace(req.RequestID)

	if requestID != "" {
		if existing, ferr := s.shipments.FindByRequestID(ctx, projectID, requestID); ferr != nil {
			return nil, ferr
		} else if existing != nil {
			// 幂等命中必须核验归属订单，禁止跨订单复用 requestId 静默返回其他订单发货单。
			if existing.OrderID != req.OrderID {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			return s.shipmentResp(ctx, existing), nil
		}
	}
	now := time.Now().UTC()
	var shipment *ordermodel.OrderShipmentEntity

	var terr error
	for attempt := 0; attempt < 5; attempt++ {
		shipment = nil
		terr = s.shipOnce(ctx, &shipOnceArgs{
			req: req, projectID: projectID, requestID: requestID, now: now,
		}, &shipment)
		if terr == nil {
			break
		}
		if !isShipmentNoConflict(terr) {
			break
		}

		time.Sleep(time.Millisecond)
	}
	if terr != nil {
		return nil, terr
	}
	s.notifyOrderStatusMail(ctx, projectID, req.OrderID, ordermodel.OrderStatusShipped)
	return s.shipmentResp(ctx, shipment), nil
}

type shipOnceArgs struct {
	req       *orderdto.ShipOrderReq
	projectID string
	requestID string
	now       time.Time
}

func (s *Service) shipOnce(ctx context.Context, args *shipOnceArgs, out **ordermodel.OrderShipmentEntity) error {
	req, projectID, requestID, now := args.req, args.projectID, args.requestID, args.now
	var shipment *ordermodel.OrderShipmentEntity
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}

		ctx := database.WithTxCtx(ctx, tx, projectID)
		e, lerr := s.orders.LockByIDTx(ctx, tx, projectID, req.OrderID)
		if lerr != nil {
			return lerr
		}
		if e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}

		if e.Status != ordermodel.OrderStatusPaid && e.Status != ordermodel.OrderStatusPartialShipped {
			return orderenums.Err(orderenums.ErrOrderNotShippable)
		}

		items, ierr := s.items.ListByOrderIDTx(ctx, tx, e.ID)
		if ierr != nil {
			return ierr
		}
		plan, shippedSoFar, cerr := s.planShipment(ctx, tx, projectID, e, items, req.Lines)
		if cerr != nil {
			return cerr
		}

		shipmentNo, nerr := s.nextShipmentNoTx(ctx, tx, projectID, now)
		if nerr != nil {
			return nerr
		}
		if derr := s.shipStockTx(ctx, tx, e, shipmentNo, plan); derr != nil {
			return derr
		}

		shipment = &ordermodel.OrderShipmentEntity{
			ID: uuid.NewString(), ProjectID: projectID, OrderID: e.ID,
			ShipmentNo: shipmentNo, CarrierName: strings.TrimSpace(req.CarrierName),
			TrackingNo: strings.TrimSpace(req.TrackingNo), ShippedAt: now,
			OperatorID: req.OperatorID, OperatorName: strings.TrimSpace(req.OperatorName),
			Remark: strings.TrimSpace(req.Remark), RequestID: requestID, CreateTime: now,
		}
		if cid := strings.TrimSpace(req.CarrierID); cid != "" {
			shipment.CarrierID = &cid
		}
		getCarrierName(ctx, s, projectID, shipment)
		shipItems := make([]*ordermodel.OrderShipmentItemEntity, 0, len(plan))
		for _, p := range plan {
			shipItems = append(shipItems, &ordermodel.OrderShipmentItemEntity{
				OrderItemID: p.item.ID, WarehouseID: p.warehouseID,
				StockID: p.stockID, Quantity: p.quantity,
			})
		}
		if serr := s.shipments.CreateTx(ctx, tx, shipment, shipItems); serr != nil {
			return serr
		}

		nextStatus := ordermodel.OrderStatusShipped
		if planHasRemaining(items, shippedSoFar, plan) {
			nextStatus = ordermodel.OrderStatusPartialShipped
		}

		fields := map[string]any{
			"status":       nextStatus,
			"carrier_name": shipment.CarrierName,
			"tracking_no":  shipment.TrackingNo,
			"shipped_at":   now,
			"completed_at": nil,
			"update_time":  now,
		}
		if shipment.CarrierID != nil {
			fields["carrier_id"] = *shipment.CarrierID
		}
		if uerr := s.orders.UpdateFieldsTx(ctx, tx, projectID, e.ID, fields); uerr != nil {
			return uerr
		}

		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     nextStatus,
			OperatorType: ordermodel.OperatorTypeAdmin,
			OperatorID:   uint64(req.OperatorID),
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       shipmentNo,
			CreateTime:   now,
		})
	})
	if err != nil {
		return err
	}
	*out = shipment
	return nil
}

func isShipmentNoConflict(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	return database.IsUniqueViolation(err) && strings.Contains(err.Error(), "uq_order_shipments_no")
}

func planHasRemaining(items []*ordermodel.OrderItemEntity, shippedSoFar map[uint64]int,
	plan []shipPlanLine) bool {
	sent := make(map[uint64]int, len(plan))
	for _, p := range plan {
		sent[p.item.ID] += p.quantity
	}
	for _, it := range items {
		if it.Quantity-shippedSoFar[it.ID]-sent[it.ID] > 0 {
			return true
		}
	}
	return false
}

type shipPlanLine struct {
	item        *ordermodel.OrderItemEntity
	warehouseID string
	stockID     *string
	quantity    int
}

func (s *Service) planShipment(ctx context.Context, tx *gorm.DB, projectID string,
	e *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity,
	reqLines []orderdto.ShipLineReq) ([]shipPlanLine, map[uint64]int, error) {
	if len(reqLines) == 0 {
		return nil, nil, orderenums.Err(orderenums.ErrShipLinesRequired)
	}
	if len(reqLines) > maxShipLines {
		return nil, nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	progress, err := s.shipmentProgressTx(ctx, tx, projectID, e.ID)
	if err != nil {
		return nil, nil, err
	}
	plan := make([]shipPlanLine, 0, len(reqLines))

	type key struct {
		itemID uint64
		whID   string
	}
	merged := make(map[key]*shipPlanLine, len(reqLines))
	order := make([]key, 0, len(reqLines))
	for _, line := range reqLines {
		item, ok := byID[line.OrderItemID]
		if !ok {

			return nil, nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if line.Quantity <= 0 {
			return nil, nil, orderenums.Err(orderenums.ErrQuantityInvalid)
		}
		if line.Quantity > item.Quantity-progress.allocated[item.ID] {
			return nil, nil, orderenums.Err(orderenums.ErrShipQuantityExceeded)
		}
		progress.allocated[item.ID] += line.Quantity
		whID, persist, werr := s.shipWarehouseOf(ctx, projectID, item, line.WarehouseID)
		if werr != nil {
			return nil, nil, werr
		}
		if persist {

		}
		k := key{itemID: item.ID, whID: whID}
		if existing, seen := merged[k]; seen {
			existing.quantity += line.Quantity
		} else {

			entry := &shipPlanLine{item: item, warehouseID: whID, quantity: line.Quantity}
			// 组合商品对应多行实物，不能把父变体库存行当作整套的唯一快照。
			parts := skuLinesToOutbound(item, 1)
			if len(parts) == 1 && strings.EqualFold(parts[0].SKUCode, item.SKU) {
				stockID, err := s.stockRowID(ctx, projectID, item.VariantID, whID)
				if err != nil {
					return nil, nil, err
				}
				if stockID != "" {
					entry.stockID = &stockID
				}
			}
			merged[k] = entry
			order = append(order, k)
		}
	}
	for _, k := range order {
		plan = append(plan, *merged[k])
	}
	return plan, progress.shipped, nil
}

func (s *Service) shipWarehouseOf(ctx context.Context, projectID string, item *ordermodel.OrderItemEntity,
	requested string) (warehouseID string, needPersist bool, err error) {
	if s.inventory == nil {
		return "", false, orderenums.Err(orderenums.ErrShipWarehouseRequired)
	}
	requested = strings.TrimSpace(requested)
	ref, rerr := s.inventory.ResolveWarehouse(ctx, projectID, requested)
	if rerr != nil {
		if facing.KeyOf(rerr) == inventoryenums.ErrWarehouseDefaultMissing {
			return "", false, orderenums.Err(orderenums.ErrShipWarehouseRequired)
		}
		return "", false, rerr
	}
	if ref == nil || strings.TrimSpace(ref.ID) == "" {
		return "", false, orderenums.Err(orderenums.ErrShipWarehouseRequired)
	}
	return ref.ID, requested == "", nil
}

func (s *Service) stockRowID(ctx context.Context, projectID, variantID, warehouseID string) (string, error) {
	if s.inventory == nil {
		return "", nil
	}
	return s.inventory.LocateStockRow(ctx, projectID, variantID, warehouseID)
}

func (s *Service) shipStockTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity,
	shipmentNo string, plan []shipPlanLine) error {
	if s.inventory == nil {
		return nil
	}
	lines := make([]inventorycontract.StockChangeLineReq, 0, len(plan))
	for _, p := range plan {
		// 发货明细按购买件数记，实物出库按下单时冻结的 SKU 构成展开，与预占同口径。
		for _, part := range skuLinesToOutbound(p.item, p.quantity) {
			line := inventorycontract.StockChangeLineReq{SKUCode: part.SKUCode, Quantity: part.Quantity, WarehouseID: p.warehouseID}
			if strings.EqualFold(part.SKUCode, p.item.SKU) {
				line.ProductID, line.VariantID = p.item.ProductID, p.item.VariantID
			}
			lines = append(lines, line)
		}
	}
	derr := s.inventory.DeductStockTx(ctx, tx, &inventorycontract.DeductStockReq{
		ProjectID:  e.ProjectID,
		ReasonCode: "sale_out",

		SourceType: "order_shipment", ReservationRef: e.OrderNo,

		SourceRef: shipmentNo,
		Remark:    "订单发货",
		Lines:     lines,
	})
	if derr != nil {

		return mapStockError(derr)
	}
	return nil
}

func (s *Service) nextShipmentNoTx(ctx context.Context, tx *gorm.DB, projectID string,
	now time.Time) (string, error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	prefix := "SH" + now.Format("20060102")
	seq, err := s.shipments.NextShipmentSeqTx(ctx, tx, projectID, prefix, dayStart, dayEnd)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%06d", prefix, seq), nil
}

func (s *Service) shipmentResp(ctx context.Context, e *ordermodel.OrderShipmentEntity) *orderdto.ShipmentResp {
	if e == nil {
		return nil
	}
	resp := &orderdto.ShipmentResp{
		ID: e.ID, ShipmentNo: e.ShipmentNo, OrderID: e.OrderID,
		CarrierName: e.CarrierName, TrackingNo: e.TrackingNo,
		ShippedAt:  e.ShippedAt.Format(time.RFC3339),
		OperatorID: e.OperatorID, OperatorName: e.OperatorName,
		Remark: e.Remark, RequestID: e.RequestID,
	}
	if e.CarrierID != nil {
		resp.CarrierID = *e.CarrierID
	}
	return resp
}

func getCarrierName(ctx context.Context, s *Service, projectID string, e *ordermodel.OrderShipmentEntity) {
	if e == nil || e.CarrierID == nil || strings.TrimSpace(e.CarrierName) != "" {
		return
	}
	if s.carriers == nil {
		return
	}
	if c, err := s.carriers.Get(ctx, *e.CarrierID, projectID); err == nil && c != nil {
		e.CarrierName = c.Name
	}
}

func (s *Service) ListShipments(ctx context.Context, req *orderdto.ListShipmentReq) (list []*orderdto.ShipmentResp, err error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if s.shipments == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	rows, err := s.shipments.ListByOrder(ctx, projectID, req.OrderID)
	if err != nil {
		return nil, err
	}
	list = make([]*orderdto.ShipmentResp, 0, len(rows))
	for _, r := range rows {
		if r.ProjectID != projectID {
			continue
		}
		list = append(list, s.shipmentResp(ctx, r))
	}
	return list, nil
}

const maxShipLines = 200

// 已发只计直发与已发包，剩余可安排量还须扣除未取消的待发包。
type shipmentProgress struct {
	allocated, shipped map[uint64]int
	latest             map[uint64]string
}

func shipmentProgressOf(rows []ordermodel.ShipmentProgress) shipmentProgress {
	out := shipmentProgress{allocated: map[uint64]int{}, shipped: map[uint64]int{}, latest: map[uint64]string{}}
	for _, row := range rows {
		out.allocated[row.ItemID] = row.Direct + row.Planned
		out.shipped[row.ItemID] = row.Direct + row.Packed
		out.latest[row.OrderID] = row.LatestShipmentNo
	}
	return out
}

func (s *Service) shipmentProgressTx(ctx context.Context, tx *gorm.DB, project string, orderID uint64) (shipmentProgress, error) {
	rows, err := s.shipments.ProgressTx(ctx, tx, project, []uint64{orderID})
	return shipmentProgressOf(rows), err
}
