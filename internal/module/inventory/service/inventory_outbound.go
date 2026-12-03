package inventoryservice

import (
	"context"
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
)

// CreateOutboundOrder 由订单侧（经不透明 source_ref）创建出库单：只记待发包与收件资料，不扣库存。
func (s *Service) CreateOutboundOrder(ctx context.Context, req *inventorydto.CreateOutboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.SourceRef) == "" || len(req.Lines) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
	}
	taken, terr := s.m.OutboundSourceRefExists(ctx, pid, req.SourceRef)
	if terr != nil {
		return nil, terr
	}
	if taken {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundSourceRefTaken)
	}
	now := time.Now().UTC()
	e := &inventorymodel.OutboundOrderEntity{
		ID: uuid.NewString(), ProjectID: pid, Code: "OUT-" + uuid.NewString()[:8], SourceRef: req.SourceRef,
		Status: outboundStatusPending,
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
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.CreateOutboundTx(ctx, tx, e, items)
	}); err != nil {
		return nil, err
	}
	return s.buildOutboundResp(ctx, pid, e)
}

const outboundStatusPending = "pending"

const outboundStatusShipped = "shipped"

// ShipOutbound 仓库发包：按明细选实发仓与实发数量，扣在库与预占、冻结成本快照、物流凭证必填、出库即冻结。
func (s *Service) ShipOutbound(ctx context.Context, req *inventorydto.ShipOutboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if len(req.AttachmentIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrOutboundVoucherRequired)
	}
	attIDs, aerr := s.resolveAttachmentIDs(ctx, pid, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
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
		lines := make([]inventorydto.StockChangeLineReq, 0, len(req.ItemID))
		for i := range req.ItemID {
			it := byID[strings.TrimSpace(req.ItemID[i])]
			if it == nil {
				return inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
			}
			qty := atoiSafe(quantityAt(req.ItemShipQty, i))
			if qty <= 0 {
				continue
			}
			if qty > it.Quantity {
				return inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
			}
			wh := strings.TrimSpace(warehouseAt(req.ItemWarehouse, i))
			lines = append(lines, inventorydto.StockChangeLineReq{
				SKUCode: it.SKUCode, WarehouseID: wh, Quantity: qty,
			})
		}
		if len(lines) == 0 {
			return inventoryenums.Err(inventoryenums.ErrOutboundLinesRequired)
		}
		costs, cerr := s.applyOutboundStockTx(ctx, tx, pid, e, lines)
		if cerr != nil {
			return cerr
		}
		// 回写明细：实发数量 + 实发仓 + 冻结单位成本快照。
		for i := range req.ItemID {
			it := byID[strings.TrimSpace(req.ItemID[i])]
			if it == nil {
				continue
			}
			qty := atoiSafe(quantityAt(req.ItemShipQty, i))
			wh := strings.TrimSpace(warehouseAt(req.ItemWarehouse, i))
			var unit *float64
			if c, ok := costs[strings.ToUpper(it.SKUCode)+"|"+wh]; ok {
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
		return s.m.UpdateOutboundTx(ctx, tx, e)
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

// applyOutboundStockTx 扣减在库（出货扣预占）+ 回读实发单位成本。
func (s *Service) applyOutboundStockTx(ctx context.Context, tx *gorm.DB, projectID string,
	e *inventorymodel.OutboundOrderEntity, lines []inventorydto.StockChangeLineReq) (map[string]float64, error) {
	costs, rerr := s.outboundCostLookup(ctx, tx, projectID, lines)
	if rerr != nil {
		return nil, rerr
	}
	if _, _, cerr := s.deductStockTx(ctx, tx, &inventorydto.DeductStockReq{
		ProjectID: projectID, ReasonCode: reasonCodeOutboundShip, SourceType: "outbound_order",
		SourceRef: e.SourceRef, Remark: "仓库出库单 " + e.Code, Lines: lines,
	}); cerr != nil {
		return nil, cerr
	}
	return costs, nil
}

// ReceiveReturnInbound 退货入库验货：good 按原出库成本回库，scrap 记损耗不回库；完成后冻结。
func (s *Service) ReceiveReturnInbound(ctx context.Context, req *inventorydto.ReceiveReturnInboundReq) (*inventorydto.OutboundOrderResp, error) {
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if len(req.AttachmentIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	attIDs, aerr := s.resolveAttachmentIDs(ctx, pid, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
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
		goodLines := make([]inventorydto.StockChangeLineReq, 0, len(req.LineItemID))
		for i := range req.LineItemID {
			it := byID[strings.TrimSpace(req.LineItemID[i])]
			if it == nil {
				return inventoryenums.Err(inventoryenums.ErrReturnInboundLinesReq)
			}
			qty := atoiSafe(quantityAt(req.LineQuantity, i))
			if qty <= 0 {
				continue
			}
			disposition := strings.TrimSpace(dispositionAt(req.LineDisposition, i))
			wh := strings.TrimSpace(warehouseAt(req.LineWarehouse, i))
			var whPtr *string
			var unit *float64
			if disposition == "good" {
				if wh == "" {
					return inventoryenums.Err(inventoryenums.ErrStockWarehouseNeeded)
				}
				whPtr = &wh
				if it.UnitCostSnapshot != nil {
					v := *it.UnitCostSnapshot
					unit = &v
				}
				goodLines = append(goodLines, inventorydto.StockChangeLineReq{
					SKUCode: it.SKUCode, WarehouseID: wh, Quantity: qty, CostPrice: unit,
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
				Remark: "退货入库 " + e.Code, Lines: goodLines,
			}); cerr != nil {
				return cerr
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
		return s.m.UpdateReturnInboundTx(ctx, tx, e)
	}); err != nil {
		return nil, err
	}
	return s.outboundResp(ctx, pid, req.ID)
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

// outboundCostLookup 交货仓 × SKU 读当前单位成本（主币种），出货时冻结到明细快照。
func (s *Service) outboundCostLookup(ctx context.Context, tx *gorm.DB, projectID string,
	lines []inventorydto.StockChangeLineReq) (map[string]float64, error) {
	out := make(map[string]float64, len(lines))
	for _, l := range lines {
		wh, werr := s.resolveWarehouse(ctx, projectID, strings.TrimSpace(l.WarehouseID))
		if werr != nil {
			return nil, werr
		}
		row, gerr := s.m.GetStockByWarehouseSKU(ctx, wh.ID, strings.TrimSpace(l.SKUCode), projectID)
		if gerr != nil || row == nil || row.CostPrice == nil {
			continue
		}
		out[strings.ToUpper(l.SKUCode)+"|"+wh.ID] = *row.CostPrice
	}
	return out, nil
}

// ===== 对订单域的只读/写入适配（inventorycontract.OutboundOperator）=====

// CreateOutboundDraft 建出库单（订单侧封装；不扣库存）。
func (s *Service) CreateOutboundDraft(ctx context.Context, in *inventorycontract.OutboundDraft) (string, error) {
	req := &inventorydto.CreateOutboundReq{
		ProjectID: in.ProjectID, SourceRef: in.SourceRef,
		ReceiverName: in.ReceiverName, ReceiverPhone: in.ReceiverPhone, ReceiverCountry: in.ReceiverCountry,
		ReceiverProvince: in.ReceiverProvince, ReceiverCity: in.ReceiverCity, ReceiverDistrict: in.ReceiverDistrict,
		ReceiverAddress: in.ReceiverAddress, ReceiverZip: in.ReceiverZip,
		CarrierName: in.CarrierName, TrackingNo: in.TrackingNo, Currency: in.Currency,
		ShippingCost: in.ShippingCost, Remark: in.Remark, OperatorID: in.OperatorID, OperatorName: in.OperatorName,
		Lines: make([]inventorydto.OutboundLineReq, 0, len(in.Lines)),
	}
	for _, l := range in.Lines {
		req.Lines = append(req.Lines, inventorydto.OutboundLineReq{
			ProductName: l.ProductName, VariantLabel: l.VariantLabel, SKUCode: l.SKUCode, Quantity: l.Quantity,
		})
	}
	resp, err := s.CreateOutboundOrder(ctx, req)
	if err != nil {
		return "", err
	}
	return resp.ID, nil
}

// CancelOutboundDraft 撤销待出库单（发包前）。已发包（冻结）拒改。
func (s *Service) CancelOutboundDraft(ctx context.Context, projectID, id string) error {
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

// OutboundFacts 按引用号回读已发包出库单事实；未发包返回 nil。
func (s *Service) OutboundFacts(ctx context.Context, projectID, sourceRef string) (*inventorycontract.OutboundOrderFacts, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	e, ferr := s.m.FindOutboundBySourceRef(ctx, pid, sourceRef)
	if ferr != nil || e == nil || e.ID == "" || e.Status != outboundStatusShipped {
		return nil, nil
	}
	var items []*inventorymodel.OutboundItemEntity
	if lerr2 := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var xerr error
		items, xerr = s.m.ListOutboundItemsTx(ctx, tx, pid, e.ID)
		return xerr
	}); lerr2 != nil {
		return nil, lerr2
	}
	facts := &inventorycontract.OutboundOrderFacts{
		Status: e.Status, CarrierName: e.CarrierName, TrackingNo: e.TrackingNo,
		UnitCostBySKU:  map[string]float64{},
		ShippedQtyBySKU: map[string]int{},
		ShippingCurrency: e.ShippingCurrency,
		ShippingFXRate:   e.ShippingFXRate,
	}
	// 实际运费取主币种快照：发包时已按冻结汇率折算并落在 shipping_base_cost。
	if e.ShippingBaseCost != nil {
		v := *e.ShippingBaseCost
		facts.ShippingBaseCost = &v
	}
	for _, it := range items {
		key := strings.ToUpper(it.SKUCode)
		facts.ShippedQtyBySKU[key] += it.ShippedQuantity
		if it.UnitCostSnapshot != nil {
			facts.UnitCostBySKU[key] = *it.UnitCostSnapshot
		}
	}
	return facts, nil
}

// ReturnInboundFacts 按引用号回读退货入库单事实；未验货完成返回 nil。
func (s *Service) ReturnInboundFacts(ctx context.Context, projectID, sourceRef string) (*inventorycontract.ReturnInboundFacts, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	e, ferr := s.m.FindReturnInboundBySourceRef(ctx, pid, sourceRef)
	if ferr != nil || e == nil || e.Status != returnInboundStatusReceived {
		return nil, nil
	}
	var items []*inventorymodel.ReturnInboundItemEntity
	if lerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var xerr error
		items, xerr = s.m.ListReturnInboundItemsTx(ctx, tx, pid, e.ID)
		return xerr
	}); lerr != nil {
		return nil, lerr
	}
	facts := &inventorycontract.ReturnInboundFacts{Status: e.Status}
	for _, it := range items {
		// 只有良品回库计入净成本扣减；报废成本留在原订单。
		if it.Disposition != "good" || it.UnitCostSnapshot == nil {
			continue
		}
		facts.RestockedCost += *it.UnitCostSnapshot * float64(it.Quantity)
	}
	return facts, nil
}

// CreateReturnInboundDraft 建退货入库单（待仓库验货）。
func (s *Service) CreateReturnInboundDraft(ctx context.Context, in *inventorycontract.ReturnInboundDraft) (string, error) {
	pid, err := s.resolveProjectID(ctx, in.ProjectID)
	if err != nil {
		return "", err
	}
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
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.CreateReturnInboundTx(ctx, tx, e, items)
	}); err != nil {
		return "", err
	}
	return e.ID, nil
}
