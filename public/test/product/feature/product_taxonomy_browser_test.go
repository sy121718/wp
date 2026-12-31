package feature

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	l10nservice "go_wp/internal/module/l10n/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type pricingBrowserFailureKey struct{}

// TestTaxonomyMigrationRealBrowser 使用临时 PG、Redis 和完整生产路由验收四类主数据操作。
func TestTaxonomyMigrationRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_TAXONOMY_BROWSER") != "1" {
		t.Skip("设置 GOWP_TAXONOMY_BROWSER=1 运行隔离分类法浏览器验收")
	}
	script, err := filepath.Abs("testdata/taxonomy-migration-browser.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("WP_TEST_TPL_CLEANUP", "0")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "disabled.sock"))
	startProductOperatorRedis(t)
	cfg := support.NewComponentTestConfig(t)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Chdir(t.TempDir())
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(e *web.Router) {
		e.Use(func(c *web.Ctx) {
			if c.Request().URL.Path == "/admin/product-pricing" {
				fault := c.GetHeader("X-Pricing-Test-Failure")
				if fault == "product_categories" || fault == "product_brands" || fault == "product_tags" {
					*c.Request() = *c.Request().WithContext(context.WithValue(c.Context(), pricingBrowserFailureKey{}, fault))
				}
			}
			c.Next()
		})
		var buildErr error
		assembly, buildErr = routers.BuildAssembly(t.Context(), e, nil)
		if buildErr != nil {
			if assembly != nil {
				assembly.Stop()
			}
			t.Fatal(buildErr)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	const queryHook = "test:pricing-filter-failure"
	if err := db.Callback().Query().Before("gorm:query").Register(queryHook, func(tx *gorm.DB) {
		fault, _ := tx.Statement.Context.Value(pricingBrowserFailureKey{}).(string)
		if fault != "" && tx.Statement.Table == fault {
			tx.AddError(errors.New("private pricing filter failure SQLSTATE 42P01"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Query().Remove(queryHook); err != nil {
			t.Error(err)
		}
	})
	projects := projectservice.NewService(db)
	primary, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "商品分类法验收工程"})
	if err != nil {
		t.Fatal(err)
	}
	secondary, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "分类法隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), l10nservice.New(l10nservice.Deps{DB: db}))
	foreign := map[string]string{}
	for _, pid := range []string{primary.ID, secondary.ID} {
		category, err := products.CreateCategory(t.Context(), &productdto.CreateCategoryReq{ProjectID: pid, Name: "已有分类", Slug: "existing-category"})
		if err != nil {
			t.Fatal(err)
		}
		brand, err := products.CreateBrand(t.Context(), &productdto.CreateBrandReq{ProjectID: pid, Name: "已有品牌", Slug: "existing-brand"})
		if err != nil {
			t.Fatal(err)
		}
		attribute, err := products.CreateAttribute(t.Context(), &productdto.CreateAttributeReq{ProjectID: pid, Name: "已有属性", Key: "existing-attribute"})
		if err != nil {
			t.Fatal(err)
		}
		tag, err := products.CreateTag(t.Context(), &productdto.CreateTagReq{ProjectID: pid, Name: "已有标签", Slug: "existing-tag", Kind: "manual"})
		if err != nil {
			t.Fatal(err)
		}
		if pid == secondary.ID {
			foreign = map[string]string{"category": category.ID, "brand": brand.ID, "attribute": attribute.ID, "tag": tag.ID}
		}
	}
	if err := support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := support.LoginAdminSession(t, engine, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	input, err := json.Marshal(map[string]any{"origin": server.URL, "cookie": admin.Cookie, "projectId": primary.ID, "secondaryId": secondary.ID, "foreign": foreign, "evidenceDir": os.Getenv("GOWP_PRODUCT_MIGRATION_EVIDENCE")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("分类法实际浏览器失败：%v\n%s", err, output)
	}
	var result struct {
		Edited map[string]string `json:"edited"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Edited) != 4 {
		t.Fatalf("浏览器未完成四类编辑：%v %s", err, output)
	}
	for kind, table := range map[string]string{"category": "product_categories", "brand": "product_brands", "attribute": "product_attributes", "tag": "product_tags"} {
		var count int64
		if err := db.WithContext(context.Background()).Table(table).Where("project_id = ? AND name = ?", primary.ID, result.Edited[kind]).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("%s 编辑结果应精确落库一次：count=%d err=%v", kind, count, err)
		}
		if err := db.Table(table).Where("project_id = ? AND name = ?", primary.ID, "迁移抽屉-"+kind).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("%s 重挂抽屉应精确创建一次：count=%d err=%v", kind, count, err)
		}
	}
	var rule struct{ Kind, RuleType string }
	if err := db.Table("product_tags").Select("kind, rule_type").Where("project_id = ? AND name = ?", primary.ID, result.Edited["tag"]).Take(&rule).Error; err != nil || rule.Kind != "rule" || rule.RuleType != "new_arrival" {
		t.Fatalf("标签规则没有持久化：%+v %v", rule, err)
	}
	var attributeID string
	if err := db.Table("product_attributes").Select("id").Where("project_id = ? AND name = ?", primary.ID, result.Edited["attribute"]).Scan(&attributeID).Error; err != nil {
		t.Fatal(err)
	}
	attribute, err := products.GetAttribute(t.Context(), &productdto.GetAttributeReq{ID: attributeID, ProjectID: primary.ID})
	if err != nil || len(attribute.Values) != 2 || attribute.Values[0].Key != "red" || attribute.Values[1].Key != "blue" {
		t.Fatalf("属性值顺序没有持久化：%+v %v", attribute, err)
	}
	t.Log("四列表、八个new/edit、重挂抽屉、失败留值重试、工程隔离与PG结果均已回读")
}
