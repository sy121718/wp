package purchaseservice

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/jsonx"
)

// ===== 轻量内存 SQL 驱动：支持真实 GORM 事务 + RLS ScopeTx，无外部库依赖 =====

var purchaseBatchDrvSeq atomic.Int64

type stubSQLState struct {
	mu           sync.Mutex
	order        *purchasemodel.PurchaseOrderEntity
	lines        []*purchasemodel.PurchaseLineEntity
	source       *purchasemodel.SourceEntity
	receipts     map[string]*purchasemodel.ReceiptEntity
	receiptItems map[string]*purchasemodel.ReceiptItemEntity
	returns      map[string]*purchasemodel.PurchaseReturnEntity
	returnItems  map[string][]*purchasemodel.PurchaseReturnItemEntity
	batchUpdates map[string]string // receipt_item_id -> batch_id
}

func newStubSQLState() *stubSQLState {
	return &stubSQLState{
		receipts:     map[string]*purchasemodel.ReceiptEntity{},
		receiptItems: map[string]*purchasemodel.ReceiptItemEntity{},
		returns:      map[string]*purchasemodel.PurchaseReturnEntity{},
		returnItems:  map[string][]*purchasemodel.PurchaseReturnItemEntity{},
		batchUpdates: map[string]string{},
	}
}

func openStubPurchaseDB(t *testing.T, st *stubSQLState) *gorm.DB {
	t.Helper()
	drvName := fmt.Sprintf("purchasebatchstub%d", purchaseBatchDrvSeq.Add(1))
	sql.Register(drvName, &purchaseStubDriver{st: st})
	sqlDB, err := sql.Open(drvName, "")
	if err != nil {
		t.Fatalf("open stub sql db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(purchaseStubDialector{}, &gorm.Config{
		ConnPool:               sqlDB,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatalf("open stub gorm db: %v", err)
	}
	return db
}

type purchaseStubDialector struct{}

func (purchaseStubDialector) Name() string { return "purchasebatchstub" }
func (purchaseStubDialector) Initialize(db *gorm.DB) error {
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}
func (purchaseStubDialector) Migrator(*gorm.DB) gorm.Migrator                { return nil }
func (purchaseStubDialector) DataTypeOf(*schema.Field) string                { return "" }
func (purchaseStubDialector) DefaultValueOf(*schema.Field) clause.Expression { return nil }
func (purchaseStubDialector) BindVarTo(w clause.Writer, _ *gorm.Statement, _ any) {
	_ = w.WriteByte('?')
}
func (purchaseStubDialector) QuoteTo(w clause.Writer, s string) { _, _ = w.WriteString(s) }
func (purchaseStubDialector) Explain(string, ...any) string     { return "" }
func (purchaseStubDialector) SavePoint(*gorm.DB, string) error  { return nil }
func (purchaseStubDialector) RollbackTo(*gorm.DB, string) error { return nil }

type purchaseStubDriver struct{ st *stubSQLState }

func (d *purchaseStubDriver) Open(string) (driver.Conn, error) {
	return &purchaseStubConn{st: d.st}, nil
}

type purchaseStubConn struct{ st *stubSQLState }
type purchaseStubTx struct{}

func (purchaseStubTx) Commit() error   { return nil }
func (purchaseStubTx) Rollback() error { return nil }

func (c *purchaseStubConn) Prepare(q string) (driver.Stmt, error) {
	return &purchaseStubStmt{st: c.st, query: q}, nil
}
func (*purchaseStubConn) Close() error              { return nil }
func (*purchaseStubConn) Begin() (driver.Tx, error) { return purchaseStubTx{}, nil }
func (*purchaseStubConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return purchaseStubTx{}, nil
}
func (*purchaseStubConn) Ping(context.Context) error { return nil }

func (c *purchaseStubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.st.exec(query, namedToValues(args))
}

func (c *purchaseStubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.st.query(query, namedToValues(args))
}

type purchaseStubStmt struct {
	st    *stubSQLState
	query string
}

func (*purchaseStubStmt) Close() error  { return nil }
func (*purchaseStubStmt) NumInput() int { return -1 }
func (s *purchaseStubStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.st.exec(s.query, args)
}
func (s *purchaseStubStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.st.query(s.query, args)
}

func namedToValues(in []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(in))
	for i, v := range in {
		out[i] = v.Value
	}
	return out
}

type memRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *memRows) Columns() []string { return r.cols }
func (r *memRows) Close() error      { return nil }
func (r *memRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func asStr(v driver.Value) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func asInt(v driver.Value) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case int:
		return x
	default:
		return 0
	}
}

