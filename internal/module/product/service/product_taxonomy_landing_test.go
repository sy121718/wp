package productservice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
)

type fakeTaxTemplates struct {
	contenttemplatecontract.ContentTemplateService
	listRows   []*contenttemplatecontract.TemplateResp
	resolvedID string
	resolveErr error
	created    []*contenttemplatecontract.CreateReq
	activated  []string
}

func (f *fakeTaxTemplates) List(_ context.Context, _ *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	return f.listRows, nil
}

func (f *fakeTaxTemplates) ResolveTemplateByRoleScoped(_ context.Context, _, _, _ string) (*contenttemplatecontract.ResolvedTemplate, error) {
	if f.resolveErr != nil {
		return nil, f.resolveErr
	}
	return &contenttemplatecontract.ResolvedTemplate{TemplateID: f.resolvedID}, nil
}

func (f *fakeTaxTemplates) Create(_ context.Context, req *contenttemplatecontract.CreateReq) (*contenttemplatecontract.TemplateResp, error) {
	f.created = append(f.created, req)
	return &contenttemplatecontract.TemplateResp{ID: "tpl-tax-new"}, nil
}

func (f *fakeTaxTemplates) Activate(_ context.Context, req *contenttemplatedto.ActivateReq) (*contenttemplatecontract.TemplateResp, error) {
	f.activated = append(f.activated, req.ID)
	return &contenttemplatecontract.TemplateResp{ID: req.ID}, nil
}

type fakeTaxInstances struct {
	presentationcontract.DetailTemplateModePort
	byEntity    *presentationcontract.InstanceResp
	previewResp *presentationcontract.PreviewInstanceResp
	ensured     []*presentationcontract.EnsureArchiveReq
	rebuilt     []*presentationcontract.RebuildReq
	reapplied   []*presentationcontract.ReapplyPresetReq
}

func (f *fakeTaxInstances) GetByEntity(_ context.Context, _ *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	return f.byEntity, nil
}

func (f *fakeTaxInstances) EnsureArchiveInstance(_ context.Context, req *presentationcontract.EnsureArchiveReq) (*presentationdto.EnsureArchiveResp, error) {
	f.ensured = append(f.ensured, req)
	f.byEntity = &presentationcontract.InstanceResp{
		ID:         "inst-tax-1",
		ProjectID:  req.ProjectID,
		EntityType: req.EntityType,
		EntityID:   req.EntityID,
		URLPath:    "/" + req.EntityType + "/" + req.Slug,
	}
	return &presentationdto.EnsureArchiveResp{InstanceID: "inst-tax-1", Created: true}, nil
}

func (f *fakeTaxInstances) PreviewInstance(_ context.Context, _ *presentationcontract.PreviewInstanceReq) (*presentationcontract.PreviewInstanceResp, error) {
	return f.previewResp, nil
}

func (f *fakeTaxInstances) CreateInstance(_ context.Context, req *presentationcontract.CreateInstanceReq) (*presentationcontract.InstanceResp, error) {
	return &presentationcontract.InstanceResp{ID: "inst-created", ProjectID: req.ProjectID}, nil
}

func (f *fakeTaxInstances) Rebuild(_ context.Context, req *presentationcontract.RebuildReq) (*presentationcontract.InstanceResp, error) {
	f.rebuilt = append(f.rebuilt, req)
	return &presentationcontract.InstanceResp{ID: "inst-rebuilt", ProjectID: req.ProjectID}, nil
}

func (f *fakeTaxInstances) UpdateURL(_ context.Context, _ *presentationcontract.UpdateURLReq) (*presentationcontract.InstanceResp, error) {
	return &presentationcontract.InstanceResp{}, nil
}

func (f *fakeTaxInstances) ReapplyPreset(_ context.Context, req *presentationcontract.ReapplyPresetReq) (*presentationcontract.InstanceResp, error) {
	f.reapplied = append(f.reapplied, req)
	return &presentationcontract.InstanceResp{ID: req.InstanceID, ProjectID: req.ProjectID}, nil
}

