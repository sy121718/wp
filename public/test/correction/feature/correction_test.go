package feature

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionenums "go_wp/internal/module/correction/enums"
	correctionhttp "go_wp/internal/module/correction/inbound/http"
	correctionservice "go_wp/internal/module/correction/service"
	inventoryservice "go_wp/internal/module/inventory/service"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const testDocType = "order"
const project = "abbbaaaa-1111-4111-8111-222222222222"

func newDB(t *testing.T) *gorm.DB {
	db := support.NewMigratedPGTestDB(t)
	support.SeedProjectRow(t, db, project, "测试工程")
	return db
}

func registerDocuments(db *gorm.DB, svc correctioncontract.Service) {
	orderservice.NewService(orderservice.ServiceDeps{DB: db}).RegisterOrderCorrections(svc)
	purchaseservice.RegisterPurchaseCorrections(svc)
	inventoryservice.RegisterOutboundCorrections(svc)
}

func setupCorrections(t *testing.T, db *gorm.DB) *correctionservice.Service {
	t.Helper()
	svc := correctionservice.NewService(db)
	registerDocuments(db, svc)
	return svc
}

func insertRow(t *testing.T, db *gorm.DB, frozen bool) string {
	t.Helper()
	order := map[string]any{"project_id": project, "order_no": "CORR", "remark": "原备注", "status": "completed", "subtotal": 1000, "total": 900, "discount_amount": 100, "fx_rate": "1.25", "fx_base_code": "CNY", "currency": "USD", "base_total": 1125, "cost_total": 100, "profit_amount": 1025}
	if frozen {
		order["frozen_at"] = time.Now()
		order["completed_at"] = time.Now()
	}
	if err := db.Table("orders").Create(order).Error; err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.Table("orders").Where("project_id=?", project).Select("id::text").Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// 放行路径：已冻结 + 原因 + 白名单字段 → 写版本行并改本单。
func TestCorrectFrozenRowWritesVersionAndApplies(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)

	ver, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "客户要求改备注",
		Changes: map[string]string{"remark": "更正备注"}, OperatorName: "张三",
	})
	if err != nil {
		t.Fatalf("合法更正应放行: %v", err)
	}
	if ver.Version != 1 {
		t.Fatalf("首个更正版本应为 1，实际 %d", ver.Version)
	}
	var title string
	if err := db.Raw(`SELECT remark FROM orders WHERE id = ?`, id).Scan(&title).Error; err != nil {
		t.Fatalf("读回标题失败: %v", err)
	}
	if title != "更正备注" {
		t.Fatalf("更正后备注应为「更正备注」，实际 %q", title)
	}
	hist, _ := svc.History(context.Background(), project, testDocType, id)
	if len(hist) != 1 || hist[0].Reason != "客户要求改备注" {
		t.Fatalf("应有一条更正历史，实际 %+v", hist)
	}
}

// 拒绝 1：无原因。
func TestCorrectRejectsMissingReason(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "   ",
		Changes: map[string]string{"remark": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrReasonRequired)) {
		t.Fatalf("缺原因应拒绝，实际 %v", err)
	}
}

// 拒绝 2：白名单外字段。
func TestCorrectRejectsFieldOutsideWhitelist(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "改备注", Changes: map[string]string{"note": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrFieldNotAllowed)) {
		t.Fatalf("白名单外字段应拒绝，实际 %v", err)
	}
}

// 拒绝 3：未冻结单据不走更正。
func TestCorrectRejectsUnfrozenRow(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, false)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "r", Changes: map[string]string{"remark": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrDocFrozen)) {
		t.Fatalf("未冻结单据应拒绝更正，实际 %v", err)
	}
}

// 拒绝 4：绕过框架直接 SQL 改冻结行。
func TestRawUpdateFrozenRowRejected(t *testing.T) {
	db := newDB(t)
	_ = setupCorrections(t, db)
	id := insertRow(t, db, true)
	if err := db.Exec(`UPDATE orders SET remark = '绕过' WHERE id = ?`, id).Error; err == nil {
		t.Fatalf("直接 SQL 改冻结行应被触发器拒绝")
	}
	// doc_corrections 自身也不可改删（FOR EACH ROW 触发器只在命中行时触发，
	// 所以必须先有一行才能验证 UPDATE 被拒）。
	var corrID string
	if err := db.Raw(`INSERT INTO public.doc_corrections (doc_type, doc_id, version, reason)
		VALUES ('x','y',1,'r') RETURNING id`).Scan(&corrID).Error; err != nil {
		t.Fatalf("插入更正行失败: %v", err)
	}
	if err := db.Exec(`UPDATE public.doc_corrections SET reason = 'z' WHERE id = ?`, corrID).Error; err == nil {
		t.Fatalf("doc_corrections 应拒绝 UPDATE")
	}
	if err := db.Exec(`DELETE FROM public.doc_corrections WHERE id = ?`, corrID).Error; err == nil {
		t.Fatalf("doc_corrections 应拒绝 DELETE")
	}
}

// 版本递增：连续两次更正得 v2。
func TestCorrectVersionsIncrement(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	ctx := context.Background()
	if _, err := svc.Correct(ctx, &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "第一次", Changes: map[string]string{"remark": "A"},
	}); err != nil {
		t.Fatalf("第一次更正失败: %v", err)
	}
	second, err := svc.Correct(ctx, &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "第二次", Changes: map[string]string{"remark": "B"},
	})
	if err != nil {
		t.Fatalf("第二次更正失败: %v", err)
	}
	if second.Version != 2 {
		t.Fatalf("第二次更正版本应为 2，实际 %d", second.Version)
	}
}

