package feature

import (
	"errors"
	"maps"
	"testing"

	"gorm.io/gorm"

	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

func TestProductModuleSettings(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	projects := projectservice.NewService(f.db)
	svc := productservice.NewService(f.db, projects, f.changes, nil)
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "另一商品工程"})
	if err != nil {
		t.Fatal(err)
	}
	defaults := productdto.ProductSettingsResp{
		WarnBelowCost: true, DefaultBundleLayout: "list", CatalogPageSize: 12,
		DefaultProductStatus: "draft", AllowComments: true, CommentPurchaseRequired: true,
	}
	check := func(pid string, want productdto.ProductSettingsResp) {
		t.Helper()
		got, err := svc.GetProductSettings(ctx, pid)
		if err != nil || got == nil || *got != want {
			t.Fatalf("工程 %s 读取 %+v，期望 %+v，错误 %v", pid, got, want, err)
		}
	}
	check(f.projectID, defaults)
	if err := projects.SaveModuleSettings(ctx, f.projectID, "content", json.RawMessage(`{"article_page_size":31}`)); err != nil {
		t.Fatal(err)
	}
	if err := projects.SaveModuleSettings(ctx, f.projectID, "product", json.RawMessage(`{"allow_comments":false,"default_product_status":"published"}`)); err != nil {
		t.Fatal(err)
	}
	partial := defaults
	partial.AllowComments = false
	partial.DefaultProductStatus = "published"
	check(f.projectID, partial)
	desired := productdto.ProductSettingsResp{
		DefaultBundleLayout: " grid ", CatalogPageSize: 45, DefaultProductStatus: "published", CatalogMode: true, NewBadgeDays: 10,
	}
	if err := svc.SaveProductSettings(ctx, f.projectID, &desired, "7", "编辑"); err != nil {
		t.Fatal(err)
	}
	desired.DefaultBundleLayout = "grid"
	check(f.projectID, desired)
	check(other.ID, defaults)
	raw, err := projects.GetModuleSettings(ctx, f.projectID, "product")
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"warn_below_cost": false, "default_bundle_layout": "grid", "catalog_page_size": float64(45),
		"default_product_status": "published", "allow_comments": false, "comment_purchase_required": false,
		"catalog_mode": true, "new_badge_days": float64(10),
	}
	if !maps.Equal(stored, want) {
		t.Fatalf("商品设置应只写八个业务字段 %s", raw)
	}
	sibling, err := projects.GetModuleSettings(ctx, f.projectID, "content")
	if err != nil {
		t.Fatal(err)
	}
	var content struct {
		PageSize int `json:"article_page_size"`
	}
	if err := json.Unmarshal(sibling, &content); err != nil || content.PageSize != 31 {
		t.Fatalf("覆盖了同工程的其他模块配置 %s %v", sibling, err)
	}
	bad := productdto.ProductSettingsResp{DefaultBundleLayout: "bad", CatalogPageSize: 61, DefaultProductStatus: "archive", NewBadgeDays: 366}
	if err := svc.SaveProductSettings(ctx, other.ID, &bad, "8", "编辑"); err != nil {
		t.Fatal(err)
	}
	check(other.ID, productdto.ProductSettingsResp{DefaultBundleLayout: "list", CatalogPageSize: 12, DefaultProductStatus: "draft"})
	if err := rls.InProjectScope(ctx, f.db, other.ID, func(tx *gorm.DB) error {
		if _, err := svc.GetProductSettings(tx.Statement.Context, f.projectID); !errors.Is(err, rls.ErrProjectScopeMismatch) {
			t.Fatalf("跨工程读取没有拒绝 %v", err)
		}
		return svc.SaveProductSettings(tx.Statement.Context, f.projectID, &bad, "9", "其他工程")
	}); !errors.Is(err, rls.ErrProjectScopeMismatch) {
		t.Fatalf("跨工程写入没有拒绝 %v", err)
	}
	check(f.projectID, desired)
	if err := projects.SaveModuleSettings(ctx, other.ID, "product", json.RawMessage(`{"catalog_page_size":"bad"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetProductSettings(ctx, other.ID); err == nil || svc.CatalogPageSize(ctx, other.ID) != 12 {
		t.Fatalf("读取损坏设置应返回错误，前台目录应回退默认页数 %v", err)
	}
}

func TestProductModuleSettingsAndAuditAreAtomic(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	projects := projectservice.NewService(f.db)
	svc := productservice.NewService(f.db, projects, f.changes, nil)
	original := productdto.ProductSettingsResp{DefaultBundleLayout: "table", DefaultProductStatus: "draft", CatalogPageSize: 19}
	if err := svc.SaveProductSettings(ctx, f.projectID, &original, "1", "原编辑"); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetProductSettings(ctx, f.projectID); err != nil || *got != original {
		t.Fatalf("读取初始配置 %v %v", got, err)
	}
	next := original
	next.CatalogPageSize = 27
	// PostgreSQL 的 text 拒绝 NUL 字符，在实际插入审计行时触发错误。
	if err := svc.SaveProductSettings(ctx, f.projectID, &next, "2", "审计\x00失败"); err == nil {
		t.Fatal("审计失败时商品设置应保存失败")
	}
	rollback := errors.New("回滚外层事务")
	err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if err := svc.SaveProductSettings(txCtx, f.projectID, &next, "3", "外层事务"); err != nil {
			return err
		}
		got, err := svc.GetProductSettings(txCtx, f.projectID)
		if err != nil {
			return err
		}
		if *got != next {
			return errors.New("事务内仍读到缓存旧值")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("外层事务未按预期回滚 %v", err)
	}
	for _, reader := range []*productservice.Service{svc, productservice.NewService(f.db, projectservice.NewService(f.db), f.changes, nil)} {
		if got, err := reader.GetProductSettings(ctx, f.projectID); err != nil || *got != original {
			t.Fatalf("失败后缓存或数据库仍保留已回滚配置 %v %v", got, err)
		}
	}
	var rows []productmodel.SettingAuditEntity
	if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND module = ?", f.projectID, "product").Find(&rows).Error
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].OperatorID != "1" || rows[0].OperatorName != "原编辑" || rows[0].SettingKey != "product" || rows[0].NewValue != "saved" {
		t.Fatalf("设置与审计没有一并回滚 %+v", rows)
	}
}
