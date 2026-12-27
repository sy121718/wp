package inventoryservice

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
)

// TaskOutboundShippedNotify 是出库发包冻结后可靠推进订单履约的持久化队列任务类型。
const TaskOutboundShippedNotify = "inventory:outbound_shipped_notify"

// OutboundShippedPayload 是发包通知任务载荷。
type OutboundShippedPayload struct {
	ProjectID string `json:"project_id"`
	SourceRef string `json:"source_ref"`
}

// RegisterTaskHandlers 注册库存域异步队列处理器（由组合根统一调用）。
func (s *Service) RegisterTaskHandlers() {
	if s == nil {
		return
	}
	queue.Register(TaskOutboundShippedNotify, s.handleOutboundShippedNotify)
}

func (s *Service) handleOutboundShippedNotify(ctx context.Context, raw []byte) error {
	if s == nil || s.shippedListener == nil {
		return nil
	}
	var p OutboundShippedPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if strings.TrimSpace(p.ProjectID) == "" || strings.TrimSpace(p.SourceRef) == "" {
		return nil
	}
	return s.shippedListener.OutboundShipped(ctx, p.ProjectID, p.SourceRef)
}

// CreateOutboundOrder 由订单侧（经不透明 source_ref）创建出库单：只记待发包与收件资料，不扣库存。
func (s *Service) CreateOutboundOrder(ctx context.Context, req *inventorydto.CreateOutboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var entity *inventorymodel.OutboundOrderEntity
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		entity, err = s.createOutboundOrderTx(ctx, tx, pid, req)
		return err
	}); err != nil {
		return nil, err
	}
	return s.buildOutboundResp(ctx, pid, entity)
}

func (s *Service) createOutboundOrderTx(ctx context.Context, tx *gorm.DB, pid string, req *inventorydto.CreateOutboundReq) (*inventorymodel.OutboundOrderEntity, error) {
	if strings.TrimSpace(req.SourceRef) == "" || len(req.Lines) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
	}
	taken, terr := s.m.OutboundSourceRefExistsTx(ctx, tx, pid, req.SourceRef)
	if terr != nil {
		return nil, terr
	}
	if taken {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundSourceRefTaken)
	}
	now := time.Now().UTC()
	e := &inventorymodel.OutboundOrderEntity{
		ID: uuid.NewString(), ProjectID: pid, Code: "OUT-" + uuid.NewString()[:8], SourceRef: req.SourceRef,
		Status: outboundStatusPending, ReservationRef: req.ReservationRef,
		ReceiverName: req.ReceiverName, ReceiverPhone: req.ReceiverPhone, ReceiverCountry: req.ReceiverCountry,
		ReceiverProvince: req.ReceiverProvince, ReceiverCity: req.ReceiverCity, ReceiverDistrict: req.ReceiverDistrict,
		ReceiverAddress: req.ReceiverAddress, ReceiverZip: req.ReceiverZip,
		CarrierName: req.CarrierName, TrackingNo: req.TrackingNo,
		ShippingCurrency: orString(req.Currency, "CNY"), ShippingCost: req.ShippingCost,
		VoucherAttachments: json.RawMessage("[]"), Remark: req.Remark,
		OperatorID: req.OperatorID, OperatorName: req.OperatorName, CreateTime: now, UpdateTime: now,
	}
	items := make([]*inventorymodel.OutboundItemEntity, 0, len(req.Lines))
	for _, l := range req.Lines {
		items = append(items, &inventorymodel.OutboundItemEntity{
			ID: uuid.NewString(), ProjectID: pid, OutboundOrderID: e.ID,
			ProductName: l.ProductName, VariantLabel: l.VariantLabel, SKUCode: strings.ToUpper(strings.TrimSpace(l.SKUCode)),
			Quantity: l.Quantity, ShippedQuantity: 0, CreateTime: now,
		})
	}
	if err := s.m.CreateOutboundTx(ctx, tx, e, items); err != nil {
		return nil, err
	}
	return e, nil
}

const outboundStatusPending = "pending"

const outboundStatusShipped = "shipped"

