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
	ProductCategoriesPageTemplate   = "admin/product/product_categories.html"
	ProductCategoryNewPageTemplate  = "admin/product/product_category_new.html"
	ProductCategoryEditPageTemplate = "admin/product/product_category_edit.html"
	ProductBrandsPageTemplate       = "admin/product/product_brands.html"
	ProductBrandNewPageTemplate     = "admin/product/product_brand_new.html"
	ProductBrandEditPageTemplate    = "admin/product/product_brand_edit.html"

	productCategoriesPath = "/admin/product-categories"
	productBrandsPath     = "/admin/product-brands"
)

// ProductCategoriesPage 渲染商品分类页。
func (h *ProductPageHandle) ProductCategoriesPage(c *gin.Context) {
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
	result, err := h.products.QueryCategories(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	categories, err := h.products.CategoryNodes(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductCategoriesPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Result", result), pageview.Object("Categories", categories)))
}

// ProductCategoryNewPage 渲染独立的分类新建页。
func (h *ProductPageHandle) ProductCategoryNewPage(c *gin.Context) {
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
	categories, err := h.products.CategoryNodes(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductCategoryNewPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Categories", categories),
		pageview.Object("CancelHref", productCategoriesPath+"?project="+scope.ProjectID),
	))
}

// ProductCategoryEditPage 渲染独立的分类编辑页：分类事实与父级候选都由 service 读取。
func (h *ProductPageHandle) ProductCategoryEditPage(c *gin.Context) {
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
	category, err := h.products.GetCategory(c.Request.Context(), &productdto.GetCategoryReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	categories, err := h.products.CategoryNodes(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductCategoryEditPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Category", category),
		pageview.Object("Categories", categories),
		pageview.Object("CancelHref", productCategoriesPath+"?project="+scope.ProjectID),
	))
}

func (h *ProductHandle) ProductCategoryParents(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	result, err := h.svc.SearchCategoryParents(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, result)
}

// ProductBrandsPage 渲染商品品牌页。
func (h *ProductPageHandle) ProductBrandsPage(c *gin.Context) {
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
	result, err := h.products.QueryBrands(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}

	pageview.RenderPage(c, ProductBrandsPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Result", result)))
}

// ProductBrandNewPage 渲染独立的品牌新建页。
func (h *ProductPageHandle) ProductBrandNewPage(c *gin.Context) {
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
	pageview.RenderPage(c, ProductBrandNewPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("CancelHref", productBrandsPath+"?project="+scope.ProjectID),
	))
}

// ProductBrandEditPage 渲染独立的品牌编辑页：品牌事实由 service 读取。
func (h *ProductPageHandle) ProductBrandEditPage(c *gin.Context) {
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
	brand, err := h.products.GetBrand(c.Request.Context(), &productdto.GetBrandReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductBrandEditPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope),
		pageview.Object("Brand", brand),
		pageview.Object("CancelHref", productBrandsPath+"?project="+scope.ProjectID),
	))
}

func (h *ProductHandle) CreateCategory(c *gin.Context) {
	runProductWriteJSON(c, func(ctx context.Context, req *productdto.CreateCategoryReq) (any, error) {
		return h.svc.CreateCategory(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) UpdateCategory(c *gin.Context) {
	runProductWriteJSON(c, func(ctx context.Context, req *productdto.UpdateCategoryReq) (any, error) {
		return h.svc.UpdateCategory(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) GetCategory(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetCategoryReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.GetCategory(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

func (h *ProductHandle) ListCategories(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListCategoryReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListCategories(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

func (h *ProductHandle) DeleteCategory(c *gin.Context) {
	runProductWriteErr(c, func(ctx context.Context, req *productdto.DeleteCategoryReq) error {
		return h.svc.DeleteCategory(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) BulkDeleteCategories(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[productdto.BulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	h.bulkDeleteResult(c, h.svc.BulkDeleteProductCategories, form)
}

func (h *ProductHandle) BulkDeleteBrands(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[productdto.BulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	h.bulkDeleteResult(c, h.svc.BulkDeleteProductBrands, form)
}

// bulkDeleteResult 是批量删除的公共出口：调用方已经完成请求绑定。
func (h *ProductHandle) bulkDeleteResult(c *gin.Context, del func(context.Context, *productdto.BulkDeleteReq) (*productdto.BulkResultResp, error), req *productdto.BulkDeleteReq) {
	if _, err := del(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *ProductHandle) CreateBrand(c *gin.Context) {
	runProductWrite(c, func(ctx context.Context, req *productdto.CreateBrandReq) (any, error) {
		return h.svc.CreateBrand(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) UpdateBrand(c *gin.Context) {
	runProductWrite(c, func(ctx context.Context, req *productdto.UpdateBrandReq) (any, error) {
		return h.svc.UpdateBrand(ctx, req)
	}, productWriteOK)
}

func (h *ProductHandle) GetBrand(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetBrandReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.GetBrand(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

func (h *ProductHandle) ListBrands(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListBrandReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.ListBrands(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "product", err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

func (h *ProductHandle) DeleteBrand(c *gin.Context) {
	runProductWriteErr(c, func(ctx context.Context, req *productdto.DeleteBrandReq) error {
		return h.svc.DeleteBrand(ctx, req)
	}, productWriteOK)
}
