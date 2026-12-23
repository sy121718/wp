package producthttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const pricingPreviewResultTemplate = "admin/product/components/pricing_preview_result.html"

// ---- 分类 ----

// ProductCategoryParents 读取分类父级候选。
func (h *ProductHandle) ProductCategoryParents(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	result, err := h.svc.SearchCategoryParents(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, result), nil
}

// CreateCategory 新建商品分类。
func (h *ProductHandle) CreateCategory(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.CreateCategoryReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateCategory(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateCategory 更新商品分类。
func (h *ProductHandle) UpdateCategory(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.UpdateCategoryReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateCategory(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// GetCategory 读取单个分类事实。
func (h *ProductHandle) GetCategory(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetCategoryReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetCategory(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// ListCategories 读取分类列表事实。
func (h *ProductHandle) ListCategories(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListCategoryReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListCategories(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// DeleteCategory 删除单个分类。
func (h *ProductHandle) DeleteCategory(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteCategoryReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteCategory(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkDeleteCategories 批量删除分类（整批原子）。
func (h *ProductHandle) BulkDeleteCategories(c *web.Ctx) (web.Result, error) {
	return h.bulkDelete(c, h.svc.BulkDeleteProductCategories)
}

// ---- 品牌 ----

// CreateBrand 新建商品品牌。
func (h *ProductHandle) CreateBrand(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.CreateBrandReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateBrand(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateBrand 更新商品品牌。
func (h *ProductHandle) UpdateBrand(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.UpdateBrandReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateBrand(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// GetBrand 读取单个品牌事实。
func (h *ProductHandle) GetBrand(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetBrandReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetBrand(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// ListBrands 读取品牌列表事实。
func (h *ProductHandle) ListBrands(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListBrandReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListBrands(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// DeleteBrand 删除单个品牌。
func (h *ProductHandle) DeleteBrand(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteBrandReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteBrand(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkDeleteBrands 批量删除品牌（整批原子）。
func (h *ProductHandle) BulkDeleteBrands(c *web.Ctx) (web.Result, error) {
	return h.bulkDelete(c, h.svc.BulkDeleteProductBrands)
}

// ---- 属性 ----

// CreateAttribute 新建属性组。
func (h *ProductHandle) CreateAttribute(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.CreateAttributeReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateAttribute(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateAttribute 更新属性组。
func (h *ProductHandle) UpdateAttribute(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.UpdateAttributeReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateAttribute(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// SetAttributeValues 整体替换属性值集合。
func (h *ProductHandle) SetAttributeValues(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.SetAttributeValuesReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SetAttributeValues(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// GetAttribute 读取单个属性组事实。
func (h *ProductHandle) GetAttribute(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetAttributeReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetAttribute(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// ListAttributes 读取属性组列表事实。
func (h *ProductHandle) ListAttributes(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListAttributeReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListAttributes(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// DeleteAttribute 删除单个属性组。
func (h *ProductHandle) DeleteAttribute(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteAttributeReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteAttribute(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkDeleteAttributes 批量删除属性组（整批原子）。
func (h *ProductHandle) BulkDeleteAttributes(c *web.Ctx) (web.Result, error) {
	return h.bulkDelete(c, h.svc.BulkDeleteProductAttributes)
}

// ---- 标签 ----

// CreateTag 新建商品标签。
func (h *ProductHandle) CreateTag(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.CreateTagReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateTag(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateTag 更新商品标签。
func (h *ProductHandle) UpdateTag(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.UpdateTagReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateTag(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// GetTag 读取单个标签事实。
func (h *ProductHandle) GetTag(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetTagReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetTag(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// ListTags 读取标签列表事实。
func (h *ProductHandle) ListTags(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListTagReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListTags(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// ListTagProducts 读取标签命中的商品。
func (h *ProductHandle) ListTagProducts(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListTagProductsReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListTagProducts(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// ListTagRuleTypes 读取标签规则类型。
func (h *ProductHandle) ListTagRuleTypes(c *web.Ctx) (web.Result, error) {
	return web.OKMsg(productenums.MsgListSuccess, h.svc.ListTagRuleTypes(c.Request().Context())), nil
}

// DeleteTag 删除单个标签。
func (h *ProductHandle) DeleteTag(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteTagReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteTag(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// RecalcTags 重算标签命中。
func (h *ProductHandle) RecalcTags(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.RecalcTagsReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.RecalcTags(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkDeleteTags 批量删除标签（整批原子）。
func (h *ProductHandle) BulkDeleteTags(c *web.Ctx) (web.Result, error) {
	return h.bulkDelete(c, h.svc.BulkDeleteProductTags)
}

// ---- 定价 ----

// ListPricingRuleTypes 读取定价规则类型。
func (h *ProductHandle) ListPricingRuleTypes(c *web.Ctx) (web.Result, error) {
	return web.OKMsg(productenums.MsgListSuccess, h.svc.ListPricingRuleTypes(c.Request().Context())), nil
}

// ListPricingRoundingOptions 读取定价取整选项。
func (h *ProductHandle) ListPricingRoundingOptions(c *web.Ctx) (web.Result, error) {
	return web.OKMsg(productenums.MsgListSuccess, h.svc.ListPricingRoundingOptions(c.Request().Context())), nil
}

// PreviewPricing 预览定价结果并交 Jet 片段。
func (h *ProductHandle) PreviewPricing(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.PricingPreviewReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.PreviewPricing(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(pricingPreviewResultTemplate, web.Data{"Preview": res}), nil
}

// ApplyPricing 应用定价规则。
func (h *ProductHandle) ApplyPricing(c *web.Ctx) (web.Result, error) {
	// 与预览共用同一份表单契约：规则参数由 PricingRuleReq.BindForm 从字段派生。
	req, err := binding.Form[productdto.PricingApplyReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.ApplyPricing(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkPricing 批量应用定价。
func (h *ProductHandle) BulkPricing(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.BulkPricingJSONReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.BulkApplyPricing(c.Request().Context(), req.ServiceReq(builtin.OperatorName(c))); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ListPriceAdjustments 读取价格调整记录。
func (h *ProductHandle) ListPriceAdjustments(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListPriceAdjustmentReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListPriceAdjustments(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// GetPriceAdjustment 读取单条价格调整记录。
func (h *ProductHandle) GetPriceAdjustment(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetPriceAdjustmentReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetPriceAdjustment(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// bulkDelete 是四类批量删除的唯一出口：绑定一次、原子删除一次、成功事实一次。
func (h *ProductHandle) bulkDelete(c *web.Ctx, del func(context.Context, *productdto.BulkDeleteReq) (*productdto.BulkResultResp, error)) (web.Result, error) {
	req, err := binding.Form[productdto.BulkDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := del(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

const (
	ProductCategoriesPageTemplate   = "admin/product/product_categories.html"
	ProductCategoryNewPageTemplate  = "admin/product/product_category_new.html"
	ProductCategoryEditPageTemplate = "admin/product/product_category_edit.html"
	ProductBrandsPageTemplate       = "admin/product/product_brands.html"
	ProductBrandNewPageTemplate     = "admin/product/product_brand_new.html"
	ProductBrandEditPageTemplate    = "admin/product/product_brand_edit.html"

	ProductAttributesPageTemplate   = "admin/product/product_attributes.html"
	ProductAttributeNewPageTemplate = "admin/product/product_attribute_new.html"
	ProductCategoryFormDrawer       = "admin/product/drawers/product_category_form.html"
	ProductBrandFormDrawer          = "admin/product/drawers/product_brand_form.html"
	ProductTagFormDrawer            = "admin/product/drawers/product_tag_form.html"
	// ProductAttributeFormDrawerTemplate 是属性组新增/编辑抽屉（列表页入口），与完整编辑页并存。
	ProductAttributeFormDrawerTemplate = "admin/product/drawers/product_attribute_form.html"
	ProductAttributeEditPageTemplate   = "admin/product/product_attribute_edit.html"

	ProductTagsPageTemplate    = "admin/product/product_tags.html"
	ProductTagNewPageTemplate  = "admin/product/product_tag_new.html"
	ProductTagEditPageTemplate = "admin/product/product_tag_edit.html"

	ProductPricingPageTemplate        = "admin/product/product_pricing.html"
	ProductPricingHistoryPageTemplate = "admin/product/product_pricing_history.html"
)

// ---- 分类页面 ----

// ProductCategoriesPage 渲染商品分类页。
func (h *ProductHandle) ProductCategoriesPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.svc.QueryCategories(ctx, req)
	if err != nil {
		return nil, err
	}
	categories, err := h.svc.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.View(ProductCategoriesPageTemplate, web.Data{
		"Scope": scope, "Query": req,
		"Result": result, "Categories": categories,
		"EditItem": h.taxonomyEditCategory(ctx, scope.ProjectID, req.EditID)}), nil
}

// ProductCategoryNewPage 渲染独立的分类新建页。
func (h *ProductHandle) ProductCategoryNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	categories, err := h.svc.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductCategoryFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID, "Categories": categories}), nil
	}
	return c.View(ProductCategoryNewPageTemplate, web.Data{
		"Scope":      scope,
		"Categories": categories}), nil
}

// ProductCategoryEditPage 渲染独立的分类编辑页：分类事实与父级候选都由 service 读取。
func (h *ProductHandle) ProductCategoryEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	category, err := h.svc.GetCategory(ctx, &productdto.GetCategoryReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	categories, err := h.svc.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductCategoryFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID,
			"Category": category, "Categories": categories}), nil
	}
	sites, selectedSiteID := h.resolveTaxonomyLandingSite(ctx, scope.ProjectID, c.QueryValue("siteId"))
	landing := h.taxonomyLandingViewForSite(ctx, scope.ProjectID, selectedSiteID, "category", category.ID, category.Slug)
	return c.View(ProductCategoryEditPageTemplate, web.Data{
		"Scope":      scope,
		"Category":   category,
		"Categories": categories,
		"Sites":      sites,
		"Landing":    landing}), nil
}

// ---- 品牌页面 ----

// ProductBrandsPage 渲染商品品牌页。
func (h *ProductHandle) ProductBrandsPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.svc.QueryBrands(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.View(ProductBrandsPageTemplate, web.Data{
		"Scope": scope, "Query": req, "Result": result,
		"EditItem": h.taxonomyEditBrand(ctx, scope.ProjectID, req.EditID)}), nil
}

// ProductBrandNewPage 渲染独立的品牌新建页。
func (h *ProductHandle) ProductBrandNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductBrandFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID, "FormAllowed": true}), nil
	}
	return c.View(ProductBrandNewPageTemplate, web.Data{"Scope": scope}), nil
}

// ProductBrandEditPage 渲染独立的品牌编辑页：品牌事实由 service 读取。
func (h *ProductHandle) ProductBrandEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	brand, err := h.svc.GetBrand(ctx, &productdto.GetBrandReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductBrandFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID,
			"Brand": brand, "FormAllowed": true}), nil
	}
	sites, selectedSiteID := h.resolveTaxonomyLandingSite(ctx, scope.ProjectID, c.QueryValue("siteId"))
	landing := h.taxonomyLandingViewForSite(ctx, scope.ProjectID, selectedSiteID, "brand", brand.ID, brand.Slug)
	return c.View(ProductBrandEditPageTemplate, web.Data{
		"Scope":   scope,
		"Brand":   brand,
		"Sites":   sites,
		"Landing": landing}), nil
}

// ---- 属性页面 ----

// ProductAttributesPage 渲染商品属性页。
func (h *ProductHandle) ProductAttributesPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.svc.QueryAttributes(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.View(ProductAttributesPageTemplate, web.Data{
		"Scope": scope, "Query": req, "Result": result,
		"EditItem": h.taxonomyEditAttribute(ctx, scope.ProjectID, req.EditID)}), nil
}

// ProductAttributeNewPage 渲染独立的属性组新建页。
func (h *ProductHandle) ProductAttributeNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		// 列表页「新建」走右抽屉：同一路由按 drawer 参数给片段，页面形态保持可用。
		return c.Fragment(ProductAttributeFormDrawerTemplate, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID}), nil
	}
	return c.View(ProductAttributeNewPageTemplate, web.Data{"Scope": scope}), nil
}

// ProductAttributeEditPage 渲染独立的属性组编辑页：属性组事实由 service 读取。
func (h *ProductHandle) ProductAttributeEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	attr, err := h.svc.GetAttribute(ctx, &productdto.GetAttributeReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductAttributeFormDrawerTemplate, web.Data{
			"Scope":     scope,
			"ProjectID": scope.ProjectID,
			"Attribute": attr}), nil
	}
	return c.View(ProductAttributeEditPageTemplate, web.Data{
		"Scope":     scope,
		"Attribute": attr}), nil
}

// ---- 标签页面 ----

// ProductTagsPage 渲染商品标签页。
func (h *ProductHandle) ProductTagsPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.svc.QueryTags(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.View(ProductTagsPageTemplate, web.Data{
		"Scope": scope, "Query": req,
		"Result": result, "RuleTypes": h.svc.ListTagRuleTypes(ctx),
		"EditItem": h.taxonomyEditTag(ctx, scope.ProjectID, req.EditID)}), nil
}

// ProductTagNewPage 渲染独立的标签新建页。
func (h *ProductHandle) ProductTagNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductTagFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID,
			"RuleTypes": h.svc.ListTagRuleTypes(ctx)}), nil
	}
	return c.View(ProductTagNewPageTemplate, web.Data{
		"Scope":     scope,
		"RuleTypes": h.svc.ListTagRuleTypes(ctx)}), nil
}

// ProductTagEditPage 渲染独立的标签编辑页：标签事实由 service 读取。
func (h *ProductHandle) ProductTagEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	tag, err := h.svc.GetTag(ctx, &productdto.GetTagReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(ProductTagFormDrawer, web.Data{
			"Scope": scope, "ProjectID": scope.ProjectID,
			"Tag": tag, "RuleTypes": h.svc.ListTagRuleTypes(ctx)}), nil
	}
	sites, selectedSiteID := h.resolveTaxonomyLandingSite(ctx, scope.ProjectID, c.QueryValue("siteId"))
	landing := h.taxonomyLandingViewForSite(ctx, scope.ProjectID, selectedSiteID, "tag", tag.ID, tag.Slug)
	return c.View(ProductTagEditPageTemplate, web.Data{
		"Scope":     scope,
		"Tag":       tag,
		"RuleTypes": h.svc.ListTagRuleTypes(ctx),
		"Sites":     sites,
		"Landing":   landing}), nil
}

// ---- 定价页面 ----

// ProductPricingPage 渲染商品定价页。
func (h *ProductHandle) ProductPricingPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductProjectReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	// 筛选集的三类条件用下拉而不是裸 id 输入：分页取一页够用的量（500）即可覆盖后台规模。
	filterQuery := &productdto.CatalogTaxonomyReq{ProjectID: scope.ProjectID, Page: 1, Size: pricingFilterOptionLimit}
	return c.View(ProductPricingPageTemplate, web.Data{
		"Scope":      scope,
		"Rules":      h.svc.ListPricingRuleTypes(ctx),
		"Roundings":  h.svc.ListPricingRoundingOptions(ctx),
		"Categories": pricingCategoryItems(ctx, h, filterQuery),
		"Brands":     pricingBrandItems(ctx, h, filterQuery),
		"Tags":       pricingTagItems(ctx, h, filterQuery)}), nil
}

// pricingFilterOptionLimit 是定价页筛选下拉一次取回的候选上限：后台分类学量级远小于它。
const pricingFilterOptionLimit = 500

func pricingCategoryItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.CategoryResp {
	res, err := h.svc.QueryCategories(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

func pricingBrandItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.BrandResp {
	res, err := h.svc.QueryBrands(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

func pricingTagItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.TagResp {
	res, err := h.svc.QueryTags(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

// ProductPricingHistoryPage 渲染只读的调价留痕页：改价表单在 /admin/product-pricing。
func (h *ProductHandle) ProductPricingHistoryPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductProjectReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var history []*productdto.PriceAdjustmentResp
	if scope.ProjectID != "" {
		history, err = h.svc.ListPriceAdjustments(ctx, &productdto.ListPriceAdjustmentReq{ProjectID: scope.ProjectID, Limit: 10, IncludeItems: true})
		if err != nil {
			return nil, err
		}
	}
	return c.View(ProductPricingHistoryPageTemplate, web.Data{
		"Scope":   scope,
		"History": history}), nil
}