// ShipOutbound 仓库发包：按明细选实发仓与实发数量，扣在库与预占、冻结成本快照、物流凭证必填、出库即冻结。
func (s *Service) ShipOutbound(ctx context.Context, req *inventorydto.ShipOutboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	settings, serr := s.GetInventorySettings(ctx, pid)
	if serr != nil {
		return nil, serr
	}
	attIDs, aerr := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if settings.RequireShipVoucher && len(attIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundVoucherRequired)
	}
	now := time.Now().UTC()
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockOutboundTx(ctx, tx, pid, req.ID)
		if lerr != nil || e == nil || e.ID == "" {
			return inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
		}
		if e.Status != outboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}
		items, ierr := s.m.ListOutboundItemsTx(ctx, tx, pid, e.ID)
		if ierr != nil {
			return ierr
		}
		byID := make(map[string]*inventorymodel.OutboundItemEntity, len(items))
		for _, it := range items {
			byID[it.ID] = it
		}
		// 先按明细扣减在库（出库 = 消耗预占 + 实减在库），并冻结实发仓单位成本快照。
		lines, err := outboundShipLines(req, byID)
		if err != nil {
			return err
		}
		costs, cerr := s.applyOutboundStockTx(ctx, tx, pid, e, lines)
		if cerr != nil {
			return cerr
		}
		// 回写明细：实发数量 + 实发仓 + 按批次扣减（指定批次或 FIFO）冻结实际批次加权单位成本快照。
		for i := range req.ItemID {
			it := byID[strings.TrimSpace(req.ItemID[i])]
			if it == nil {
				continue
			}
			qty := atoiSafe(quantityAt(req.ItemShipQty, i))
			wh := strings.TrimSpace(warehouseAt(req.ItemWarehouse, i))
			picks, perr := parseItemBatchPicksAt(req.ItemBatchPicks, i)
			if perr != nil {
				return perr
			}
			deductRes, berr := s.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
				ProjectID:    pid,
				WarehouseID:  wh,
				SKUCode:      it.SKUCode,
				ActionType:   batchActionOutbound,
				RefType:      "outbound_order",
				RefID:        e.ID,
				RefItemID:    it.ID,
				Quantity:     qty,
				Picks:        picks,
				Remark:       "仓库出库单 " + e.Code,
				OperatorID:   strings.TrimSpace(req.OperatorID),
				OperatorName: strings.TrimSpace(req.OperatorName),
			})
			if berr != nil {
				return berr
			}
			var unit *float64
			if deductRes != nil && (len(deductRes.Allocations) > 0 || deductRes.AvgBaseUnitCost > 0) {
				v := deductRes.AvgBaseUnitCost
				unit = &v
			} else if c, ok := costs[strings.ToUpper(it.SKUCode)+"|"+wh]; ok {
				v := c
				unit = &v
			}
			if uerr := s.m.UpdateOutboundItemShipTx(ctx, tx, pid, it.ID, wh, qty, unit, now); uerr != nil {
				return uerr
			}
		}
		e.Status = outboundStatusShipped
		e.CarrierName = strings.TrimSpace(req.CarrierName)
		e.TrackingNo = strings.TrimSpace(req.TrackingNo)
		if req.ShippingCost != "" {
			if v := parseMoney(req.ShippingCost); v != nil {
				e.ShippingCost = v
			}
		}
		// 主币种运费快照：运费币种即主币时直接取同值；外币缺汇率则留空（订单侧不猜 1）。
		if e.ShippingCost != nil {
			if strings.EqualFold(e.ShippingCurrency, i18n.GetDefaultCurrency()) {
				base := *e.ShippingCost
				e.ShippingBaseCost = &base
			} else if e.ShippingFXRate != nil {
				base := *e.ShippingCost * *e.ShippingFXRate
				e.ShippingBaseCost = &base
			}
		}
		if req.Weight != "" {
			if v := parseMoney(req.Weight); v != nil {
				e.Weight = v
			}
		}
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		attachments := make([]int64, 0, len(attIDs))
		attachments = append(attachments, attIDs...)
		if b, jerr := json.Marshal(attachments); jerr == nil {
			e.VoucherAttachments = b
		}
		e.FrozenAt = &now
		e.UpdateTime = now
		if err := s.m.UpdateOutboundTx(ctx, tx, e); err != nil {
			return err
		}
		if err := s.notifyAftersaleWarehouseTx(ctx, tx, pid, e.SourceRef); err != nil {
			return err
		}
		if s.shippedListener != nil && strings.TrimSpace(e.SourceRef) != "" && queue.IsInited() {
			qerr := queue.EnqueueTx(ctx, tx, TaskOutboundShippedNotify, OutboundShippedPayload{
				ProjectID: pid,
				SourceRef: e.SourceRef,
			}, queue.WithQueue("default"), queue.WithMaxRetry(5))
			if qerr != nil && !errors.Is(qerr, queue.ErrTxEnqueueUnsupported) {
				return qerr
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	// 发包即冻结：回调订单域推进履约（未接监听器时静默跳过）。
	if s.shippedListener != nil {
		if e, lerr := s.m.FindOutboundByID(ctx, pid, req.ID); lerr == nil && e != nil && e.SourceRef != "" {
			if nerr := s.shippedListener.OutboundShipped(ctx, pid, e.SourceRef); nerr != nil {
				logger.Scene("inventory").With("source_ref", e.SourceRef).Error(nerr, "出库发包后通知订单域失败")
			}
		}
	}
	return s.outboundResp(ctx, pid, req.ID)
}

func outboundShipLines(req *inventorydto.ShipOutboundReq, byID map[string]*inventorymodel.OutboundItemEntity) ([]inventorydto.StockChangeLineReq, error) {
	if len(req.ItemID) == 0 || len(req.ItemID) != len(byID) {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
	}
	lines := make([]inventorydto.StockChangeLineReq, 0, len(req.ItemID))
	seen := make(map[string]bool, len(req.ItemID))
	for i, id := range req.ItemID {
		id = strings.TrimSpace(id)
		it := byID[id]
		if it == nil || seen[id] {
			return nil, inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
		}
		seen[id] = true
		qty := atoiSafe(quantityAt(req.ItemShipQty, i))
		if qty <= 0 || qty != it.Quantity {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		wh := strings.TrimSpace(warehouseAt(req.ItemWarehouse, i))
		if _, uerr := uuid.Parse(wh); uerr != nil {
			return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
		}
		lines = append(lines, inventorydto.StockChangeLineReq{
			SKUCode: it.SKUCode, WarehouseID: wh, Quantity: qty,
		})
	}
	return lines, nil
}

// applyOutboundStockTx 扣减在库（出货扣预占）+ 在同事务锁行后读取实发单位成本。
func (s *Service) applyOutboundStockTx(ctx context.Context, tx *gorm.DB, projectID string,
	e *inventorymodel.OutboundOrderEntity, lines []inventorydto.StockChangeLineReq) (map[string]float64, error) {
	if _, _, cerr := s.deductStockTx(ctx, tx, &inventorydto.DeductStockReq{
		ProjectID: projectID, ReasonCode: reasonCodeOutboundShip, SourceType: "outbound_order",
		SourceRef: e.SourceRef, ReservationRef: e.ReservationRef, Remark: "仓库出库单 " + e.Code, Lines: lines,
	}); cerr != nil {
		return nil, cerr
	}
	return s.outboundCostLookupTx(ctx, tx, projectID, lines)
}

// ReceiveReturnInbound 退货入库验货：good 按原出库成本回库，scrap 记损耗不回库；完成后冻结。
func (s *Service) ReceiveReturnInbound(ctx context.Context, req *inventorydto.ReceiveReturnInboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	settings, serr := s.GetInventorySettings(ctx, pid)
	if serr != nil {
		return nil, serr
	}
	attIDs, aerr := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if settings.RequireReturnVoucher && len(attIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	now := time.Now().UTC()
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockReturnInboundTx(ctx, tx, pid, req.ID)
		if lerr != nil || e == nil || e.ID == "" {
			return inventoryenums.Err(inventoryenums.ErrReturnInboundNotFound)
		}
		if e.Status != returnInboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrReturnInboundStatusBad)
		}
		items, ierr := s.m.ListReturnInboundItemsTx(ctx, tx, pid, e.ID)
		if ierr != nil {
			return ierr
		}
		byID := make(map[string]*inventorymodel.ReturnInboundItemEntity, len(items))
		for _, it := range items {
			byID[it.ID] = it
		}
		if len(req.LineItemID) == 0 || len(req.LineItemID) != len(items) {
			return inventoryenums.Err(inventoryenums.ErrReturnInboundLinesReq)
		}
		type returnBatchPlan struct {
			itemID       string
			warehouseID  string
			skuCode      string
			quantity     int
			fallbackCost float64
		}
		goodLines := make([]inventorydto.StockChangeLineReq, 0, len(req.LineItemID))
		returnPlans := make([]returnBatchPlan, 0, len(req.LineItemID))
		for i, id := range req.LineItemID {
			id = strings.TrimSpace(id)
			it := byID[id]
			if it == nil || atoiSafe(quantityAt(req.LineQuantity, i)) != it.Quantity {
				return inventoryenums.Err(inventoryenums.ErrReturnInboundLinesReq)
			}
			delete(byID, id)
			qty := it.Quantity
			disposition := strings.TrimSpace(dispositionAt(req.LineDisposition, i))
			if disposition != "good" && disposition != "scrap" {
				return inventoryenums.Err(inventoryenums.ErrReturnInboundLinesReq)
			}
			wh := strings.TrimSpace(warehouseAt(req.LineWarehouse, i))
			var whPtr *string
			var unit *float64
			if disposition == "good" {
				if wh == "" {
					return inventoryenums.Err(inventoryenums.ErrStockWarehouseNeeded)
				}
				whPtr = &wh
				var fallbackCost float64
				if it.UnitCostSnapshot != nil {
					v := *it.UnitCostSnapshot
					unit = &v
					fallbackCost = v
				}
				goodLines = append(goodLines, inventorydto.StockChangeLineReq{
					SKUCode: it.SKUCode, WarehouseID: wh, Quantity: qty, CostPrice: unit,
				})
				returnPlans = append(returnPlans, returnBatchPlan{
					itemID: it.ID, warehouseID: wh, skuCode: it.SKUCode, quantity: qty, fallbackCost: fallbackCost,
				})
			}
			if uerr := s.m.UpdateReturnInboundItemTx(ctx, tx, pid, it.ID, disposition, whPtr, unit); uerr != nil {
				return uerr
			}
		}
		if len(goodLines) > 0 {
			if cerr := s.ChangeStockTx(ctx, tx, &inventorydto.ChangeStockReq{
				ProjectID: pid, Direction: inventoryenums.DirectionIn, ReasonCode: reasonCodeReturnIn,
				SourceType: "return_inbound", SourceRef: e.SourceRef,
				Remark: "退货入库 " + e.Code, WeightedCost: true, Lines: goodLines,
			}); cerr != nil {
				return cerr
			}
			for _, rp := range returnPlans {
				if _, berr := s.ReturnToBatchTx(ctx, tx, &inventorydto.ReturnToBatchReq{
					ProjectID:    pid,
					WarehouseID:  rp.warehouseID,
					SKUCode:      rp.skuCode,
					SourceRef:    e.SourceRef,
					RefType:      "return_inbound",
					RefID:        e.ID,
					RefItemID:    rp.itemID,
					Quantity:     rp.quantity,
					FallbackCost: rp.fallbackCost,
					Remark:       "退货入库 " + e.Code,
					OperatorID:   strings.TrimSpace(req.OperatorID),
					OperatorName: strings.TrimSpace(req.OperatorName),
				}); berr != nil {
					return berr
				}
			}
		}
		e.Status = returnInboundStatusReceived
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		atts := make([]int64, 0, len(attIDs))
		atts = append(atts, attIDs...)
		if b, jerr := json.Marshal(atts); jerr == nil {
			e.VoucherAttachments = b
		}
		e.FrozenAt = &now
		e.UpdateTime = now
		if err := s.m.UpdateReturnInboundTx(ctx, tx, e); err != nil {
			return err
		}
		if err := s.notifyAftersaleWarehouseTx(ctx, tx, pid, e.SourceRef); err != nil {
			return err
		}
		if s.shippedListener != nil && strings.TrimSpace(e.SourceRef) != "" && queue.IsInited() {
			qerr := queue.EnqueueTx(ctx, tx, TaskOutboundShippedNotify, OutboundShippedPayload{
				ProjectID: pid,
				SourceRef: e.SourceRef,
			}, queue.WithQueue("default"), queue.WithMaxRetry(5))
			if qerr != nil && !errors.Is(qerr, queue.ErrTxEnqueueUnsupported) {
				return qerr
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.returnInboundResp(ctx, pid, req.ID)
}

const returnInboundStatusPending = "pending"

const returnInboundStatusReceived = "received"

const reasonCodeOutboundShip = "sale_out"

const reasonCodeReturnIn = "return_in"

func atoiSafe(raw string) int {
	n := 0
	neg := false
	for _, r := range strings.TrimSpace(raw) {
		if r == '-' && n == 0 && !neg {
			neg = true
			continue
		}
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		return -n
	}
	return n
}

func quantityAt(arr []string, i int) string {
	if i < len(arr) {
		return arr[i]
	}
	return ""
}

func warehouseAt(arr []string, i int) string {
	if i < len(arr) {
		return arr[i]
	}
	return ""
}

func dispositionAt(arr []string, i int) string {
	if i < len(arr) && strings.TrimSpace(arr[i]) != "" {
		return arr[i]
	}
	return "good"
}

func parseItemBatchPicksAt(arr []string, i int) ([]inventorydto.BatchAllocationPick, error) {
	if i >= len(arr) {
		return nil, nil
	}
	raw := strings.TrimSpace(arr[i])
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	var picks []inventorydto.BatchAllocationPick
	if err := json.Unmarshal([]byte(raw), &picks); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	return picks, nil
}

func parseMoney(raw string) *float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out float64
	var frac float64 = 1
	seen := false
	for _, r := range raw {
		if r == '.' {
			if seen {
				return nil
			}
			seen = true
			continue
		}
		if r < '0' || r > '9' {
			return nil
		}
		if seen {
			frac /= 10
			out += float64(r-'0') * frac
		} else {
			out = out*10 + float64(r-'0')
		}
	}
	return &out
}

// outboundCostLookupTx 在事务内按交货仓 × SKU 一次批量读当前单位成本（主币种），出货时冻结到明细快照。
func (s *Service) outboundCostLookupTx(ctx context.Context, tx *gorm.DB, projectID string,
	lines []inventorydto.StockChangeLineReq) (map[string]float64, error) {
	out := make(map[string]float64, len(lines))
	if len(lines) == 0 {
		return out, nil
	}
	resolved := make(map[string]*inventorymodel.WarehouseEntity, len(lines))
	lineWH := make([]string, len(lines))
	codes := make([]string, 0, len(lines))
	seenCode := make(map[string]struct{}, len(lines))
	for i, l := range lines {
		rawWH := strings.TrimSpace(l.WarehouseID)
		wh, ok := resolved[rawWH]
		if !ok {
			var werr error
			wh, werr = s.resolveWarehouse(ctx, projectID, rawWH)
			if werr != nil {
				return nil, werr
			}
			resolved[rawWH] = wh
		}
		lineWH[i] = wh.ID
		upperSKU := strings.ToUpper(strings.TrimSpace(l.SKUCode))
		if upperSKU == "" {
			continue
		}
		if _, dup := seenCode[upperSKU]; !dup {
			seenCode[upperSKU] = struct{}{}
			codes = append(codes, upperSKU)
		}
	}
	if len(codes) == 0 {
		return out, nil
	}
	var rows []*inventorymodel.WarehouseSKURow
	var lerr error
	if tx != nil {
		rows, lerr = s.m.ListStocksBySKUCodesTx(ctx, tx, projectID, codes)
	} else {
		lerr = s.m.Transaction(ctx, func(rtx *gorm.DB) error {
			var err error
			rows, err = s.m.ListStocksBySKUCodesTx(ctx, rtx, projectID, codes)
			return err
		})
	}
	if lerr != nil {
		return nil, lerr
	}
	byKey := make(map[string]float64, len(rows))
	for _, r := range rows {
		if r == nil || r.CostPrice == nil {
			continue
		}
		byKey[strings.ToUpper(strings.TrimSpace(r.SKUCode))+"|"+r.WarehouseID] = *r.CostPrice
	}
	for i, l := range lines {
		key := strings.ToUpper(strings.TrimSpace(l.SKUCode)) + "|" + lineWH[i]
		if c, ok := byKey[key]; ok {
			out[key] = c
		}
	}
	return out, nil
}

// ===== 对订单域的只读/写入适配（inventorycontract.OutboundOperator）=====

// CreateOutbound 建出库单（订单侧封装；不扣库存）。
func (s *Service) CreateOutbound(ctx context.Context, in *inventorycontract.OutboundDraft) (string, error) {
	resp, err := s.CreateOutboundOrder(ctx, in)
	if err != nil {
		return "", err
	}
	return resp.ID, nil
}

// CreateOutboundTx 建出库单并让调用方决定提交边界。
func (s *Service) CreateOutboundTx(ctx context.Context, tx *gorm.DB, in *inventorycontract.OutboundDraft) (string, error) {
	e, err := s.createOutboundOrderTx(ctx, tx, in.ProjectID, in)
	if err != nil {
		return "", err
	}
	return e.ID, nil
}

// CancelOutbound 撤销待出库单（发包前）。已发包（冻结）拒改。
func (s *Service) CancelOutbound(ctx context.Context, projectID, id string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockOutboundTx(ctx, tx, pid, id)
		if lerr != nil {
			return inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
		}
		if e.Status != outboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}
		e.Status = "cancelled"
		e.UpdateTime = now
		return s.m.UpdateOutboundTx(ctx, tx, e)
	})
}

