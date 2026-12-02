package producthttp

import (
	"context"

	"github.com/gin-gonic/gin"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

func (h *ProductHandle) CreateTag(c *gin.Context) {
	productWrite.RunJSON[productdto.CreateTagReq, *productdto.TagResp](c,
		func(ctx context.Context, req *productdto.CreateTagReq) (*productdto.TagResp, error) {
			return h.svc.CreateTag(ctx, req)
		},
		func(c *gin.Context, _ *productdto.TagResp) { pageview.Success(c) })
}

func (h *ProductHandle) UpdateTag(c *gin.Context) {
	productWrite.RunJSON[productdto.UpdateTagReq, *productdto.TagResp](c,
		func(ctx context.Context, req *productdto.UpdateTagReq) (*productdto.TagResp, error) {
			return h.svc.UpdateTag(ctx, req)
		},
		func(c *gin.Context, _ *productdto.TagResp) { pageview.Success(c) })
}

func (h *ProductHandle) GetTag(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetTagReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.GetTag(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

func (h *ProductHandle) ListTags(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListTagReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListTags(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

func (h *ProductHandle) ListTagProducts(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListTagProductsReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListTagProducts(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

func (h *ProductHandle) ListTagRuleTypes(c *gin.Context) {
	response.SuccessWithMessage(c, productenums.MsgListSuccess, h.svc.ListTagRuleTypes(c.Request.Context()))
}

func (h *ProductHandle) DeleteTag(c *gin.Context) {
	productWrite.RunFormErr[productdto.DeleteTagReq](c,
		func(ctx context.Context, req *productdto.DeleteTagReq) error {
			return h.svc.DeleteTag(ctx, req)
		}, pageview.Success)
}

func (h *ProductHandle) RecalcTags(c *gin.Context) {
	productWrite.RunForm[productdto.RecalcTagsReq, *productdto.RecalcTagsResp](c,
		func(ctx context.Context, req *productdto.RecalcTagsReq) (*productdto.RecalcTagsResp, error) {
			return h.svc.RecalcTags(ctx, req)
		},
		func(c *gin.Context, _ *productdto.RecalcTagsResp) { pageview.Success(c) })
}

func (h *ProductHandle) BulkDeleteTags(c *gin.Context) {
	form, ok := productWrite.BindForm[productdto.BulkDeleteReq](c)
	if !ok {
		return
	}
	h.bulkDeleteResult(c, h.svc.BulkDeleteProductTags, form)
}

const (
	ProductTagsPageTemplate    = "admin/product/product_tags.html"
	ProductTagNewPageTemplate  = "admin/product/product_tag_new.html"
	ProductTagEditPageTemplate = "admin/product/product_tag_edit.html"

	productTagsPath = "/admin/product-tags"
)

// ProductTagsPage 渲染商品标签页。
func (h *ProductPageHandle) ProductTagsPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	req.ProjectID = scope.ProjectID
	result, err := h.products.QueryTags(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	rules := h.products.ListTagRuleTypes(c.Request.Context())
	pageview.RenderPage(c, ProductTagsPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Result", result), pageview.Object("RuleTypes", rules)))
}

// ProductTagNewPage 渲染独立的标签新建页。
func (h *ProductPageHandle) ProductTagNewPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductTagNewPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("RuleTypes", h.products.ListTagRuleTypes(c.Request.Context())),
		pageview.Object("CancelHref", productTagsPath+"?project="+scope.ProjectID),
	))
}

// ProductTagEditPage 渲染独立的标签编辑页：标签事实由 service 读取。
func (h *ProductPageHandle) ProductTagEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	tag, err := h.products.GetTag(c.Request.Context(), &productdto.GetTagReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductTagEditPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Tag", tag),
		pageview.Object("RuleTypes", h.products.ListTagRuleTypes(c.Request.Context())),
		pageview.Object("CancelHref", productTagsPath+"?project="+scope.ProjectID),
	))
}
