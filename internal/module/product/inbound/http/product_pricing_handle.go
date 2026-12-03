package producthttp

import (
	"context"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	ProductPricingPageTemplate        = "admin/product/product_pricing.html"
	ProductPricingHistoryPageTemplate = "admin/product/product_pricing_history.html"
	pricingPreviewResultTemplate      = "admin/product/components/pricing_preview_result.html"
)

// ListPricingRuleTypes 读取定价规则类型。
func (h *ProductHandle) ListPricingRuleTypes(c *gin.Context) {
	response.SuccessWithMessage(c, productenums.MsgListSuccess, h.svc.ListPricingRuleTypes(c.Request.Context()))
}

// ListPricingRoundingOptions 读取定价取整选项。
func (h *ProductHandle) ListPricingRoundingOptions(c *gin.Context) {
	response.SuccessWithMessage(c, productenums.MsgListSuccess, h.svc.ListPricingRoundingOptions(c.Request.Context()))
}

// PreviewPricing 预览定价结果并交 Jet 片段。
func (h *ProductHandle) PreviewPricing(c *gin.Context) {
	productWrite.RunForm[productdto.PricingPreviewReq, *productdto.PricingPreviewResp](c,
		func(ctx context.Context, req *productdto.PricingPreviewReq) (*productdto.PricingPreviewResp, error) {
			return h.svc.PreviewPricing(ctx, req)
		},
		func(c *gin.Context, res *productdto.PricingPreviewResp) {
			pageview.RenderFragment(c, pricingPreviewResultTemplate, pageview.Objects(pageview.Object("Preview", res)))
		})
}

// ApplyPricing 应用定价规则。
func (h *ProductHandle) ApplyPricing(c *gin.Context) {
	// 与预览共用同一份表单契约：规则参数由 PricingRuleReq.BindForm 从字段派生。
	productWrite.RunForm[productdto.PricingApplyReq, *productdto.PricingApplyResp](c,
		func(ctx context.Context, req *productdto.PricingApplyReq) (*productdto.PricingApplyResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.ApplyPricing(ctx, req)
		},
		func(c *gin.Context, _ *productdto.PricingApplyResp) { pageview.Success(c) })
}

// BulkPricing 批量应用定价。
func (h *ProductHandle) BulkPricing(c *gin.Context) {
	productWrite.RunJSON[productdto.BulkPricingJSONReq, *productdto.BulkPricingResultResp](c,
		func(ctx context.Context, req *productdto.BulkPricingJSONReq) (*productdto.BulkPricingResultResp, error) {
			return h.svc.BulkApplyPricing(ctx, req.ServiceReq(builtin.OperatorName(c)))
		},
		func(c *gin.Context, _ *productdto.BulkPricingResultResp) { pageview.Success(c) })
}

// ListPriceAdjustments 读取价格调整记录。
func (h *ProductHandle) ListPriceAdjustments(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListPriceAdjustmentReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListPriceAdjustments(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

// GetPriceAdjustment 读取单条价格调整记录。
func (h *ProductHandle) GetPriceAdjustment(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetPriceAdjustmentReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.GetPriceAdjustment(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

// ProductPricingPage 渲染商品定价页。
func (h *ProductPageHandle) ProductPricingPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductProjectReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductPricingPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Rules", h.products.ListPricingRuleTypes(c.Request.Context())),
		pageview.Object("Roundings", h.products.ListPricingRoundingOptions(c.Request.Context())),
	))
}

// ProductPricingHistoryPage 渲染只读的调价留痕页：改价表单在 /admin/product-pricing。
func (h *ProductPageHandle) ProductPricingHistoryPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductProjectReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	var history []*productdto.PriceAdjustmentResp
	if scope.ProjectID != "" {
		history, err = h.products.ListPriceAdjustments(c.Request.Context(), &productdto.ListPriceAdjustmentReq{ProjectID: scope.ProjectID, Limit: 10, IncludeItems: true})
		if err != nil {
			pageview.FailScene(c, productErrScene, err)
			return
		}
	}
	pageview.RenderPage(c, ProductPricingHistoryPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("History", history),
	))
}