// OutboundFactsBySourceRef 按引用号回读已发包出库单事实；未发包返回 nil。
func (s *Service) OutboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*inventorycontract.OutboundOrderFacts, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var facts *inventorycontract.OutboundOrderFacts
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		facts, err = s.OutboundFactsTx(ctx, tx, pid, sourceRef)
		return err
	})
	return facts, err
}

// OutboundFactsTx 回读调用方事务中的仓库冻结事实。
func (s *Service) OutboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*inventorycontract.OutboundOrderFacts, error) {
	if strings.TrimSpace(sourceRef) == "" {
		return nil, nil
	}
	byRef, err := s.OutboundFactsByRefsTx(ctx, tx, projectID, []string{sourceRef})
	if err != nil {
		return nil, err
	}
	return byRef[sourceRef], nil
}

// OutboundFactsByRefsTx 在调用方事务内一次性批量回读多个引用号的已发包出库事实（O(1) 两次 SQL 查齐，消除订单循环 N+1）。
func (s *Service) OutboundFactsByRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) (map[string]*inventorycontract.OutboundOrderFacts, error) {
	out := make(map[string]*inventorycontract.OutboundOrderFacts, len(sourceRefs))
	clean := make([]string, 0, len(sourceRefs))
	seen := make(map[string]struct{}, len(sourceRefs))
	for _, ref := range sourceRefs {
		r := strings.TrimSpace(ref)
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		clean = append(clean, r)
	}
	if len(clean) == 0 {
		return out, nil
	}
	headers, err := s.m.FindOutboundsBySourceRefsTx(ctx, tx, projectID, clean)
	if err != nil {
		return nil, err
	}
	shipped := make([]*inventorymodel.OutboundOrderEntity, 0, len(headers))
	orderIDs := make([]string, 0, len(headers))
	for _, e := range headers {
		if e == nil || e.Status != outboundStatusShipped {
			continue
		}
		// 同 source_ref 保留首次扫描到的已发包行（与 FindOutboundBySourceRefTx 的 ASC 序一致）。
		if _, dup := out[e.SourceRef]; dup {
			continue
		}
		shipped = append(shipped, e)
		orderIDs = append(orderIDs, e.ID)
	}
	if len(orderIDs) == 0 {
		return out, nil
	}
	allItems, err := s.m.ListOutboundItemsByOrderIDsTx(ctx, tx, projectID, orderIDs)
	if err != nil {
		return nil, err
	}
	itemsByOrder := make(map[string][]*inventorymodel.OutboundItemEntity, len(orderIDs))
	for _, it := range allItems {
		if it != nil {
			itemsByOrder[it.OutboundOrderID] = append(itemsByOrder[it.OutboundOrderID], it)
		}
	}
	for _, e := range shipped {
		facts := &inventorycontract.OutboundOrderFacts{
			Status: e.Status, CarrierName: e.CarrierName, TrackingNo: e.TrackingNo,
			UnitCostBySKU:    map[string]float64{},
			ShippedQtyBySKU:  map[string]int{},
			ShippingCurrency: e.ShippingCurrency,
			ShippingFXRate:   e.ShippingFXRate,
		}
		// 实际运费取主币种快照：发包时已按冻结汇率折算并落在 shipping_base_cost。
		if e.ShippingBaseCost != nil {
			v := *e.ShippingBaseCost
			facts.ShippingBaseCost = &v
		}
		costQtyBySKU := map[string]int{}
		for _, it := range itemsByOrder[e.ID] {
			key := strings.ToUpper(it.SKUCode)
			facts.ShippedQtyBySKU[key] += it.ShippedQuantity
			// 仅对有成本快照的实发数量计入加权分母，未核算成本的行不得按 0 元拉低单位成本。
			if it.UnitCostSnapshot != nil && it.ShippedQuantity > 0 {
				facts.UnitCostBySKU[key] += *it.UnitCostSnapshot * float64(it.ShippedQuantity)
				costQtyBySKU[key] += it.ShippedQuantity
			}
		}
		for sku, costQty := range costQtyBySKU {
			if costQty > 0 {
				facts.UnitCostBySKU[sku] /= float64(costQty)
			}
		}
		out[e.SourceRef] = facts
	}
	return out, nil
}

