package producthttp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	ProductAttributesPageTemplate    = "admin/product/product_attributes.html"
	ProductAttributeNewPageTemplate  = "admin/product/product_attribute_new.html"
	ProductAttributeEditPageTemplate = "admin/product/product_attribute_edit.html"

	productAttributesPath = "/admin/product-attributes"
)

// ProductAttributesPage 渲染商品属性页。
func (h *ProductPageHandle) ProductAttributesPage(c *gin.Context) {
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
	result, err := h.products.QueryAttributes(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}

	pageview.RenderPage(c, ProductAttributesPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Result", result)))
}

// ProductAttributeNewPage 渲染独立的属性组新建页。
func (h *ProductPageHandle) ProductAttributeNewPage(c *gin.Context) {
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
	pageview.RenderPage(c, ProductAttributeNewPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("CancelHref", productAttributesPath+"?project="+scope.ProjectID),
	))
}

// ProductAttributeEditPage 渲染独立的属性组编辑页：属性组事实由 service 读取。
func (h *ProductPageHandle) ProductAttributeEditPage(c *gin.Context) {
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
	attr, err := h.products.GetAttribute(c.Request.Context(), &productdto.GetAttributeReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductAttributeEditPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Attribute", attr),
		pageview.Object("CancelHref", productAttributesPath+"?project="+scope.ProjectID),
	))
}

func (h *ProductHandle) CreateAttribute(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := bindJSONFact[productdto.CreateAttributeReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	if _, err := h.svc.CreateAttribute(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *ProductHandle) UpdateAttribute(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := bindJSONFact[productdto.UpdateAttributeReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	if _, err := h.svc.UpdateAttribute(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *ProductHandle) SetAttributeValues(c *gin.Context) {
	runProductWriteJSON(c, func(ctx context.Context, req *productdto.SetAttributeValuesReq) (any, error) {
		return h.svc.SetAttributeValues(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) GetAttribute(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetAttributeReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.GetAttribute(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

func (h *ProductHandle) ListAttributes(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListAttributeReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListAttributes(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

func (h *ProductHandle) DeleteAttribute(c *gin.Context) {
	runProductWriteErr(c, func(ctx context.Context, req *productdto.DeleteAttributeReq) error {
		return h.svc.DeleteAttribute(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) BulkDeleteAttributes(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[productdto.BulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	h.bulkDeleteResult(c, h.svc.BulkDeleteProductAttributes, form)
}
