package producthttp

import (
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/response"
	"go_wp/pkg/seo/scoring"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

const productSEOPanelTemplate = "admin/product/components/product_seo_panel.html"

func (h *ProductPageHandle) seoTitleSources() productservice.SeoTitleExtraSources {
	return productservice.SeoTitleExtraSources{Pages: h.seoPages, ContentsConfigured: h.seoContents != nil}
}

// SeoScore 返回商品评分事实的 Jet HTML，不保存编辑内容。
func (h *ProductPageHandle) SeoScore(c *gin.Context) {
	req, ok := productWrite.BindForm[productdto.ScorePanelReq](c)
	if !ok {
		return
	}
	res, err := productservice.SeoScore(c.Request.Context(), h.products, h.instances, h.seoTitleSources(), scoring.KindProduct, req, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderFragment(c, productSEOPanelTemplate, res)
}

// CategorySeoScore 返回分类评分事实的 Jet HTML。
func (h *ProductPageHandle) CategorySeoScore(c *gin.Context) {
	req, ok := productWrite.BindForm[productdto.ScorePanelReq](c)
	if !ok {
		return
	}
	res, err := productservice.SeoScore(c.Request.Context(), h.products, h.instances, h.seoTitleSources(), scoring.KindCategory, req, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderFragment(c, productSEOPanelTemplate, res)
}

// BrandSeoScore 返回品牌评分事实的 Jet HTML。
func (h *ProductPageHandle) BrandSeoScore(c *gin.Context) {
	req, ok := productWrite.BindForm[productdto.ScorePanelReq](c)
	if !ok {
		return
	}
	res, err := productservice.SeoScore(c.Request.Context(), h.products, h.instances, h.seoTitleSources(), scoring.KindBrand, req, response.RequestLanguage(c))
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderFragment(c, productSEOPanelTemplate, res)
}