type fakeTaxProducts struct {
	productservice.ProductReadPort
}

func (p *fakeTaxProducts) GetCategory(_ context.Context, req *productdto.GetCategoryReq) (*productdto.CategoryResp, error) {
	return &productdto.CategoryResp{ID: req.ID, Slug: "shoes"}, nil
}

func (p *fakeTaxProducts) GetBrand(_ context.Context, req *productdto.GetBrandReq) (*productdto.BrandResp, error) {
	return &productdto.BrandResp{ID: req.ID, Slug: "acme"}, nil
}

func (p *fakeTaxProducts) GetTag(_ context.Context, req *productdto.GetTagReq) (*productdto.TagResp, error) {
	return &productdto.TagResp{ID: req.ID, Slug: "hot"}, nil
}

func TestTaxonomyLandingWorkflow(t *testing.T) {
	ctx := context.Background()
	tpls := &fakeTaxTemplates{
		resolvedID: "tpl-arch-def",
		listRows: []*contenttemplatecontract.TemplateResp{
			{ID: "tpl-arch-def", Name: "默认商品归档"},
			{ID: "tpl-arch-alt", Name: "精品画报归档"},
		},
	}
	insts := &fakeTaxInstances{
		byEntity: &presentationcontract.InstanceResp{
			ID:           "inst-brand-1",
			ProjectID:    "p1",
			EntityType:   productcontract.EntityTypeBrand,
			EntityID:     "b1",
			TemplateID:   "tpl-arch-def",
			RenderMode:   presentationdto.RenderModeDocument,
			URLPath:      "/product_brand/acme",
			Publications: []presentationdto.InstancePublicationResp{{ActivePath: "/product_brand/acme"}},
		},
		previewResp: &presentationcontract.PreviewInstanceResp{HTML: "<html>preview</html>"},
	}
	deps := productservice.DetailTemplateDeps{
		Templates: tpls,
		Instances: insts,
		Products:  &fakeTaxProducts{},
	}

	view := productservice.QueryTaxonomyLanding(ctx, deps, "p1", "brand", "b1", "acme")
	if !view.Available || !view.HasCustomLanding || !view.Published || view.DefaultTemplateID != "tpl-arch-def" || len(view.Templates) != 2 {
		t.Fatalf("QueryTaxonomyLanding 视图字段异常: %+v", view)
	}

	prev, err := productservice.PreviewTaxonomyLanding(ctx, deps, &productdto.TaxonomyLandingQueryReq{
		ProjectID: "p1", SiteID: "s1", Kind: "brand", ID: "b1",
	})
	if err != nil || prev == nil || prev.HTML != "<html>preview</html>" {
		t.Fatalf("PreviewTaxonomyLanding 失败: prev=%+v err=%v", prev, err)
	}

	if err := productservice.ApplyTaxonomyLandingTemplate(ctx, deps, insts, &productdto.TaxonomyLandingActionReq{
		ProjectID: "p1", SiteID: "s1", Kind: "brand", ID: "b1", TemplateID: "tpl-arch-alt",
	}); err != nil {
		t.Fatalf("ApplyTaxonomyLandingTemplate 失败: %v", err)
	}
	if len(insts.reapplied) != 1 || insts.reapplied[0].TemplateID != "tpl-arch-alt" {
		t.Fatalf("应用模板未转发 TemplateID: %+v", insts.reapplied)
	}

	if err := productservice.PublishTaxonomyLanding(ctx, deps, &productdto.TaxonomyLandingActionReq{
		ProjectID: "p1", SiteID: "s1", Kind: "brand", ID: "b1",
	}); err != nil {
		t.Fatalf("PublishTaxonomyLanding 失败: %v", err)
	}
	if len(insts.rebuilt) != 1 || insts.rebuilt[0].EntityID != "b1" {
		t.Fatalf("发布未触发 Rebuild: %+v", insts.rebuilt)
	}

	wbURL, err := productservice.OpenTaxonomyLandingVisual(ctx, deps, &productdto.TaxonomyLandingActionReq{
		ProjectID: "p1", SiteID: "s1", Kind: "brand", ID: "b1",
	})
	if err != nil || wbURL == "" {
		t.Fatalf("OpenTaxonomyLandingVisual 失败: url=%q err=%v", wbURL, err)
	}

	if err := productservice.ResetTaxonomyLandingTemplate(ctx, deps, insts, &productdto.TaxonomyLandingActionReq{
		ProjectID: "p1", SiteID: "s1", Kind: "brand", ID: "b1",
	}); err != nil {
		t.Fatalf("ResetTaxonomyLandingTemplate 失败: %v", err)
	}
	if len(insts.reapplied) != 2 || insts.reapplied[1].TemplateID != "" {
		t.Fatalf("重置模板模式未清 TemplateID: %+v", insts.reapplied)
	}
}