// ReturnInboundFactsBySourceRef 按引用号回读退货入库单事实；未验货完成返回 nil。
func (s *Service) ReturnInboundFactsBySourceRef(ctx context.Context, projectID, sourceRef string) (*inventorycontract.ReturnInboundFacts, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var facts *inventorycontract.ReturnInboundFacts
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		facts, err = s.ReturnInboundFactsTx(ctx, tx, pid, sourceRef)
		return err
	})
	return facts, err
}

// ReturnInboundFactsTx 回读调用方事务中的仓库冻结事实。
func (s *Service) ReturnInboundFactsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (*inventorycontract.ReturnInboundFacts, error) {
	byRef, err := s.ReturnInboundFactsByRefsTx(ctx, tx, projectID, []string{sourceRef})
	if err != nil {
		return nil, err
	}
	return byRef[strings.TrimSpace(sourceRef)], nil
}

// ReturnInboundFactsByRefsTx 在调用方事务内一次性批量回读多个引用号的已验货退货入库事实（O(1) 两次 SQL 查齐，消除订单循环 N+1）。
func (s *Service) ReturnInboundFactsByRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) (map[string]*inventorycontract.ReturnInboundFacts, error) {
	out := make(map[string]*inventorycontract.ReturnInboundFacts, len(sourceRefs))
	clean := make([]string, 0, len(sourceRefs))
	seen := make(map[string]struct{}, len(sourceRefs))
	for _, ref := range sourceRefs {
		r := strings.TrimSpace(ref)
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		clean = append(clean, r)
	}
	if len(clean) == 0 {
		return out, nil
	}
	headers, err := s.m.FindReturnInboundsBySourceRefsTx(ctx, tx, projectID, clean)
	if err != nil {
		return nil, err
	}
	received := make([]*inventorymodel.ReturnInboundEntity, 0, len(headers))
	inboundIDs := make([]string, 0, len(headers))
	for _, e := range headers {
		if e == nil || e.Status != returnInboundStatusReceived {
			continue
		}
		// 同 source_ref 保留首次扫描到的已验货行（与 FindReturnInboundBySourceRefTx 的 ASC 序一致）。
		if _, dup := out[e.SourceRef]; dup {
			continue
		}
		received = append(received, e)
		inboundIDs = append(inboundIDs, e.ID)
	}
	if len(inboundIDs) == 0 {
		return out, nil
	}
	allItems, err := s.m.ListReturnInboundItemsByInboundIDsTx(ctx, tx, projectID, inboundIDs)
	if err != nil {
		return nil, err
	}
	itemsByInbound := make(map[string][]*inventorymodel.ReturnInboundItemEntity, len(inboundIDs))
	for _, it := range allItems {
		itemsByInbound[it.ReturnInboundID] = append(itemsByInbound[it.ReturnInboundID], it)
	}
	for _, e := range received {
		facts := &inventorycontract.ReturnInboundFacts{Status: e.Status}
		for _, it := range itemsByInbound[e.ID] {
			// 只有良品回库计入净成本扣减；报废成本留在原订单。
			if it.Disposition != "good" || it.UnitCostSnapshot == nil {
				continue
			}
			facts.RestockedCost += *it.UnitCostSnapshot * float64(it.Quantity)
		}
		out[e.SourceRef] = facts
	}
	return out, nil
}