func asFloatPtr(v driver.Value) *float64 {
	switch x := v.(type) {
	case nil:
		return nil
	case float64:
		f := x
		return &f
	case int64:
		f := float64(x)
		return &f
	default:
		return nil
	}
}

func asTime(v driver.Value) time.Time {
	if t, ok := v.(time.Time); ok {
		return t
	}
	return time.Now().UTC()
}

func (st *stubSQLState) exec(query string, args []driver.Value) (driver.Result, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	lq := strings.ToLower(strings.TrimSpace(query))

	switch {
	case strings.Contains(lq, "set_config"):
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(lq, "insert into inventory_purchase_receipts"):
		// 列顺序同 ReceiptEntity 字段定义
		orderID := asStr(args[4])
		var oidPtr *string
		if orderID != "" {
			oidPtr = &orderID
		}
		e := &purchasemodel.ReceiptEntity{
			ID: asStr(args[0]), ProjectID: asStr(args[1]), Code: asStr(args[2]), Kind: asStr(args[3]),
			OrderID: oidPtr, SourceID: asStr(args[5]), WarehouseID: asStr(args[6]), RequestID: asStr(args[7]),
			Status: asStr(args[8]), MovementBatchID: asStr(args[9]), Remark: asStr(args[10]),
			OperatorID: asStr(args[11]), ReceivedAt: asTime(args[12]), CreatedAt: asTime(args[16]),
		}
		st.receipts[e.ID] = e
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(lq, "insert into inventory_purchase_receipt_items"):
		const cols = 13
		for off := 0; off+cols <= len(args); off += cols {
			lineID := asStr(args[off+3])
			var lidPtr *string
			if lineID != "" {
				lidPtr = &lineID
			}
			bid := asStr(args[off+11])
			var bidPtr *string
			if bid != "" {
				bidPtr = &bid
			}
			it := &purchasemodel.ReceiptItemEntity{
				ID: asStr(args[off+0]), ReceiptID: asStr(args[off+1]), ProjectID: asStr(args[off+2]),
				LineID: lidPtr, SKUCode: asStr(args[off+4]), Quantity: asInt(args[off+5]),
				UnitPrice: *asFloatPtr(args[off+6]), AllocatedFee: *asFloatPtr(args[off+7]),
				FXRate: asFloatPtr(args[off+8]), BaseUnitCost: asFloatPtr(args[off+10]),
				BatchID: bidPtr, CreatedAt: asTime(args[off+12]),
			}
			st.receiptItems[it.ID] = it
		}
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(lq, "update inventory_purchase_receipt_items set batch_id"):
		batchID, itemID := asStr(args[0]), asStr(args[1])
		st.batchUpdates[itemID] = batchID
		if it, ok := st.receiptItems[itemID]; ok {
			b := batchID
			it.BatchID = &b
		}
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(lq, "update inventory_purchase_order_lines"):
		delta := asInt(args[0])
		lineID := asStr(args[2])
		for _, l := range st.lines {
			if l.ID == lineID && l.ReceivedQuantity+delta <= l.Quantity {
				l.ReceivedQuantity += delta
				return driver.RowsAffected(1), nil
			}
		}
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(lq, "insert into inventory_purchase_returns"):
		oid := asStr(args[4])
		var oidPtr *string
		if oid != "" {
			oidPtr = &oid
		}
		e := &purchasemodel.PurchaseReturnEntity{
			ID: asStr(args[0]), ProjectID: asStr(args[1]), ReturnNo: asStr(args[2]),
			SourceID: asStr(args[3]), OrderID: oidPtr, WarehouseID: asStr(args[5]),
			Currency: asStr(args[6]), FXRate: asFloatPtr(args[7]),
			BaseTotal: *asFloatPtr(args[9]), Reason: asStr(args[10]),
			AttachmentIDs: asStr(args[11]), OperatorID: asStr(args[12]),
			OperatorName: asStr(args[13]), CreateTime: asTime(args[15]),
		}
		st.returns[e.ID] = e
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(lq, "insert into inventory_purchase_return_items"):
		const cols = 10
		for off := 0; off+cols <= len(args); off += cols {
			var ridPtr, bidPtr *string
			if rid := asStr(args[off+3]); rid != "" {
				ridPtr = &rid
			}
			if bid := asStr(args[off+4]); bid != "" {
				bidPtr = &bid
			}
			it := &purchasemodel.PurchaseReturnItemEntity{
				ID: asStr(args[off+0]), ReturnID: asStr(args[off+1]), ProjectID: asStr(args[off+2]),
				ReceiptItemID: ridPtr, SourceBatchID: bidPtr,
				SKUCode: asStr(args[off+5]), Quantity: asInt(args[off+6]),
				UnitCost: asFloatPtr(args[off+7]), BaseAmount: *asFloatPtr(args[off+8]),
				CreateTime: asTime(args[off+9]),
			}
			st.returnItems[it.ReturnID] = append(st.returnItems[it.ReturnID], it)
		}
		return driver.RowsAffected(1), nil
	default:
		return driver.RowsAffected(1), nil
	}
}

