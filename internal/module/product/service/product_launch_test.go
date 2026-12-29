package productservice_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	inventoryservice "go_wp/internal/module/inventory/service"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func requireLaunch(t *testing.T, got productservice.ProductLaunch, want map[string]string) {
	t.Helper()
	states := make(map[string]string)
	for _, step := range got.Steps {
		states[step.Key] = step.State
	}
	if len(states) != 10 || len(got.Steps) != 10 {
		t.Fatalf("检查项缺失或重复 %v", got.Steps)
	}
	for key, state := range want {
		if states[key] != state {
			t.Errorf("%s 得到 %q，期望 %q，全部检查 %v", key, states[key], state, got.Steps)
		}
	}
}

func TestProductLaunchSavedFacts(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid, wh := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "上线检查")
	fx := seedParityFixture(t, db, pid)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO inventory_skus(project_id,sku_code) VALUES (?, 'REF')", pid)
	exec("INSERT INTO inventory_warehouses(project_id,id,code,name) VALUES (?,?,'A','主仓')", pid, wh)
	exec("INSERT INTO inventory_stocks(project_id,warehouse_id,product_id,sku_code,quantity,track_quantity) VALUES (?,?,?,'REF',5,true)", pid, wh, fx.variantProduct)
	exec(`UPDATE product_variants SET sku_lines='[{"sku_code":"REF","qty":2}]' WHERE product_id=?`, fx.variantProduct)
	ctx := context.Background()
	project := projectservice.NewService(db)
	if err := project.SaveModuleSettings(ctx, pid, "product", json.RawMessage(`{"default_product_status":"published"}`)); err != nil {
		t.Fatal(err)
	}
	svc := productservice.NewService(db, project, stubMasterDataChanges{}, nil)
	svc.Link(productservice.ProductLinkDeps{Inventory: inventoryservice.NewService(db, project, "", nil)})
	if got := productservice.NewProductStatus(ctx, svc.GetProductSettings, pid); got != "published" {
		t.Fatalf("默认状态 %q", got)
	}
	restricted, err := svc.ProductEditPageResp(ctx, pid, fx.variantProduct, false)
	if err != nil {
		t.Fatal(err)
	}
	if restricted.ActiveSKUCodes != nil {
		t.Fatal("不具备库存查看权限时不应核查 SKU")
	}
	limited := productservice.CheckProductLaunch(restricted, productcontract.ProductSites{}, l10ncontract.EditFacts{})
	requireLaunch(t, limited, map[string]string{"stock": "unknown"})
	if limited.InStockVariants != 0 || limited.UnconfiguredVariants != 0 {
		t.Fatalf("未授权时泄露库存统计 %+v", limited)
	}
	check := func() productservice.ProductLaunch {
		t.Helper()
		facts, err := svc.ProductEditPageResp(ctx, pid, fx.variantProduct, true)
		if err != nil {
			t.Fatal(err)
		}
		return productservice.CheckProductLaunch(facts, productcontract.ProductSites{Known: true}, l10ncontract.EditFacts{})
	}
	got := check()
	requireLaunch(t, got, map[string]string{"basic": "ready", "price": "ready", "stock": "ready", "targets": "missing", "language": "unknown", "status": "ready", "publication": "unknown"})
	if got.EnabledVariants != 2 || got.PricedVariants != 2 || got.InStockVariants != 2 || got.Next != "targets" {
		t.Fatalf("首轮检查 %+v", got)
	}
	exec("UPDATE product_variants SET stock_limit=0 WHERE product_id=? AND sort=1", fx.variantProduct)
	got = check()
	requireLaunch(t, got, map[string]string{"stock": "review"})
	if got.InStockVariants != 1 {
		t.Fatalf("未识别可售上限 %+v", got)
	}
	exec("UPDATE inventory_skus SET status='disabled' WHERE project_id=?", pid)
	got = check()
	requireLaunch(t, got, map[string]string{"stock": "missing"})
	if got.UnconfiguredVariants != 2 || got.InStockVariants != 0 || got.Next != "stock" {
		t.Fatalf("未识别已停用 SKU %+v", got)
	}
}

