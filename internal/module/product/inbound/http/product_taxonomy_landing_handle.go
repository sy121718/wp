package producthttp

import (
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// TaxonomyLandingPreview 实时预览分类/品牌/标签归档落地页（真前台编译结果）。
func (h *ProductHandle) TaxonomyLandingPreview(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.TaxonomyLandingQueryReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewTaxonomyLanding(c.Context(), h.templateDeps, h.sites, req)
	if err != nil {
		return nil, err
	}
	return web.Bytes("text/html; charset=utf-8", []byte(res.HTML)), nil
}

// TaxonomyLandingApplyTemplate 选择并应用分类/品牌/标签落地页模板。
func (h *ProductHandle) TaxonomyLandingApplyTemplate(c *web.Ctx) error {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return err
	}

	return productservice.ApplyTaxonomyLandingTemplate(c.Context(), h.templateDeps, h.sites, h.modePort, req)
}

// TaxonomyLandingPublish 构建并发布分类/品牌/标签静态落地页。
func (h *ProductHandle) TaxonomyLandingPublish(c *web.Ctx) error {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return err
	}

	return productservice.PublishTaxonomyLanding(c.Context(), h.templateDeps, h.sites, req)
}

// TaxonomyLandingVisualOpen 打开分类/品牌/标签的可视化画布工作台链接。
func (h *ProductHandle) TaxonomyLandingVisualOpen(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return nil, err
	}
	url, err := productservice.OpenTaxonomyLandingVisual(c.Context(), h.templateDeps, h.sites, req)
	if err != nil {
		return nil, err
	}
	return productdto.TaxonomyVisualResp{WorkbenchURL: url}, nil
}

// TaxonomyLandingReset 将自定义可视化落地页恢复为模板归档模式。
func (h *ProductHandle) TaxonomyLandingReset(c *web.Ctx) error {
	req, err := binding.Form[productdto.TaxonomyLandingActionReq](c)
	if err != nil {
		return err
	}

	return productservice.ResetTaxonomyLandingTemplate(c.Context(), h.templateDeps, h.sites, h.modePort, req)
}