func (st *stubSQLState) query(query string, args []driver.Value) (driver.Rows, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	lq := strings.ToLower(strings.TrimSpace(query))

	switch {
	case strings.Contains(lq, "set_config"):
		return &memRows{cols: []string{"set_config"}, data: [][]driver.Value{{"ok"}}}, nil
	case strings.Contains(lq, "select count(*)") && strings.Contains(lq, "from inventory_purchase_receipts"):
		return &memRows{cols: []string{"count"}, data: [][]driver.Value{{int64(len(st.receipts))}}}, nil
	case strings.Contains(lq, "from inventory_purchase_orders"):
		if st.order == nil {
			return &memRows{cols: []string{"id"}}, nil
		}
		o := st.order
		var fxRate any
		if o.FXRate != nil {
			fxRate = *o.FXRate
		}
		return &memRows{
			cols: []string{"id", "project_id", "code", "source_id", "warehouse_id", "status", "ordered_at", "remark", "operator_id", "shipping_fee", "tax_fee", "other_fee", "currency", "fx_rate", "base_total", "payment_status", "create_time", "update_time"},
			data: [][]driver.Value{{o.ID, o.ProjectID, o.Code, o.SourceID, o.WarehouseID, o.Status, o.OrderedAt, o.Remark, o.OperatorID, o.ShippingFee, o.TaxFee, o.OtherFee, o.Currency, fxRate, o.BaseTotal, o.PaymentStatus, o.CreatedAt, o.UpdatedAt}},
		}, nil
	case strings.Contains(lq, "from inventory_sources"):
		if st.source == nil {
			return &memRows{cols: []string{"id"}}, nil
		}
		s := st.source
		return &memRows{
			cols: []string{"id", "project_id", "code", "name", "type", "status"},
			data: [][]driver.Value{{s.ID, s.ProjectID, s.Code, s.Name, s.Type, s.Status}},
		}, nil
	case strings.Contains(lq, "from inventory_purchase_order_lines"):
		rows := make([][]driver.Value, 0, len(st.lines))
		for _, l := range st.lines {
			rows = append(rows, []driver.Value{l.ID, l.OrderID, l.ProjectID, l.SKUCode, int64(l.Quantity), int64(l.ReceivedQuantity), l.UnitPrice, int64(l.Sort), l.Remark})
		}
		return &memRows{
			cols: []string{"id", "order_id", "project_id", "sku_code", "quantity", "received_quantity", "unit_price", "sort", "remark"},
			data: rows,
		}, nil
	case strings.Contains(lq, "from inventory_purchase_receipts") && strings.Contains(lq, "request_id"):
		return &memRows{cols: []string{"id"}}, nil
	case strings.Contains(lq, "from inventory_purchase_receipt_items as i") && strings.Contains(lq, "join inventory_purchase_receipts"):
		rows := make([][]driver.Value, 0, len(st.receiptItems))
		for _, it := range st.receiptItems {
			rcpt := st.receipts[it.ReceiptID]
			if rcpt == nil {
				continue
			}
			var baseCost any
			if it.BaseUnitCost != nil {
				baseCost = *it.BaseUnitCost
			}
			var batchID any
			if it.BatchID != nil {
				batchID = *it.BatchID
			}
			rows = append(rows, []driver.Value{it.ID, rcpt.WarehouseID, it.SKUCode, int64(it.Quantity), baseCost, batchID})
		}
		return &memRows{
			cols: []string{"id", "warehouse_id", "sku_code", "quantity", "base_unit_cost", "batch_id"},
			data: rows,
		}, nil
	case strings.Contains(lq, "from inventory_purchase_return_items as i") && strings.Contains(lq, "sum(i.quantity)"):
		return &memRows{cols: []string{"warehouse_id", "sku_code", "quantity"}}, nil
	case strings.Contains(lq, "from inventory_purchase_receipt_items"):
		rows := make([][]driver.Value, 0, len(st.receiptItems))
		for _, it := range st.receiptItems {
			var lineID, baseCost, batchID any
			if it.LineID != nil {
				lineID = *it.LineID
			}
			if it.BaseUnitCost != nil {
				baseCost = *it.BaseUnitCost
			}
			if it.BatchID != nil {
				batchID = *it.BatchID
			}
			rows = append(rows, []driver.Value{it.ID, it.ReceiptID, it.ProjectID, lineID, it.SKUCode, int64(it.Quantity), it.UnitPrice, it.AllocatedFee, baseCost, batchID, it.CreatedAt})
		}
		return &memRows{
			cols: []string{"id", "receipt_id", "project_id", "line_id", "sku_code", "quantity", "unit_price", "allocated_fee", "base_unit_cost", "batch_id", "create_time"},
			data: rows,
		}, nil
	case strings.Contains(lq, "from inventory_purchase_returns"):
		retID := ""
		if len(args) >= 2 {
			retID = asStr(args[1])
		}
		e, ok := st.returns[retID]
		if !ok {
			return &memRows{cols: []string{"id"}}, nil
		}
		var oid, fx any
		if e.OrderID != nil {
			oid = *e.OrderID
		}
		if e.FXRate != nil {
			fx = *e.FXRate
		}
		return &memRows{
			cols: []string{"id", "project_id", "return_no", "source_id", "order_id", "warehouse_id", "currency", "fx_rate", "base_total", "reason", "attachment_ids", "operator_id", "operator_name", "create_time"},
			data: [][]driver.Value{{e.ID, e.ProjectID, e.ReturnNo, e.SourceID, oid, e.WarehouseID, e.Currency, fx, e.BaseTotal, e.Reason, e.AttachmentIDs, e.OperatorID, e.OperatorName, e.CreateTime}},
		}, nil
	case strings.Contains(lq, "from inventory_purchase_return_items"):
		retID := ""
		if len(args) >= 2 {
			retID = asStr(args[1])
		}
		items := st.returnItems[retID]
		rows := make([][]driver.Value, 0, len(items))
		for _, it := range items {
			var rid, bid, cost any
			if it.ReceiptItemID != nil {
				rid = *it.ReceiptItemID
			}
			if it.SourceBatchID != nil {
				bid = *it.SourceBatchID
			}
			if it.UnitCost != nil {
				cost = *it.UnitCost
			}
			rows = append(rows, []driver.Value{it.ID, it.ReturnID, it.ProjectID, rid, bid, it.SKUCode, int64(it.Quantity), cost, it.BaseAmount, it.CreateTime})
		}
		return &memRows{
			cols: []string{"id", "return_id", "project_id", "receipt_item_id", "source_batch_id", "sku_code", "quantity", "unit_cost", "base_amount", "create_time"},
			data: rows,
		}, nil
	default:
		return &memRows{cols: []string{"id"}}, nil
	}
}

