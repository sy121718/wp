package feature

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionenums "go_wp/internal/module/correction/enums"
	correctionservice "go_wp/internal/module/correction/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

const testDocType = "_t_corr_order"

// setupFrozenTable 建一张测试用可冻结表并注册规格。
func setupFrozenTable(t *testing.T, db *gorm.DB) *correctionservice.Service {
	t.Helper()
	if err := db.Exec(`DROP TABLE IF EXISTS public._t_corr_order CASCADE`).Error; err != nil {
		t.Fatalf("清理测试表失败: %v", err)
	}
	if err := db.Exec(`CREATE TABLE public._t_corr_order (
		id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
		title text DEFAULT '' NOT NULL,
		note  text DEFAULT '' NOT NULL,
		frozen_at timestamptz
	)`).Error; err != nil {
		t.Fatalf("建测试表失败: %v", err)
	}
	if err := db.Exec(`DROP TRIGGER IF EXISTS trg_t_corr_order_guard ON public._t_corr_order`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER trg_t_corr_order_guard BEFORE UPDATE OR DELETE ON public._t_corr_order
		FOR EACH ROW EXECUTE FUNCTION public.doc_freeze_guard('` + testDocType + `')`).Error; err != nil {
		t.Fatalf("挂触发器失败: %v", err)
	}
	svc := correctionservice.NewService(db)
	svc.Register(correctioncontract.DocSpec{
		Type: testDocType, Table: "_t_corr_order",
		AllowedFields: []string{"title"},
	})
	t.Cleanup(func() { _ = db.Exec(`DROP TABLE IF EXISTS public._t_corr_order CASCADE`).Error })
	return svc
}

func insertRow(t *testing.T, db *gorm.DB, frozen bool) string {
	t.Helper()
	var id string
	q := `INSERT INTO public._t_corr_order (title, note, frozen_at) VALUES ('原始标题','n', %s) RETURNING id`
	if frozen {
		q = `INSERT INTO public._t_corr_order (title, note, frozen_at) VALUES ('原始标题','n', now()) RETURNING id`
	} else {
		q = `INSERT INTO public._t_corr_order (title, note) VALUES ('原始标题','n') RETURNING id`
	}
	if err := db.Raw(q).Scan(&id).Error; err != nil {
		t.Fatalf("插入测试行失败: %v", err)
	}
	return id
}

func newDB(t *testing.T) *gorm.DB {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	return db
}

// 放行路径：已冻结 + 原因 + 白名单字段 → 写版本行并改本单。
func TestCorrectFrozenRowWritesVersionAndApplies(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)

	ver, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "客户要求改标题",
		Changes: map[string]string{"title": "更正标题"}, OperatorName: "张三",
	})
	if err != nil {
		t.Fatalf("合法更正应放行: %v", err)
	}
	if ver.Version != 1 {
		t.Fatalf("首个更正版本应为 1，实际 %d", ver.Version)
	}
	var title string
	if err := db.Raw(`SELECT title FROM public._t_corr_order WHERE id = ?`, id).Scan(&title).Error; err != nil {
		t.Fatalf("读回标题失败: %v", err)
	}
	if title != "更正标题" {
		t.Fatalf("更正后标题应为「更正标题」，实际 %q", title)
	}
	hist, _ := svc.History(context.Background(), testDocType, id)
	if len(hist) != 1 || hist[0].Reason != "客户要求改标题" {
		t.Fatalf("应有一条更正历史，实际 %+v", hist)
	}
}

// 拒绝 1：无原因。
func TestCorrectRejectsMissingReason(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "   ",
		Changes: map[string]string{"title": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrReasonRequired)) {
		t.Fatalf("缺原因应拒绝，实际 %v", err)
	}
}

// 拒绝 2：白名单外字段。
func TestCorrectRejectsFieldOutsideWhitelist(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "改备注", Changes: map[string]string{"note": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrFieldNotAllowed)) {
		t.Fatalf("白名单外字段应拒绝，实际 %v", err)
	}
}

// 拒绝 3：未冻结单据不走更正。
func TestCorrectRejectsUnfrozenRow(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, false)
	_, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "r", Changes: map[string]string{"title": "x"},
	})
	if !errors.Is(err, correctionenums.Err(correctionenums.ErrDocFrozen)) {
		t.Fatalf("未冻结单据应拒绝更正，实际 %v", err)
	}
}

// 拒绝 4：绕过框架直接 SQL 改冻结行。
func TestRawUpdateFrozenRowRejected(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	_ = setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	if err := db.Exec(`UPDATE public._t_corr_order SET title = '绕过' WHERE id = ?`, id).Error; err == nil {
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
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	ctx := context.Background()
	if _, err := svc.Correct(ctx, &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "第一次", Changes: map[string]string{"title": "A"},
	}); err != nil {
		t.Fatalf("第一次更正失败: %v", err)
	}
	second, err := svc.Correct(ctx, &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "第二次", Changes: map[string]string{"title": "B"},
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
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	// 先做一次合法更正，确保存在匹配的版本行。
	if _, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "改标题", Changes: map[string]string{"title": "A"},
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
		return tx.Exec(`DELETE FROM public._t_corr_order WHERE id = ?`, id).Error
	})
	if err == nil {
		t.Fatalf("冻结行即使带 correction_id 也不允许 DELETE")
	}
}

// 冻结行不允许把 frozen_at 改回 NULL（实质解冻），即使带 correction_id。
func TestUnfreezeFrozenRowRejected(t *testing.T) {
	db := newDB(t)
	if db == nil {
		return
	}
	svc := setupFrozenTable(t, db)
	id := insertRow(t, db, true)
	if _, err := svc.Correct(context.Background(), &correctioncontract.CorrectReq{
		DocType: testDocType, DocID: id, Reason: "改标题", Changes: map[string]string{"title": "A"},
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
		return tx.Exec(`UPDATE public._t_corr_order SET frozen_at = NULL WHERE id = ?`, id).Error
	})
	if err == nil {
		t.Fatalf("冻结行不允许把 frozen_at 改回 NULL")
	}
}
