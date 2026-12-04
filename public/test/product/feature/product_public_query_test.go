package feature

import (
	"context"
	"testing"

	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// pqFixture 只装配公开查询需要的端口：不带库存服务，否则发布校验会走 SKU 规则。
type pqFixture struct {
	db        *gorm.DB
	svc       *productservice.Service
	projects  *projectservice.Service
	projectID string
}

func newPQFixture(t *testing.T) *pqFixture {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败：%v", err)
	}
	loadFeatureWords(t, db)
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "公开商品查询测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	svc := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), l10nservice.New(l10nservice.Deps{DB: db}))
	return &pqFixture{db: db, svc: svc, projects: projects, projectID: project.ID}
}

func productQueryCounts(t *testing.T, db *gorm.DB, run func()) map[string]int {
	t.Helper()
	counts := map[string]int{}
	name := "product-query-" + uuid.NewString()
	if err := db.Callback().Query().After("gorm:after_query").Register(name, func(tx *gorm.DB) {
		counts[tx.Statement.Table]++
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove(name)
	run()
	return counts
}

func TestPublicProductOptionsReadsOnlyRequiredRelations(t *testing.T) {
	f := newPQFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	enabled := true
	attr, err := f.svc.CreateAttribute(ctx, &productdto.CreateAttributeReq{
		ProjectID: f.projectID, Name: "颜色", Key: "color", IsVariation: &enabled,
		Values: []productdto.AttributeValueReq{{Key: "red", Label: "红色", Enabled: &enabled}},
	})
	if err != nil {
		t.Fatal(err)
	}
	category, err := f.svc.CreateCategory(ctx, &productdto.CreateCategoryReq{ProjectID: f.projectID, Name: "杯具", Slug: "cups"})
	if err != nil {
		t.Fatal(err)
	}
	brand, err := f.svc.CreateBrand(ctx, &productdto.CreateBrandReq{ProjectID: f.projectID, Name: "茶具", Slug: "tea"})
	if err != nil {
		t.Fatal(err)
	}
	tag, err := f.svc.CreateTag(ctx, &productdto.CreateTagReq{ProjectID: f.projectID, Name: "推荐", Slug: "featured", Kind: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	product, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "红杯", Slug: "red-cup",
		AttributeIDs: []string{attr.ID}, CategoryIDs: []string{category.ID}, BrandID: brand.ID, TagIDs: []string{tag.ID}})
	if err != nil {
		t.Fatal(err)
	}
	published := productenums.StatusPublished
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ID: product.ID, Status: &published}); err != nil {
		t.Fatal(err)
	}
	if err = f.db.Exec(
		`UPDATE product_variants SET option_values = '{"color":"red"}'::jsonb WHERE product_id = ?`, product.ID).Error; err != nil {
		t.Fatal(err)
	}
	seedFieldTranslation(t, f.db, f.projectID, "attribute", attr.ID, "name", "en-US", "颜色", "Color")
	seedFieldTranslation(t, f.db, f.projectID, "attribute", attr.ID, "values", "en-US", "红色", "Red")
	counts := productQueryCounts(t, f.db, func() {
		out, err := f.svc.PublicProductOptions(ctx, &productdto.PublicProductOptionsReq{ProjectID: f.projectID, ProductID: product.ID, Lang: "en-US"})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Options) != 1 || out.Options[0].Name != "Color" || len(out.Options[0].Values) != 1 || out.Options[0].Values[0].Name != "Red" {
			t.Fatalf("规格翻译或引用丢失: %+v", out)
		}
	})
	if counts["product_attributes"] != 1 {
		t.Errorf("属性应只读一次，实际 %v", counts)
	}
	for _, table := range []string{"product_categories", "product_brands", "product_tags"} {
		if counts[table] != 0 {
			t.Errorf("规格接口额外读取 %s: %v", table, counts)
		}
	}
}