func TestTaxonomyLandingAutoEnsuresTagArchiveInstance(t *testing.T) {
	ctx := context.Background()
	tpls := &fakeTaxTemplates{resolveErr: errors.New("not found")}
	insts := &fakeTaxInstances{byEntity: nil}
	deps := productservice.DetailTemplateDeps{
		Templates: tpls,
		Instances: insts,
		Products:  &fakeTaxProducts{},
	}

	wbURL, err := productservice.OpenTaxonomyLandingVisual(ctx, deps, &productdto.TaxonomyLandingActionReq{
		ProjectID: "p1", SiteID: "s1", Kind: "tag", ID: "t1",
	})
	if err != nil {
		t.Fatalf("OpenTaxonomyLandingVisual 自动创建标签归档实例失败: %v", err)
	}
	if len(tpls.created) != 1 || tpls.created[0].EntityType != productcontract.EntityTypeTag || tpls.created[0].TemplateRole != contenttemplatecontract.TemplateRoleArchive {
		t.Fatalf("未自动创建标签默认归档模板: %+v", tpls.created)
	}
	if len(tpls.activated) != 1 || tpls.activated[0] != "tpl-tax-new" {
		t.Fatalf("未激活自动创建的模板: %+v", tpls.activated)
	}
	if len(insts.ensured) != 1 || insts.ensured[0].Slug != "hot" || insts.ensured[0].SiteID != "s1" {
		t.Fatalf("未按 slug=hot, siteId=s1 创建归档实例: %+v", insts.ensured)
	}
	if !strings.Contains(wbURL, "/workbench?") || !strings.Contains(wbURL, "entityType=product_tag") {
		t.Fatalf("返回工作台 URL 异常: %q", wbURL)
	}
}

type templateSiteFixture struct {
	projectcontract.SiteReader
	list []projectcontract.SiteResp
	err  error
}

func (f templateSiteFixture) ListSites(_ context.Context, id string) ([]projectcontract.SiteResp, error) {
	if id != "pr1" {
		return nil, errors.New("工程不匹配")
	}
	return f.list, f.err
}
func TestTemplateSites(t *testing.T) {
	sites := []projectcontract.SiteResp{{ID: "s1"}, {ID: "s2"}}
	for _, tc := range []struct {
		n        int
		explicit string
		single   bool
		want     string
	}{
		{1, "", true, "s1"}, {1, "", false, ""}, {2, "", true, ""}, {2, " s2 ", true, "s2"}, {1, "s2", true, ""}, {0, "s2", false, ""},
	} {
		list, id, err := productservice.TemplateSites(context.Background(), templateSiteFixture{list: sites[:tc.n]}, "pr1", tc.explicit, tc.single)
		if err != nil || id != tc.want || len(list) != tc.n {
			t.Errorf("%+v 返回 %v %s %v", tc, list, id, err)
		}
	}
	expected := errors.New("读取失败")
	if _, _, err := productservice.TemplateSites(context.Background(), templateSiteFixture{err: expected}, "pr1", "", true); !errors.Is(err, expected) {
		t.Fatal(err)
	}
}
