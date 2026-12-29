package feature

import (
	"errors"
	"strings"
	"testing"

	fxservice "go_wp/internal/module/fx/service"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
)

func TestImportCatalogDraftsAreAtomicAndSiteScoped(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	sites := projectservice.NewSiteService(f.db, nil)
	createSite := func(project, code string) string {
		t.Helper()
		site, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{
			ProjectID: project, Code: code, Name: code, PrimaryDomain: code + ".example.test",
			DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return site.ID
	}
	foreign, err := projectservice.NewService(f.db).Create(ctx, &projectdto.CreateReq{Name: "其他工程"})
	if err != nil {
		t.Fatal(err)
	}
	site := createSite(f.projectID, "shop")
	second := createSite(f.projectID, "second")
	foreignSite := createSite(foreign.ID, "foreign")
	targets := presentationservice.NewPublishTargetService(f.db)
	deps := productservice.ProductLinkDeps{Targets: targets, FX: fxservice.NewService(fxservice.Deps{DB: f.db})}
	f.svc.Link(deps)
	if err := f.svc.SaveProductSettings(ctx, f.projectID, &productdto.ProductSettingsResp{DefaultProductStatus: "published"}, "", "测试"); err != nil {
		t.Fatal(err)
	}
	if f.svc.DefaultProductStatus(ctx, f.projectID) != productenums.StatusPublished {
		t.Fatal("未启用新建商品默认上架设置")
	}
	prod := func(slug string) productdto.CatalogProductReq {
		p := productdto.CatalogProductReq{
			Name: "石纹杯", SKU: slug, Slug: slug, Unit: "只", ProductType: "variable",
			Images: []string{"/storage/img/cup.jpg"}, ImageAlts: []string{"石纹杯"}, DefaultImage: "/storage/img/cup.jpg",
			DefaultPrice: json.RawMessage("19.99"), AttributeKeys: []string{"color", "size"},
		}
		p.Description.HTML = "<p>杯沿收口。</p>"
		for _, color := range []string{"blue", "white"} {
			for _, size := range []string{"s", "l"} {
				p.Variants = append(p.Variants, productdto.CatalogVariantReq{
					SKUCode: slug + "-" + color + "-" + size, Price: json.RawMessage("19.99"), Enabled: true,
					OptionValues: map[string]string{"color": color, "size": size},
				})
			}
		}
		return p
	}
	req := &productdto.ImportCatalogReq{
		ProjectID: f.projectID, SiteID: foreignSite, Currency: "CNY",
		Attributes: []productdto.CatalogAttributeReq{
			{Key: "color", Name: "颜色", IsVariation: true, Values: []productdto.CatalogValueReq{{Key: "blue", Enabled: true, Label: "青"}, {Key: "white", Enabled: true, Label: "白"}}},
			{Key: "size", Name: "尺寸", IsVariation: true, Values: []productdto.CatalogValueReq{{Key: "s", Enabled: true, Label: "小"}, {Key: "l", Enabled: true, Label: "大"}}},
		},
		Products: []productdto.CatalogProductReq{prod("cup-a"), prod("cup-b")},
	}
	reject := func(reason string) {
		t.Helper()
		if _, err := f.svc.ImportCatalog(ctx, sites, req); err == nil {
			t.Fatal(reason)
		}
	}
	reject("允许在其他工程下投放")
	req.SiteID = site
	req.Currency = "USD"
	reject("未拒绝币种不匹配")
	req.Currency = "CNY"
	last := &req.Products[1].Variants[3]
	last.Price = json.RawMessage("19.999")
	reject("未拒绝精度错误的价格")
	last.Price = json.RawMessage("23.45")
	last.OptionValues["size"] = "s"
	reject("未拒绝重复规格")
	last.OptionValues["size"] = "l"
	injected := errors.New("审计失败")
	audit := f.changes
	f.rewireProductChanges(t, &failingChangesPort{err: injected})
	f.svc.Link(deps)
	if _, err := f.svc.ImportCatalog(ctx, sites, req); !errors.Is(err, injected) {
		t.Fatalf("未触发事务末端的审计故障，%v", err)
	}
	f.rewireProductChanges(t, audit)
	f.svc.Link(deps)
	result, err := f.svc.ImportCatalog(ctx, sites, req)
	if err != nil || result.Created != len(req.Products) || len(result.Products) != len(req.Products) {
		t.Fatalf("故障后同批重试失败，%+v %v", result, err)
	}
	reject("重复导入未被拒绝")
	for i, ref := range result.Products {
		p, err := f.svc.Get(ctx, &productdto.GetReq{ID: ref.ID, ProjectID: f.projectID})
		if err != nil {
			t.Fatal(err)
		}
		if p.Status != productenums.StatusDraft || p.SKUCode != req.Products[i].SKU || p.Slug != ref.Slug ||
			len(p.Variants) != 4 || len(p.Attributes) != 2 || !strings.Contains(string(p.Description), "杯沿收口") || len(p.Images) != 1 {
			t.Fatalf("商品未按草稿原样落库，%+v", p)
		}
		for n, v := range p.Variants {
			wanted := req.Products[i].Variants[n]
			wantPrice := 19.99
			if i == 1 && n == 3 {
				wantPrice = 23.45
			}
			if v.Price != wantPrice || v.SKUCode != wanted.SKUCode || !v.Enabled || v.StockTotal != 0 || !strings.Contains(string(v.OptionValues), wanted.OptionValues["color"]) {
				t.Fatalf("变体绑定错误，%+v", v)
			}
		}
		assigned, err := targets.ListTargetSiteIDsByEntity(ctx, f.projectID, productcontract.EntityTypeProduct, p.ID)
		if err != nil || len(assigned) != 1 || assigned[0] != site {
			t.Fatalf("实际投放范围错误，%v %v", assigned, err)
		}
	}

	// 普通经营草稿即使投放了当前站点，也不随主题带走。
	ordinary, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "内部经营资料", Slug: "private", ProductType: "variable",
		TargetSitesPresent: "1", TargetSiteIDs: []string{site}, Metadata: json.RawMessage(`{"margin":"secret"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	status := productenums.StatusDraft
	if _, err := f.svc.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: ordinary.ID, Status: &status}); err != nil {
		t.Fatal(err)
	}
	export := func(siteID string) (*productdto.ExportCatalogResp, error) {
		return f.svc.ExportCatalog(ctx, sites, &productdto.ExportCatalogReq{ProjectID: f.projectID, SiteID: siteID})
	}
	if _, err := export(foreignSite); err == nil {
		t.Fatal("允许导出其他工程的站点")
	}
	if empty, err := export(second); err != nil || len(empty.Products) != 0 || len(empty.Attributes) != 0 {
		t.Fatalf("未投放的站点泄露了示例商品，%+v %v", empty, err)
	}
	out, err := export(site)
	if err != nil || len(out.Products) != 2 || len(out.Attributes) != 2 || out.Currency != "CNY" {
		t.Fatalf("导出示例错误，%+v %v", out, err)
	}
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{ordinary.ID, "内部经营资料", "secret", "metadata", "stock", "costPrice", "skuLines", `"id":`, result.Products[0].ID, f.projectID, site} {
		if strings.Contains(string(data), private) {
			t.Fatalf("商品导出泄露 %q", private)
		}
	}
	var transfer productdto.ImportCatalogReq
	if err := json.Unmarshal(data, &transfer); err != nil {
		t.Fatal(err)
	}
	transfer.ProjectID, transfer.SiteID = foreign.ID, foreignSite
	restored, err := f.svc.ImportCatalog(ctx, sites, &transfer)
	if err != nil || restored.Created != len(req.Products) {
		t.Fatalf("跨工程重导失败，%+v %v", restored, err)
	}
	copied, err := f.svc.Get(ctx, &productdto.GetReq{ProjectID: foreign.ID, ID: restored.Products[1].ID})
	if err != nil || copied.Status != productenums.StatusDraft || copied.ID == result.Products[1].ID || len(copied.Variants) != 4 || copied.Variants[3].Price != 23.45 || copied.Variants[3].SKUCode != last.SKUCode {
		t.Fatalf("重导后商品或规格发生变化，%+v %v", copied, err)
	}
}