// ===== Mock Ports（含 BatchInventoryPort） =====

type stubProjectResolver struct{ id string }

func (p stubProjectResolver) GetModuleSettings(_ context.Context, pid, namespace string) (jsonx.RawMessage, error) {
	if pid != p.id || namespace != "purchase" {
		return nil, fmt.Errorf("采购测试设置范围错误 %s/%s", pid, namespace)
	}
	return nil, nil
}

func (stubProjectResolver) SaveModuleSettings(context.Context, string, string, jsonx.RawMessage) error {
	return fmt.Errorf("批次测试不应写入工程设置")
}

func (p stubProjectResolver) ResolveProjectID(_ context.Context, projectID string) (string, error) {
	if strings.TrimSpace(projectID) != "" {
		return strings.TrimSpace(projectID), nil
	}
	return p.id, nil
}
func (stubProjectResolver) ProjectExists(context.Context, string) (bool, error) { return true, nil }
func (p stubProjectResolver) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: p.id, Name: "Default"}}, nil
}

type stubFXService struct {
	fxcontract.Service
	baseCurrency string
	rate         string
	rateID       int64
}

func (f stubFXService) BaseCurrency(context.Context, string) (string, error) {
	return f.baseCurrency, nil
}
func (f stubFXService) RateAt(_ context.Context, req *fxcontract.RateAtReq) (*fxcontract.Rate, error) {
	if req != nil && strings.EqualFold(req.Base, req.Quote) {
		return &fxcontract.Rate{Rate: "1", Source: "identity"}, nil
	}
	return &fxcontract.Rate{RateID: f.rateID, Rate: f.rate, Source: "manual"}, nil
}

type stubMediaService struct {
	mediacontract.MediaService
	items []*mediadto.AttachmentResp
}