// CreateReturnInbound 建退货入库单（待仓库验货）。
func (s *Service) CreateReturnInbound(ctx context.Context, in *inventorycontract.ReturnInboundDraft) (string, error) {
	pid, err := s.resolveProjectID(ctx, in.ProjectID)
	if err != nil {
		return "", err
	}
	req := *in
	req.ProjectID = pid
	var id string
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		id, err = s.CreateReturnInboundTx(ctx, tx, &req)
		return err
	}); err != nil {
		return "", err
	}
	return id, nil
}

// CreateReturnInboundTx 建退货入库单并让调用方决定提交边界。
func (s *Service) CreateReturnInboundTx(ctx context.Context, tx *gorm.DB, in *inventorycontract.ReturnInboundDraft) (string, error) {
	pid := in.ProjectID
	now := time.Now().UTC()
	e := &inventorymodel.ReturnInboundEntity{
		ID: uuid.NewString(), ProjectID: pid, Code: "RIN-" + uuid.NewString()[:8], SourceRef: in.SourceRef,
		Status: returnInboundStatusPending, VoucherAttachments: json.RawMessage("[]"), Remark: in.Remark,
		OperatorID: in.OperatorID, OperatorName: in.OperatorName, CreateTime: now, UpdateTime: now,
	}
	items := make([]*inventorymodel.ReturnInboundItemEntity, 0, len(in.Lines))
	for _, l := range in.Lines {
		items = append(items, &inventorymodel.ReturnInboundItemEntity{
			ID: uuid.NewString(), ProjectID: pid, ReturnInboundID: e.ID,
			SKUCode: strings.ToUpper(strings.TrimSpace(l.SKUCode)), Quantity: l.Quantity,
			Disposition: "scrap", UnitCostSnapshot: l.UnitCostSnapshot, CreateTime: now,
		})
	}
	if err := s.m.CreateReturnInboundTx(ctx, tx, e, items); err != nil {
		return "", err
	}
	return e.ID, nil
}

func (s *Service) notifyAftersaleWarehouseTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) error {
	listener, ok := s.shippedListener.(inventorycontract.AftersaleWarehouseListener)
	if !ok || sourceRef == "" {
		return nil
	}
	return listener.AftersaleWarehouseChangedTx(ctx, tx, projectID, sourceRef)
}

// CancelOutboundDraftsTx 在调用方事务内按排序后的 source_ref 加锁并撤销待出库单；
// 任一单据已发包（非 pending/cancelled）即返回 ErrOutboundStatusInvalid 阻止整笔取消；
// 已撤销或不存在的引用视为幂等跳过。
func (s *Service) CancelOutboundDraftsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) error {
	if len(sourceRefs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(sourceRefs))
	refs := make([]string, 0, len(sourceRefs))
	for _, raw := range sourceRefs {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	now := time.Now().UTC()
	for _, ref := range refs {
		out, err := s.m.FindOutboundBySourceRefTx(ctx, tx, projectID, ref, true)
		if err != nil {
			return err
		}
		if out == nil || out.Status == "cancelled" {
			continue
		}
		if out.Status != outboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}
		out.Status, out.UpdateTime = "cancelled", now
		if err := s.m.UpdateOutboundTx(ctx, tx, out); err != nil {
			return err
		}
	}
	return nil
}

// CancelAftersaleDraftsTx 撤销两张尚未处理的仓库单据，任一已处理则整体拒绝。
func (s *Service) CancelAftersaleDraftsTx(ctx context.Context, tx *gorm.DB, projectID, outboundRef, inboundRef string) error {
	now := time.Now().UTC()
	if outboundRef != "" {
		out, err := s.m.FindOutboundBySourceRefTx(ctx, tx, projectID, outboundRef, true)
		if err != nil {
			return err
		}
		if out == nil || out.Status != outboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}
		out.Status, out.UpdateTime = "cancelled", now
		if err := s.m.UpdateOutboundTx(ctx, tx, out); err != nil {
			return err
		}
	}
	if inboundRef != "" {
		in, err := s.m.FindReturnInboundBySourceRefTx(ctx, tx, projectID, inboundRef, true)
		if err != nil {
			return err
		}
		if in == nil || in.Status != returnInboundStatusPending {
			return inventoryenums.Err(inventoryenums.ErrReturnInboundStatusBad)
		}
		in.Status, in.UpdateTime = "cancelled", now
		return s.m.UpdateReturnInboundTx(ctx, tx, in)
	}
	return nil
}

var _ inventorycontract.OutboundOperator = (*Service)(nil)