func TestProductLaunchSeparatesStockTargetsAndLanguage(t *testing.T) {
	v := &productdto.VariantResp{Enabled: true, Available: 1, SKULines: []productdto.VariantSKULineResp{{SKUCode: "sample", Qty: 1}}}
	p := &productdto.ProductResp{Name: "商品", Slug: "demo", Status: "draft", Images: []string{"img", " img ", " "}, DefaultImage: "img", Variants: []*productdto.VariantResp{nil, v, {Enabled: false, Price: 12, Available: 5}}}
	facts := &productdto.EditPageResp{Product: p}
	sites := productcontract.ProductSites{Known: true, Sites: []projectcontract.SiteResp{{ID: "a", Status: "active"}, {ID: "b", Status: "disabled"}}, TargetIDs: []string{"a", "b"}, Targets: map[string]bool{"a": true, "b": true}}
	langs := l10ncontract.EditFacts{DefaultLang: "zh", Langs: []string{"zh", "en"}, Lang: "en", Localized: true, Slots: l10ncontract.EditorSlots{Todo: 1}}
	check := func() productservice.ProductLaunch { return productservice.CheckProductLaunch(facts, sites, langs) }
	got := check()
	requireLaunch(t, got, map[string]string{"basic": "ready", "images": "ready", "price": "review", "stock": "unknown", "seo": "optional", "targets": "review", "language": "missing", "status": "missing", "preview": "review", "publication": "unknown"})
	if got.EnabledVariants != 1 || got.ImageCount != 1 || got.TargetCount != 2 || got.ActiveTargetCount != 1 || got.LanguageCount != 2 {
		t.Fatalf("统计异常 %+v", got)
	}
	facts.ActiveSKUCodes = map[string]bool{"SAMPLE": true}
	p.StockState = "infinite"
	langs.Slots = l10ncontract.EditorSlots{Synced: 2}
	requireLaunch(t, check(), map[string]string{"stock": "review", "language": "ready"})
	sites.Sites[0].EnabledLangs = []string{"zh", "en", "de"}
	requireLaunch(t, check(), map[string]string{"language": "review"})
	p.StockUnknown = true
	langs.Langs = append(langs.Langs, "de")
	sites = productcontract.ProductSites{}
	requireLaunch(t, check(), map[string]string{"stock": "unknown", "language": "review", "targets": "unknown"})
	p.StockUnknown = false
	v.SKULines = nil
	langs = l10ncontract.EditFacts{DefaultLang: "zh"}
	requireLaunch(t, check(), map[string]string{"stock": "missing", "language": "optional"})
	p.Variants = nil
	requireLaunch(t, check(), map[string]string{"stock": "missing", "price": "missing"})
}

type launchProbe struct {
	presentationcontract.PresentationService
	calls            int
	project, product string
}

func (p *launchProbe) CheckEntityPublications(_ context.Context, projectID, kind, productID string, targets []presentationcontract.PublicationTarget) ([]presentationcontract.PublicationCheck, error) {
	p.calls++
	if projectID != p.project || productID != p.product || kind != productcontract.EntityTypeProduct || len(targets) != 2 || targets[0].SiteID != "a" || targets[1].SiteID != "a" || targets[0].Lang != "zh-CN" || targets[1].Lang != "en-US" {
		return nil, context.Canceled
	}
	return []presentationcontract.PublicationCheck{
		{SiteID: "b", Lang: "zh-CN", State: "active", Path: "/foreign"},
		{SiteID: "a", Lang: "en-US", State: "guarded", Path: "/tea"},
	}, nil
}

func TestProductLaunchPublication(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid := uuid.NewString()
	support.SeedProjectRow(t, db, pid, "发布核验")
	fx := seedParityFixture(t, db, pid)
	project := listPageProjectStub{rows: []projectdto.ProjectResp{{ID: pid}}}
	svc := productservice.NewService(db, project, stubMasterDataChanges{}, nil)
	probe := &launchProbe{project: pid, product: fx.variantProduct}
	svc.Link(productservice.ProductLinkDeps{Presentations: probe})
	ctx := context.Background()
	sites := productcontract.ProductSites{Known: true, Sites: []projectcontract.SiteResp{
		{ProjectID: pid, ID: "a", Status: "active", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN", "en-US"}},
		{ProjectID: pid, ID: "b", Status: "disabled"},
		{ProjectID: pid, ID: "c", Status: "active", DefaultLang: "en-US"},
	}, Targets: map[string]bool{"a": true, "b": true}, TargetIDs: []string{"a", "b"}}
	got, err := svc.QueryLaunchPublication(ctx, pid, fx.variantProduct, sites)
	if err != nil || len(got.Rows) != 3 || got.Rows[0].State != "unknown" || got.Rows[1].Path != "/tea" || got.Rows[1].State != "guarded" || got.Rows[2].State != "inactive" || got.Rows[2].Path != "" {
		t.Fatalf("按站点和语言核对结果异常 %+v %v", got, err)
	}
	if _, err := svc.QueryLaunchPublication(ctx, uuid.NewString(), fx.variantProduct, sites); err == nil {
		t.Fatal("跨工程商品不得读取发布信息")
	}
	for scope, empty := range map[string]productcontract.ProductSites{"unknown": {}, "no_sites": {Known: true}, "untargeted": {Known: true, Sites: sites.Sites}} {
		got, err := svc.QueryLaunchPublication(ctx, pid, fx.variantProduct, empty)
		if err != nil || got.Scope != scope || len(got.Rows) != 0 {
			t.Fatalf("范围 %s，得到 %+v %v", scope, got, err)
		}
	}
	if probe.calls != 1 {
		t.Fatalf("预期仅查询一批，实际 %d 次", probe.calls)
	}
}
