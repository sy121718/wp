package producthttp

import (
	"context"
	"strings"

	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const taxonomyVisualLinkTemplate = "admin/product/components/taxonomy_visual_link.html"

func (h *ProductHandle) taxonomyEditCategory(ctx context.Context, projectID, editID string) *productdto.CategoryResp {
	if editID == "" {
		return nil
	}
	row, err := h.svc.GetCategory(ctx, &productdto.GetCategoryReq{ID: editID, ProjectID: projectID})
	if err != nil {
		return nil
	}
	return row
}

func (h *ProductHandle) taxonomyEditBrand(ctx context.Context, projectID, editID string) *productdto.BrandResp {
	if editID == "" {
		return nil
	}
	row, err := h.svc.GetBrand(ctx, &productdto.GetBrandReq{ID: editID, ProjectID: projectID})
	if err != nil {
		return nil
	}
	return row
}

func (h *ProductHandle) taxonomyEditTag(ctx context.Context, projectID, editID string) *productdto.TagResp {
	if editID == "" {
		return nil
	}
	row, err := h.svc.GetTag(ctx, &productdto.GetTagReq{ID: editID, ProjectID: projectID})
	if err != nil {
		return nil
	}
	return row
}

func (h *ProductHandle) taxonomyEditAttribute(ctx context.Context, projectID, editID string) *productdto.AttributeResp {
	if editID == "" {
		return nil
	}
	row, err := h.svc.GetAttribute(ctx, &productdto.GetAttributeReq{ID: editID, ProjectID: projectID})
	if err != nil {
		return nil
	}
	return row
}

func (h *ProductHandle) taxonomyLandingView(ctx context.Context, projectID, kind, entityID, slug string) productdto.TaxonomyLandingResp {
	return productservice.QueryTaxonomyLanding(ctx, h.templateDeps, projectID, kind, entityID, slug)
}

func (h *ProductHandle) taxonomyLandingViewForSite(ctx context.Context, projectID, siteID, kind, entityID, slug string) productdto.TaxonomyLandingResp {
	return productservice.QueryTaxonomyLandingForSite(ctx, h.templateDeps, projectID, siteID, kind, entityID, slug)
}

// resolveTaxonomyLandingSite 校验 ?siteId= 归属；未传且工程仅有单一站点时自动选中该站点，多站工程交由页面显式选择。
func (h *ProductHandle) resolveTaxonomyLandingSite(ctx context.Context, projectID, rawSiteID string) ([]projectcontract.SiteResp, string) {
	list, selected := resolveTemplatePageSites(ctx, h.sites, projectID, rawSiteID)
	if selected == "" && strings.TrimSpace(rawSiteID) == "" && len(list) == 1 {
		selected = strings.TrimSpace(list[0].ID)
	}
	return list, selected
}

// TaxonomyLandingPreview 实时预览分类/品牌/标签归档落地页（真前台编译结果）。
func (h *ProductHandle) TaxonomyLandingPreview(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[productdto.TaxonomyLandingQueryReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewTaxonomyLanding(c.Request().Context(), h.templateDeps, req)
	if err != nil {
		return nil, err
	}
	return web.Bytes("text/html; charset=utf-8", []byte(res.HTML)), nil
}

// TaxonomyLandingApplyTemplate 选择并应用分类/品牌/标签落地页模板。
func (h *ProductHandle) TaxonomyLandingApplyTemplate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.ApplyTaxonomyLandingTemplate(c.Request().Context(), h.templateDeps, h.modePort, req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// TaxonomyLandingPublish 构建并发布分类/品牌/标签静态落地页。
func (h *ProductHandle) TaxonomyLandingPublish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.PublishTaxonomyLanding(c.Request().Context(), h.templateDeps, req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// TaxonomyLandingVisualOpen 打开分类/品牌/标签的可视化画布工作台链接。
func (h *ProductHandle) TaxonomyLandingVisualOpen(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return nil, err
	}
	url, err := productservice.OpenTaxonomyLandingVisual(c.Request().Context(), h.templateDeps, req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(taxonomyVisualLinkTemplate, productdto.TaxonomyVisualResp{WorkbenchURL: url}), nil
}

// TaxonomyLandingReset 将自定义可视化落地页恢复为模板归档模式。
func (h *ProductHandle) TaxonomyLandingReset(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.ResetTaxonomyLandingTemplate(c.Request().Context(), h.templateDeps, h.modePort, req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