func (m stubMediaService) ListByIDs(_ context.Context, ids []uint64) ([]*mediadto.AttachmentResp, error) {
	want := map[uint64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := make([]*mediadto.AttachmentResp, 0, len(ids))
	for _, it := range m.items {
		if want[it.ID] {
			out = append(out, it)
		}
	}
	return out, nil
}

type mockBatchInventory struct {
	inventorycontract.InventoryService
	wh             *productcontract.WarehouseRef
	createdReqs    []*inventorycontract.CreateInboundBatchReq
	deductReqs     []*inventorycontract.DeductBatchReq
	nextBatchID    string
	activeBatches  []inventorycontract.InventoryBatchItemResp
	stockChangeCnt int
}

var _ inventorycontract.BatchInventoryPort = (*mockBatchInventory)(nil)

func (m *mockBatchInventory) ResolveWarehouse(_ context.Context, _, _ string) (*productcontract.WarehouseRef, error) {
	return m.wh, nil
}
func (m *mockBatchInventory) ListWarehouses(_ context.Context, _ *inventorycontract.ListWarehouseReq) ([]*inventorydto.WarehouseResp, error) {
	return []*inventorydto.WarehouseResp{{ID: m.wh.ID, Code: m.wh.Code, Name: m.wh.Name, IsDefault: true}}, nil
}
func (m *mockBatchInventory) ChangeStockTxWithBatch(_ context.Context, _ *gorm.DB, _ *inventorydto.ChangeStockReq) (string, error) {
	m.stockChangeCnt++
	return "move-batch-1", nil
}
func (m *mockBatchInventory) CreateInboundBatchTx(_ context.Context, _ *gorm.DB, req *inventorycontract.CreateInboundBatchReq) (*inventorycontract.InventoryBatchItemResp, error) {
	cp := *req
	m.createdReqs = append(m.createdReqs, &cp)
	id := m.nextBatchID
	if id == "" {
		id = fmt.Sprintf("batch-%d", len(m.createdReqs))
	}
	return &inventorycontract.InventoryBatchItemResp{ID: id, BatchNo: "B-" + id}, nil
}
func (m *mockBatchInventory) DeductBatchTx(_ context.Context, _ *gorm.DB, req *inventorycontract.DeductBatchReq) (*inventorycontract.DeductBatchResult, error) {
	cp := *req
	m.deductReqs = append(m.deductReqs, &cp)
	return &inventorycontract.DeductBatchResult{TotalQuantity: req.Quantity}, nil
}
func (*mockBatchInventory) ReturnToBatchTx(context.Context, *gorm.DB, *inventorycontract.ReturnToBatchReq) (*inventorycontract.DeductBatchResult, error) {
	return &inventorycontract.DeductBatchResult{}, nil
}
func (m *mockBatchInventory) ListActiveBatchesBySKU(_ context.Context, _, _, _ string) ([]inventorycontract.InventoryBatchItemResp, error) {
	return m.activeBatches, nil
}
func (*mockBatchInventory) ReverseOutbound(context.Context, *inventorycontract.ReverseOutboundReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}
func (*mockBatchInventory) CreateOrderCostAdjustment(context.Context, *inventorycontract.OrderCostAdjustReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}
func (*mockBatchInventory) ListCostAdjustmentsByRef(context.Context, string, string, string) ([]inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}

// ===== 验收用例 1：收货入库同事务建批 + 回写 batch_id + 费用分摊与汇率快照透传 =====

func TestRegisterReceiptCreatesInboundBatchAndWritesBackBatchID(t *testing.T) {
	const (
		projID = "11111111-1111-4111-8111-111111111111"
		ordID  = "22222222-2222-4222-8222-222222222222"
		lineID = "33333333-3333-4333-8333-333333333333"
		srcID  = "44444444-4444-4444-8444-444444444444"
		whID   = "55555555-5555-4555-8555-555555555555"
	)
	st := newStubSQLState()
	st.order = &purchasemodel.PurchaseOrderEntity{
		ID: ordID, ProjectID: projID, Code: "PO-USD-1", SourceID: srcID, WarehouseID: whID,
		Status: purchaseenums.PurchaseStatusOrdered, Currency: "USD",
		ShippingFee: 20, TaxFee: 10, OtherFee: 0, // 整单总费用 30，订购 10 件 => 单件分摊 3.0
	}
	st.lines = []*purchasemodel.PurchaseLineEntity{{
		ID: lineID, OrderID: ordID, ProjectID: projID, SKUCode: "SKU-A", Quantity: 10, UnitPrice: 10.0,
	}}
	st.source = &purchasemodel.SourceEntity{
		ID: srcID, ProjectID: projID, Code: "SUP1", Name: "海外供应商", Type: purchaseenums.SourceTypeExternal, Status: purchaseenums.SourceStatusActive,
	}

	inv := &mockBatchInventory{
		wh:          &productcontract.WarehouseRef{ID: whID, Code: "SZ", Name: "苏州仓"},
		nextBatchID: "batch-rcpt-001",
	}
	svc := NewService(ServiceDeps{DB: openStubPurchaseDB(t, st), Projects: stubProjectResolver{id: projID}, Inventory: inv,
		FX:    stubFXService{baseCurrency: "CNY", rate: "7.2", rateID: 99},
		Media: stubMediaService{items: []*mediadto.AttachmentResp{{ID: 101, FileName: "rcpt.jpg", URL: "/uploads/rcpt.jpg"}}},
	})

	resp, err := svc.RegisterReceipt(context.Background(), &purchasedto.RegisterReceiptReq{
		ProjectID:     projID,
		OrderID:       ordID,
		RequestID:     "req-batch-1",
		OperatorID:    "alice",
		Remark:        "首批到货",
		AttachmentIDs: []int64{101},
		Lines:         []purchasedto.ReceiptLineReq{{LineID: lineID, Quantity: 4}},
	})
	if err != nil {
		t.Fatalf("RegisterReceipt 失败: %v", err)
	}

	if len(inv.createdReqs) != 1 {
		t.Fatalf("期望调用 CreateInboundBatchTx 1 次，实际 %d", len(inv.createdReqs))
	}
	got := inv.createdReqs[0]
	if got.SourceType != "purchase" || got.SourceRef != "PO-USD-1-R1" {
		t.Fatalf("SourceType/SourceRef 异常: %+v", got)
	}
	if got.Currency != "USD" || got.FXRate == nil || math.Abs(*got.FXRate-7.2) > 1e-9 {
		t.Fatalf("币种/汇率快照未正确透传: %+v", got)
	}
	if math.Abs(got.UnitCost-10.0) > 1e-9 || math.Abs(got.UnitFreight-3.0) > 1e-9 {
		t.Fatalf("原币单价或分摊运税单价错误: unit=%.4f freight=%.4f", got.UnitCost, got.UnitFreight)
	}
	wantBase := (10.0 + 3.0) * 7.2 // 93.6
	if math.Abs(got.BaseUnitCost-wantBase) > 1e-9 {
		t.Fatalf("本位币落地单价期望 %.4f，实际 %.4f", wantBase, got.BaseUnitCost)
	}
	if got.Quantity != 4 || got.OperatorID != "alice" || got.OperatorName != "alice" {
		t.Fatalf("数量或操作人异常: %+v", got)
	}
	if len(st.batchUpdates) != 1 {
		t.Fatalf("期望回写 1 条 receipt_item.batch_id，实际 %v", st.batchUpdates)
	}
	for _, bid := range st.batchUpdates {
		if bid != "batch-rcpt-001" {
			t.Fatalf("回写的 batch_id 期望 batch-rcpt-001，实际 %q", bid)
		}
	}
	if len(resp.Items) != 1 || resp.Items[0].BatchID != "batch-rcpt-001" {
		t.Fatalf("返回 ReceiptResp.Items 应包含回写的 BatchID，实际 %+v", resp.Items)
	}
}

// ===== 验收用例 2：采购退货优先按原收货行 source_batch_id 扣批与无原批回退 FIFO =====

func TestReturnPurchaseDeductsSourceBatchAndFallsBackToFIFO(t *testing.T) {
	const (
		projID = "11111111-1111-4111-8111-111111111111"
		ordID  = "22222222-2222-4222-8222-222222222222"
		srcID  = "44444444-4444-4444-8444-444444444444"
		whID   = "55555555-5555-4555-8555-555555555555"
		rcptID = "66666666-6666-4666-8666-666666666666"
	)

	t.Run("按原收货行自动带出 source_batch_id 精准扣批", func(t *testing.T) {
		st := newStubSQLState()
		fx := 7.2
		cost := 93.6
		origBatch := "batch-orig-001"
		st.order = &purchasemodel.PurchaseOrderEntity{
			ID: ordID, ProjectID: projID, Code: "PO-1", SourceID: srcID, WarehouseID: whID,
			Currency: "USD", FXRate: &fx,
		}
		st.receipts[rcptID] = &purchasemodel.ReceiptEntity{
			ID: rcptID, ProjectID: projID, OrderID: strPtr(ordID), WarehouseID: whID, Status: purchaseenums.ReceiptStatusPosted,
		}
		st.receiptItems["ri-with-batch"] = &purchasemodel.ReceiptItemEntity{
			ID: "ri-with-batch", ReceiptID: rcptID, ProjectID: projID,
			SKUCode: "SKU-A", Quantity: 5, UnitPrice: 10, BaseUnitCost: &cost, BatchID: &origBatch,
		}

		inv := &mockBatchInventory{wh: &productcontract.WarehouseRef{ID: whID, Code: "SZ", Name: "苏州仓"}}
		svc := NewService(ServiceDeps{DB: openStubPurchaseDB(t, st), Projects: stubProjectResolver{id: projID}, Inventory: inv})

		retID, err := svc.ReturnPurchase(context.Background(), &PurchaseReturnReq{
			ProjectID: projID, OrderID: ordID, WarehouseID: whID,
			Reason: "质量不合格", OperatorID: "u1", OperatorName: "Alice",
			Lines: []PurchaseReturnLine{{SKUCode: "SKU-A", Quantity: 2, ReceiptItemID: "ri-with-batch"}},
		})
		if err != nil {
			t.Fatalf("ReturnPurchase 失败: %v", err)
		}
		if len(inv.deductReqs) != 1 {
			t.Fatalf("期望调用 DeductBatchTx 1 次，实际 %d", len(inv.deductReqs))
		}
		d := inv.deductReqs[0]
		if d.ActionType != "purchase_return" || d.RefType != "purchase_return" || d.RefID != retID || d.Quantity != 2 {
			t.Fatalf("DeductBatchTx 参数异常: %+v", d)
		}
		if len(d.Picks) != 1 || d.Picks[0].BatchID != origBatch || d.Picks[0].Quantity != 2 {
			t.Fatalf("应按原收货行 batch_id 精准扣批，实际 Picks=%+v", d.Picks)
		}
		savedItems := st.returnItems[retID]
		if len(savedItems) != 1 || savedItems[0].SourceBatchID == nil || *savedItems[0].SourceBatchID != origBatch {
			t.Fatalf("退货行未落库 source_batch_id: %+v", savedItems)
		}
	})

	t.Run("无原批次时自动回退 FIFO 扣批", func(t *testing.T) {
		st := newStubSQLState()
		cost := 50.0
		st.order = &purchasemodel.PurchaseOrderEntity{
			ID: ordID, ProjectID: projID, Code: "PO-2", SourceID: srcID, WarehouseID: whID, Currency: "CNY",
		}
		st.receipts[rcptID] = &purchasemodel.ReceiptEntity{
			ID: rcptID, ProjectID: projID, OrderID: strPtr(ordID), WarehouseID: whID, Status: purchaseenums.ReceiptStatusPosted,
		}
		st.receiptItems["ri-no-batch"] = &purchasemodel.ReceiptItemEntity{
			ID: "ri-no-batch", ReceiptID: rcptID, ProjectID: projID,
			SKUCode: "SKU-B", Quantity: 5, UnitPrice: 50, BaseUnitCost: &cost, BatchID: nil,
		}

		inv := &mockBatchInventory{wh: &productcontract.WarehouseRef{ID: whID, Code: "SZ", Name: "苏州仓"}}
		svc := NewService(ServiceDeps{DB: openStubPurchaseDB(t, st), Projects: stubProjectResolver{id: projID}, Inventory: inv})

		retID, err := svc.ReturnPurchase(context.Background(), &PurchaseReturnReq{
			ProjectID: projID, OrderID: ordID, WarehouseID: whID,
			Reason: "运输破损", OperatorID: "u1", OperatorName: "Alice",
			Lines: []PurchaseReturnLine{{SKUCode: "SKU-B", Quantity: 3, ReceiptItemID: "ri-no-batch"}},
		})
		if err != nil {
			t.Fatalf("ReturnPurchase FIFO 失败: %v", err)
		}
		if len(inv.deductReqs) != 1 {
			t.Fatalf("期望调用 DeductBatchTx 1 次，实际 %d", len(inv.deductReqs))
		}
		d := inv.deductReqs[0]
		if len(d.Picks) != 0 || d.Quantity != 3 || d.ActionType != "purchase_return" {
			t.Fatalf("无原批应留空 Picks 走 FIFO，实际 %+v", d)
		}
		savedItems := st.returnItems[retID]
		if len(savedItems) != 1 || savedItems[0].SourceBatchID != nil {
			t.Fatalf("无原批退货行 source_batch_id 应为 nil: %+v", savedItems)
		}
	})

	t.Run("空退货原因被拒绝", func(t *testing.T) {
		st := newStubSQLState()
		inv := &mockBatchInventory{wh: &productcontract.WarehouseRef{ID: whID, Code: "SZ", Name: "苏州仓"}}
		svc := NewService(ServiceDeps{DB: openStubPurchaseDB(t, st), Projects: stubProjectResolver{id: projID}, Inventory: inv})
		_, err := svc.ReturnPurchase(context.Background(), &PurchaseReturnReq{
			ProjectID: projID, OrderID: ordID, WarehouseID: whID, Reason: "   ",
			Lines: []PurchaseReturnLine{{SKUCode: "SKU-A", Quantity: 1}},
		})
		if errKey(err) != purchaseenums.ErrInvalidParam {
			t.Fatalf("空退货原因期望 %s，实际 %v", purchaseenums.ErrInvalidParam, err)
		}
	})
}

// ===== 验收用例 3（服务层）：退货详情聚合原币/本位币/汇率快照、凭证与批次号 =====

func TestPurchaseReturnDetailAggregatesHeaderVouchersAndItems(t *testing.T) {
	const (
		projID = "11111111-1111-4111-8111-111111111111"
		ordID  = "22222222-2222-4222-8222-222222222222"
		srcID  = "44444444-4444-4444-8444-444444444444"
		whID   = "55555555-5555-4555-8555-555555555555"
		retID  = "77777777-7777-4777-8777-777777777777"
	)
	st := newStubSQLState()
	fx := 7.2
	cost := 180.0
	st.order = &purchasemodel.PurchaseOrderEntity{ID: ordID, ProjectID: projID, Code: "PO-USD-88"}
	st.source = &purchasemodel.SourceEntity{ID: srcID, ProjectID: projID, Name: "北美供货商"}
	st.returns[retID] = &purchasemodel.PurchaseReturnEntity{
		ID: retID, ProjectID: projID, ReturnNo: "RET-77777777",
		SourceID: srcID, OrderID: strPtr(ordID), WarehouseID: whID,
		Currency: "USD", FXRate: &fx, BaseTotal: 720.0,
		Reason: "质量不合格：外箱受潮", AttachmentIDs: `[101,102]`,
		OperatorName: "Alice", CreateTime: time.Date(2026, 12, 26, 10, 30, 0, 0, time.UTC),
	}
	st.returnItems[retID] = []*purchasemodel.PurchaseReturnItemEntity{{
		ID: "rti-1", ReturnID: retID, ProjectID: projID,
		ReceiptItemID: strPtr("ri-001"), SourceBatchID: strPtr("batch-001"),
		SKUCode: "SKU-A", Quantity: 4, UnitCost: &cost, BaseAmount: 720.0,
	}}

	inv := &mockBatchInventory{
		wh: &productcontract.WarehouseRef{ID: whID, Code: "SZ", Name: "苏州仓"},
		activeBatches: []inventorycontract.InventoryBatchItemResp{
			{ID: "batch-001", BatchNo: "B-20261226-001"},
		},
	}
	svc := NewService(ServiceDeps{DB: openStubPurchaseDB(t, st), Projects: stubProjectResolver{id: projID}, Inventory: inv,
		FX: stubFXService{baseCurrency: "CNY", rate: "7.2"},
		Media: stubMediaService{items: []*mediadto.AttachmentResp{
			{ID: 101, FileName: "damage.jpg", FileType: "image", MimeType: "image/jpeg", URL: "/uploads/damage.jpg"},
			{ID: 102, FileName: "report.pdf", FileType: "file", MimeType: "application/pdf", URL: "/uploads/report.pdf"},
		}},
	})

	detail, err := svc.PurchaseReturnDetail(context.Background(), projID, retID)
	if err != nil {
		t.Fatalf("PurchaseReturnDetail 失败: %v", err)
	}
	if detail.ReturnNo != "RET-77777777" || detail.OrderCode != "PO-USD-88" || detail.WarehouseName != "苏州仓" {
		t.Fatalf("退货详情单头异常: %+v", detail)
	}
	if detail.FXRate != "7.2" || detail.OrigTotal != "100.00" || detail.BaseTotal != "720.00" || !detail.HasOrigTotal {
		t.Fatalf("金额与汇率快照异常: %+v", detail)
	}
	if len(detail.Attachments) != 2 || !detail.Attachments[0].IsImage || detail.Attachments[1].IsImage {
		t.Fatalf("凭证附件解析异常: %+v", detail.Attachments)
	}
	if len(detail.Items) != 1 || detail.Items[0].ReceiptItemID != "ri-001" || detail.Items[0].SourceBatchNo != "B-20261226-001" {
		t.Fatalf("退货行批次/收货行映射异常: %+v", detail.Items)
	}
}

func strPtr(s string) *string { return &s }
