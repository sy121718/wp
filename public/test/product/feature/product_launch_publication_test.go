package feature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/builder/commerceport"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
)

// 上架、投放和详情发布分别生效。向导给出的激活路径必须与同站点、同语言的
// 公开集合链接一致，并能在该站点独立的发布空间里读到商品正文。
func TestProductLaunchPublicationMatchesCatalog(t *testing.T) {
	f := newOutboxFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	const name = "上线核验商品"
	id := f.createProduct(t, name, "live-check")
	inst := f.publishCatalogProduct(t, id, "/products/live-check")

	other, err := projectservice.NewSiteService(f.db, nil).CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: f.projectID, Code: "second", Name: "第二站点", PrimaryDomain: "second.example.test",
		DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 同一商品也投放到第二站，但第二站没有发布过详情。
	targets := presentationservice.NewPublishTargetService(f.db)
	if _, err = targets.SetTarget(ctx, f.projectID, other.ID, productcontract.EntityTypeProduct, id, true, nil); err != nil {
		t.Fatal(err)
	}
	batch := []presentationcontract.PublicationTarget{
		{SiteID: f.siteID, Lang: "en-US"},
		{SiteID: other.ID, Lang: "zh-CN"},
		{SiteID: f.siteID, Lang: "fr-FR"},
		{SiteID: f.siteID, Lang: "zh-CN"},
	}
	checks, err := f.pres.CheckEntityPublications(ctx, f.projectID, productcontract.EntityTypeProduct, id, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != len(batch) {
		t.Fatalf("结果数量 %d，目标数量 %d", len(checks), len(batch))
	}
	for i, target := range batch {
		got := checks[i]
		if got.SiteID != target.SiteID || got.Lang != target.Lang {
			t.Fatalf("第 %d 项目标错位，目标 %+v，实际 %+v", i, target, got)
		}
		scope := commerceport.WithCatalogSite(core.WithBuildLang(core.WithBuildProjectID(ctx, f.projectID), target.Lang), target.SiteID)
		items, err := f.products.ResolveCollection(scope, productcontract.CollectionSourceProduct, nil)
		if err != nil {
			t.Fatal(err)
		}
		if target.SiteID == other.ID || target.Lang == "fr-FR" {
			if got.State != presentationcontract.PublicationMissing || got.Path != "" || len(items) != 0 {
				t.Fatalf("未发布的站点或语言出现商品，核验 %+v，集合 %v", got, items)
			}
			continue
		}

		_, path := instancePublication(t, f.db, inst.ID, target.Lang)
		if got.State != presentationcontract.PublicationActive || path == "" || got.Path != path {
			t.Fatalf("已发布详情路径 %q，核验结果 %+v", path, got)
		}
		if len(items) != 1 || items[0]["id"] != id || items[0]["url"] != seo.AbsoluteSiteURL(got.Path) {
			t.Fatalf("核验 %+v 与公开集合不一致，实际 %v", got, items)
		}
		root, err := publish.SpaceRoot(publish.ActiveRoot(), target.SiteID)
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(root, strings.TrimPrefix(got.Path, "/"), "index.html"))
		if err != nil || !strings.Contains(string(body), name) {
			t.Fatalf("核验 %+v 未找到对应商品内容，读取错误 %v", got, err)
		}
	}
}