// 冻结行带着 correction_id 也不允许物理删除。
func TestDeleteFrozenRowRejectedEvenWithCorrection(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	// 先做一次合法更正，确保存在匹配的版本行。
	if _, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "改备注", Changes: map[string]string{"remark": "A"},
	}); err != nil {
		t.Fatalf("更正失败: %v", err)
	}
	var corrID string
	if err := db.Raw(`SELECT id::text FROM public.doc_corrections WHERE doc_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&corrID).Error; err != nil {
		t.Fatalf("取更正 id 失败: %v", err)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if serr := tx.Exec(`SELECT set_config('app.correction_id', ?, true)`, corrID).Error; serr != nil {
			return serr
		}
		return tx.Exec(`DELETE FROM orders WHERE id = ?`, id).Error
	})
	if err == nil {
		t.Fatalf("冻结行即使带 correction_id 也不允许 DELETE")
	}
}

// 冻结行不允许把 frozen_at 改回 NULL（实质解冻），即使带 correction_id。
func TestUnfreezeFrozenRowRejected(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	if _, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		ProjectID: project, DocType: testDocType, DocID: id, Reason: "改备注", Changes: map[string]string{"remark": "A"},
	}); err != nil {
		t.Fatalf("更正失败: %v", err)
	}
	var corrID string
	if err := db.Raw(`SELECT id::text FROM public.doc_corrections WHERE doc_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&corrID).Error; err != nil {
		t.Fatalf("取更正 id 失败: %v", err)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if serr := tx.Exec(`SELECT set_config('app.correction_id', ?, true)`, corrID).Error; serr != nil {
			return serr
		}
		return tx.Exec(`UPDATE orders SET frozen_at = NULL WHERE id = ?`, id).Error
	})
	if err == nil {
		t.Fatalf("冻结行不允许把 frozen_at 改回 NULL")
	}
}

func TestCorrectionApplyReportsFailure(t *testing.T) {
	db := newDB(t)
	id := insertRow(t, db, true)
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = casbin.Close() })
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(view.UseSuccess(view.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", int64(888)); c.Next() })
	m := correctionhttp.NewCorrectionModule(correctionhttp.CorrectionDeps{Platform: &platform.Platform{DB: db, AdminPages: r.Group("/admin")}})
	m.Setup()
	registerDocuments(db, m.Service)
	send := func(kind, key, value string, want int) {
		t.Helper()
		data := url.Values{"projectId": {project}, "docId": {id}, "docType": {kind}, "reason": {"金额核对"}, "fieldKey": {key}, "fieldValue": {value}}
		req := httptest.NewRequest("POST", "/admin/corrections/apply", strings.NewReader(data.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want || strings.Contains(rec.Body.String(), "SQLSTATE") {
			t.Fatalf("%s %s=%s 状态 %d 预期 %d %.180s", kind, key, value, rec.Code, want, rec.Body.String())
		}
	}
	grant := func(path, permission string) {
		if _, err := casbin.GetEnforcer().AddPolicy("888", path, "POST", permission); err != nil {
			t.Fatal(err)
		}
	}
	send("order", "remark", "x", 403)
	grant("/admin/corrections/apply", "correction:apply")
	for _, kind := range []string{"order", "purchase_order", "purchase_receipt", "purchase_bill", "purchase_payment", "outbound_order"} {
		send(kind, "remark", "x", 403)
	}
	grant("/api/order/update", "order:update")
	send("purchase_order", "remark", "x", 403)
	send("unknown", "remark", "x", 400)
	send("order", "ship_name", strings.Repeat("名", 61), 422)
	send("order", "fee_total", "1.2", 422)
	send("order", "refund_total", "-1", 422)
	send("order", "discount_amount", "1001", 400)
	send("order", "discount_amount", "300", 200)
	hist, err := m.Service.History(t.Context(), project, testDocType, id)
	if err != nil || len(hist) != 1 || hist[0].OperatorName != "888" {
		t.Fatalf("拒绝不留版本，成功记录可信操作人 %+v %v", hist, err)
	}
}

func TestDiscountCorrectionPreservesPaidTotalAndSettlement(t *testing.T) {
	db := newDB(t)
	svc := setupCorrections(t, db)
	id := insertRow(t, db, true)
	model := ordermodel.NewOrderModel(db)
	now := time.Now()
	check := func(discount, ship, base, revenue int64) {
		t.Helper()
		v, err := svc.Correct(t.Context(), &correctioncontract.CorrectReq{ProjectID: project, DocType: "order", DocID: id, Reason: "折扣复核", Changes: map[string]string{"customer_shipping_fee": strconv.FormatInt(ship, 10), "discount_amount": strconv.FormatInt(discount, 10)}})
		if err != nil {
			t.Fatal(err)
		}
		var row ordermodel.OrderEntity
		if err := db.Where("id=?", id).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.Total != 900 || row.BaseTotal != base || row.ProfitAmount != revenue-100 || row.FrozenAt == nil || !strings.Contains(v.Diff, "profit_amount") {
			t.Fatalf("冻结账错误 %d %d %d %+v", row.Total, row.BaseTotal, row.ProfitAmount, v.Diff)
		}
		buckets, _, err := model.SettlementBuckets(t.Context(), project, "completed", "day", now.Add(-time.Hour), now.Add(time.Hour), ordermodel.OrderOverviewFilter{})
		if err != nil || len(buckets) != 1 || buckets[0].Revenue != revenue || buckets[0].Profit != row.ProfitAmount {
			t.Fatalf("结算不一致 %+v %v", buckets, err)
		}
	}
	check(300, 100, 875, 1000)
	check(1000, 0, 0, 0)
	check(100, 0, 1125, 1125)
}
