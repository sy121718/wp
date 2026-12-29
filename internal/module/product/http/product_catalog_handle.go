package producthttp

import (
	"context"
	productservice "go_wp/internal/module/product/service"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type pricingActions interface {
	ApplyPricing(ctx context.Context, req *productdto.PricingApplyReq) (res *productdto.PricingApplyResp, err error)
	PreviewPricing(ctx context.Context, req *productdto.PricingPreviewReq) (res *productdto.PricingPreviewResp, err error)
	ApplySelectedPricing(ctx context.Context, selection *productdto.BulkPricingJSONReq, operatorID string) error
	ListPriceAdjustments(ctx context.Context, req *productdto.ListPriceAdjustmentReq) (list []*productdto.PriceAdjustmentResp, err error)
	ListPricingRoundingOptions(ctx context.Context) (list []*productdto.PricingRoundingOptionResp)
	ListPricingRuleTypes(ctx context.Context) (list []*productdto.PricingRuleTypeResp)
	PriceBySKU(ctx context.Context, req *productdto.PricingApplyReq, preview bool) (*productdto.SKUPriceResp, error)
}

type taxonomyActions interface {
	CreateCategory(ctx context.Context, req *productdto.CreateCategoryReq) (res *productdto.CategoryResp, err error)
	CreateTag(ctx context.Context, req *productdto.CreateTagReq) (res *productdto.TagResp, err error)
	CreateAttribute(ctx context.Context, req *productdto.CreateAttributeReq) (res *productdto.AttributeResp, err error)
	SetAttributeValues(ctx context.Context, req *productdto.SetAttributeValuesReq) (res *productdto.AttributeResp, err error)
	GetAttribute(ctx context.Context, req *productdto.GetAttributeReq) (res *productdto.AttributeResp, err error)
	GetTag(ctx context.Context, req *productdto.GetTagReq) (res *productdto.TagResp, err error)
	ListTagProducts(ctx context.Context, req *productdto.ListTagProductsReq) (res *productdto.TagProductsListResp, err error)
	ListTagRuleTypes(ctx context.Context) (list []*productdto.TagRuleTypeResp)
	ListTags(ctx context.Context, req *productdto.ListTagReq) (list []*productdto.TagResp, err error)
}

// ---- 分类 ----

// ProductCategoryParents 读取分类父级候选。
func (h *ProductHandle) ProductCategoryParents(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	return h.terms.SearchCategoryParents(c.Context(), req)
}

// CreateCategory 新建商品分类。
func (h *ProductHandle) CreateCategory(c *web.Ctx) error {
	req, err := binding.JSON[productdto.CreateCategoryReq](c)
	if err != nil {
		return err
	}
	_, err = h.taxonomy.CreateCategory(c.Context(), req)
	return err
}

// UpdateCategory 更新商品分类。
func (h *ProductHandle) UpdateCategory(c *web.Ctx) error {
	req, err := binding.JSON[productdto.UpdateCategoryReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.UpdateCategory(c.Context(), req)
	return err
}

// GetCategory 读取单个分类事实。
func (h *ProductHandle) GetCategory(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetCategoryReq](c)
	if err != nil {
		return nil, err
	}
	return h.read.GetCategory(c.Context(), req)
}

// DeleteCategory 删除单个分类。
func (h *ProductHandle) DeleteCategory(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteCategoryReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteCategory(c.Context(), req)
}

// BulkDeleteCategories 批量删除分类（整批原子）。
func (h *ProductHandle) BulkDeleteCategories(c *web.Ctx) error {
	return h.bulkDelete(c, h.svc.BulkDeleteProductCategories)
}

// ---- 品牌 ----

// CreateBrand 新建商品品牌。
func (h *ProductHandle) CreateBrand(c *web.Ctx) error {
	req, err := binding.Form[productdto.CreateBrandReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.CreateBrand(c.Context(), req)
	return err
}

// UpdateBrand 更新商品品牌。
func (h *ProductHandle) UpdateBrand(c *web.Ctx) error {
	req, err := binding.Form[productdto.UpdateBrandReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.UpdateBrand(c.Context(), req)
	return err
}

// GetBrand 读取单个品牌事实。
func (h *ProductHandle) GetBrand(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetBrandReq](c)
	if err != nil {
		return nil, err
	}
	return h.read.GetBrand(c.Context(), req)
}

// DeleteBrand 删除单个品牌。
func (h *ProductHandle) DeleteBrand(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteBrandReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteBrand(c.Context(), req)
}

// BulkDeleteBrands 批量删除品牌（整批原子）。
func (h *ProductHandle) BulkDeleteBrands(c *web.Ctx) error {
	return h.bulkDelete(c, h.svc.BulkDeleteProductBrands)
}

// ---- 属性 ----

// CreateAttribute 新建属性组。
func (h *ProductHandle) CreateAttribute(c *web.Ctx) error {
	req, err := binding.JSON[productdto.CreateAttributeReq](c)
	if err != nil {
		return err
	}
	_, err = h.taxonomy.CreateAttribute(c.Context(), req)
	return err
}

// UpdateAttribute 更新属性组。
func (h *ProductHandle) UpdateAttribute(c *web.Ctx) error {
	req, err := binding.JSON[productdto.UpdateAttributeReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.UpdateAttribute(c.Context(), req)
	return err
}

// SetAttributeValues 整体替换属性值集合。
func (h *ProductHandle) SetAttributeValues(c *web.Ctx) error {
	req, err := binding.JSON[productdto.SetAttributeValuesReq](c)
	if err != nil {
		return err
	}
	_, err = h.taxonomy.SetAttributeValues(c.Context(), req)
	return err
}

// GetAttribute 读取单个属性组事实。
func (h *ProductHandle) GetAttribute(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetAttributeReq](c)
	if err != nil {
		return nil, err
	}
	return h.taxonomy.GetAttribute(c.Context(), req)
}

// DeleteAttribute 删除单个属性组。
func (h *ProductHandle) DeleteAttribute(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteAttributeReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteAttribute(c.Context(), req)
}

// BulkDeleteAttributes 批量删除属性组（整批原子）。
func (h *ProductHandle) BulkDeleteAttributes(c *web.Ctx) error {
	return h.bulkDelete(c, h.svc.BulkDeleteProductAttributes)
}

// ---- 标签 ----

// CreateTag 新建商品标签。
func (h *ProductHandle) CreateTag(c *web.Ctx) error {
	req, err := binding.JSON[productdto.CreateTagReq](c)
	if err != nil {
		return err
	}
	_, err = h.taxonomy.CreateTag(c.Context(), req)
	return err
}

// UpdateTag 更新商品标签。
func (h *ProductHandle) UpdateTag(c *web.Ctx) error {
	req, err := binding.JSON[productdto.UpdateTagReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.UpdateTag(c.Context(), req)
	return err
}

// GetTag 读取单个标签事实。
func (h *ProductHandle) GetTag(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetTagReq](c)
	if err != nil {
		return nil, err
	}
	return h.taxonomy.GetTag(c.Context(), req)
}

// ListTags 读取标签列表事实。
func (h *ProductHandle) ListTags(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListTagReq](c)
	if err != nil {
		return nil, err
	}
	return h.taxonomy.ListTags(c.Context(), req)
}

// ListTagProducts 读取标签命中的商品。
func (h *ProductHandle) ListTagProducts(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListTagProductsReq](c)
	if err != nil {
		return nil, err
	}
	return h.taxonomy.ListTagProducts(c.Context(), req)
}

// ListTagRuleTypes 读取标签规则类型。
func (h *ProductHandle) ListTagRuleTypes(c *web.Ctx) (any, error) {
	return h.taxonomy.ListTagRuleTypes(c.Context()), nil
}

// DeleteTag 删除单个标签。
func (h *ProductHandle) DeleteTag(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteTagReq](c)
	if err != nil {
		return err
	}
	return h.svc.DeleteTag(c.Context(), req)
}

// RecalcTags 重算标签命中。
func (h *ProductHandle) RecalcTags(c *web.Ctx) error {
	req, err := binding.Form[productdto.RecalcTagsReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.RecalcTags(c.Context(), req)
	return err
}

// BulkDeleteTags 批量删除标签（整批原子）。
func (h *ProductHandle) BulkDeleteTags(c *web.Ctx) error {
	return h.bulkDelete(c, h.svc.BulkDeleteProductTags)
}

// ---- 定价 ----

// ListPricingRuleTypes 读取定价规则类型。
func (h *ProductHandle) ListPricingRuleTypes(c *web.Ctx) (any, error) {
	return h.pricing.ListPricingRuleTypes(c.Context()), nil
}

// ListPricingRoundingOptions 读取定价取整选项。
func (h *ProductHandle) ListPricingRoundingOptions(c *web.Ctx) (any, error) {
	return h.pricing.ListPricingRoundingOptions(c.Context()), nil
}

// PreviewPricing 预览定价结果并交 Jet 片段。
func (h *ProductHandle) PreviewPricing(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.PricingPreviewReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.pricing.PreviewPricing(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return web.Data{"Preview": res}, nil
}

// ApplyPricing 应用定价规则。
func (h *ProductHandle) ApplyPricing(c *web.Ctx) error {
	// 与预览共用同一份表单契约：业务层统一解析规则参数。
	req, err := binding.Form[productdto.PricingApplyReq](c)
	if err != nil {
		return err
	}
	req.OperatorID = builtin.OperatorName(c)
	_, err = h.pricing.ApplyPricing(c.Context(), req)
	return err
}

// BulkPricing 批量应用定价。
func (h *ProductHandle) BulkPricing(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.BulkPricingJSONReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.pricing.ApplySelectedPricing(c.Context(), req, builtin.OperatorName(c))
}

// ListPriceAdjustments 读取价格调整记录。
func (h *ProductHandle) ListPriceAdjustments(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListPriceAdjustmentReq](c)
	if err != nil {
		return nil, err
	}
	return h.pricing.ListPriceAdjustments(c.Context(), req)
}

// GetPriceAdjustment 读取单条价格调整记录。
func (h *ProductHandle) GetPriceAdjustment(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetPriceAdjustmentReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetPriceAdjustment(c.Context(), req)
}

// bulkDelete 是四类批量删除的唯一出口：绑定一次、原子删除一次、成功事实一次。
func (h *ProductHandle) bulkDelete(c *web.Ctx, del func(context.Context, *productdto.BulkDeleteReq) (*productdto.BulkResultResp, error)) error {
	req, err := binding.Form[productdto.BulkDeleteReq](c)
	if err != nil {
		return err
	}
	_, err = del(c.Context(), req)
	if err != nil {
		return err
	}
	return nil
}

const (
	ProductCategoryNewPageTemplate  = "admin/product/product_category_new.html"
	ProductCategoryEditPageTemplate = "admin/product/product_category_edit.html"
	ProductBrandNewPageTemplate     = "admin/product/product_brand_new.html"
	ProductBrandEditPageTemplate    = "admin/product/product_brand_edit.html"

	ProductAttributeNewPageTemplate = "admin/product/product_attribute_new.html"
	ProductCategoryFormDrawer       = "admin/product/drawers/product_category_form.html"
	ProductBrandFormDrawer          = "admin/product/drawers/product_brand_form.html"
	ProductTagFormDrawer            = "admin/product/drawers/product_tag_form.html"
	// ProductAttributeFormDrawerTemplate 是属性组新增/编辑抽屉（列表页入口），与完整编辑页并存。
	ProductAttributeFormDrawerTemplate = "admin/product/drawers/product_attribute_form.html"
	ProductAttributeEditPageTemplate   = "admin/product/product_attribute_edit.html"

	ProductTagNewPageTemplate  = "admin/product/product_tag_new.html"
	ProductTagEditPageTemplate = "admin/product/product_tag_edit.html"
)

// ---- 分类页面 ----

// ProductCategoriesPage 渲染商品分类页。
func (h *ProductHandle) ProductCategoriesPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	*req = productservice.NormalizeTaxonomyQuery(req)
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.terms.QueryCategories(ctx, req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scope": scope, "Query": req,
		"Result": result}, nil
}

// ProductCategoryNewPage 渲染独立的分类新建页。
func (h *ProductHandle) ProductCategoryNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	categories, err := h.terms.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	data := web.Data{"Scope": scope, "Category": (*productdto.CategoryResp)(nil), "Categories": categories}
	if req.Drawer {
		return c.Fragment(ProductCategoryFormDrawer, data), nil
	}
	return c.View(ProductCategoryNewPageTemplate, data), nil
}

// ProductCategoryEditPage 渲染独立的分类编辑页：分类事实与父级候选都由 service 读取。
func (h *ProductHandle) ProductCategoryEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	category, err := h.read.GetCategory(ctx, &productdto.GetCategoryReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	categories, err := h.terms.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	if req.Drawer {
		return c.Fragment(ProductCategoryFormDrawer, web.Data{
			"Scope": scope, "Category": category, "Categories": categories}), nil
	}
	sites, landing, err := productservice.QueryTaxonomyLanding(ctx, h.templateDeps, h.sites, scope.ProjectID, req.SiteID, "category", category.ID, category.Slug)
	if err != nil {
		return nil, err
	}
	return c.View(ProductCategoryEditPageTemplate, web.Data{
		"Scope": scope, "Category": category, "Categories": categories,
		"Sites": sites, "Landing": landing}), nil
}

// ---- 品牌页面 ----

// ProductBrandsPage 渲染商品品牌页。
func (h *ProductHandle) ProductBrandsPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	*req = productservice.NormalizeTaxonomyQuery(req)
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.terms.QueryBrands(ctx, req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scope": scope, "Query": req, "Result": result}, nil
}

func brandFormData(projectID string, brand *productdto.BrandResp) web.Data {
	return web.Data{"ProjectID": projectID, "Brand": brand, "FormAllowed": true}
}

// ProductBrandNewPage 渲染独立的品牌新建页。
func (h *ProductHandle) ProductBrandNewPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(c.Context(), req.ProjectID)
	if err != nil {
		return nil, err
	}
	if req.Drawer {
		return c.Fragment(ProductBrandFormDrawer, brandFormData(scope.ProjectID, nil)), nil
	}
	return c.View(ProductBrandNewPageTemplate, web.Data{"Scope": scope}), nil
}

// ProductBrandEditPage 渲染独立的品牌编辑页：品牌事实由 service 读取。
func (h *ProductHandle) ProductBrandEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	brand, err := h.read.GetBrand(ctx, &productdto.GetBrandReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	if req.Drawer {
		return c.Fragment(ProductBrandFormDrawer, brandFormData(scope.ProjectID, brand)), nil
	}
	sites, landing, err := productservice.QueryTaxonomyLanding(ctx, h.templateDeps, h.sites, scope.ProjectID, req.SiteID, "brand", brand.ID, brand.Slug)
	if err != nil {
		return nil, err
	}
	return c.View(ProductBrandEditPageTemplate, web.Data{
		"Scope":   scope,
		"Brand":   brand,
		"Sites":   sites,
		"Landing": landing}), nil
}

// ---- 属性页面 ----

// ProductAttributesPage 渲染商品属性页。
func (h *ProductHandle) ProductAttributesPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	*req = productservice.NormalizeTaxonomyQuery(req)
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.terms.QueryAttributes(ctx, req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scope": scope, "Query": req, "Result": result}, nil
}

// ProductAttributeNewPage 渲染独立的属性组新建页。
func (h *ProductHandle) ProductAttributeNewPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(c.Context(), req.ProjectID)
	if err != nil {
		return nil, err
	}
	data := web.Data{"Scope": scope, "Attribute": (*productdto.AttributeResp)(nil)}
	if req.Drawer {
		return c.Fragment(ProductAttributeFormDrawerTemplate, data), nil
	}
	return c.View(ProductAttributeNewPageTemplate, data), nil
}

// ProductAttributeEditPage 渲染独立的属性组编辑页：属性组事实由 service 读取。
func (h *ProductHandle) ProductAttributeEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	attr, err := h.taxonomy.GetAttribute(ctx, &productdto.GetAttributeReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	data := web.Data{"Scope": scope, "Attribute": attr}
	if req.Drawer {
		return c.Fragment(ProductAttributeFormDrawerTemplate, data), nil
	}
	return c.View(ProductAttributeEditPageTemplate, data), nil
}

// ---- 标签页面 ----

// ProductTagsPage 渲染商品标签页。
func (h *ProductHandle) ProductTagsPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.CatalogTaxonomyReq](c)
	if err != nil {
		return nil, err
	}
	*req = productservice.NormalizeTaxonomyQuery(req)
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.terms.QueryTags(ctx, req)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scope": scope, "Query": req,
		"Result": result, "RuleTypes": h.taxonomy.ListTagRuleTypes(ctx)}, nil
}

// ProductTagNewPage 渲染独立的标签新建页。
func (h *ProductHandle) ProductTagNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	data := web.Data{"Scope": scope, "Tag": (*productdto.TagResp)(nil), "RuleTypes": h.taxonomy.ListTagRuleTypes(ctx)}
	if req.Drawer {
		return c.Fragment(ProductTagFormDrawer, data), nil
	}
	return c.View(ProductTagNewPageTemplate, data), nil
}

// ProductTagEditPage 渲染独立的标签编辑页：标签事实由 service 读取。
func (h *ProductHandle) ProductTagEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.TaxonomyEntityPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	tag, err := h.taxonomy.GetTag(ctx, &productdto.GetTagReq{ID: req.ID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	rules := h.taxonomy.ListTagRuleTypes(ctx)
	if req.Drawer {
		return c.Fragment(ProductTagFormDrawer, web.Data{
			"Scope": scope, "Tag": tag, "RuleTypes": rules}), nil
	}
	sites, landing, err := productservice.QueryTaxonomyLanding(ctx, h.templateDeps, h.sites, scope.ProjectID, req.SiteID, "tag", tag.ID, tag.Slug)
	if err != nil {
		return nil, err
	}
	return c.View(ProductTagEditPageTemplate, web.Data{
		"Scope": scope, "Tag": tag, "RuleTypes": rules,
		"Sites": sites, "Landing": landing}), nil
}

// ---- 定价页面 ----

// ProductPricingPage 渲染商品定价页。
func (h *ProductHandle) ProductPricingPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductProjectReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	// 筛选集的三类条件用下拉而不是裸 id 输入：分页取一页够用的量（500）即可覆盖后台规模。
	filterQuery := &productdto.CatalogTaxonomyReq{ProjectID: scope.ProjectID, Page: 1, Size: pricingFilterOptionLimit}
	return web.Data{
		"Scope":      scope,
		"Rules":      h.pricing.ListPricingRuleTypes(ctx),
		"Roundings":  h.pricing.ListPricingRoundingOptions(ctx),
		"Categories": pricingCategoryItems(ctx, h, filterQuery),
		"Brands":     pricingBrandItems(ctx, h, filterQuery),
		"Tags":       pricingTagItems(ctx, h, filterQuery)}, nil
}

// pricingFilterOptionLimit 是定价页筛选下拉一次取回的候选上限：后台分类学量级远小于它。
const pricingFilterOptionLimit = 500

func pricingCategoryItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.CategoryResp {
	res, err := h.terms.QueryCategories(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

func pricingBrandItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.BrandResp {
	res, err := h.terms.QueryBrands(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

func pricingTagItems(ctx context.Context, h *ProductHandle, q *productdto.CatalogTaxonomyReq) []*productdto.TagResp {
	res, err := h.terms.QueryTags(ctx, q)
	if err != nil || res == nil {
		return nil
	}
	return res.Items
}

// ProductPricingHistoryPage 渲染只读的调价留痕页：改价表单在 /admin/product-pricing。
func (h *ProductHandle) ProductPricingHistoryPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductProjectReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var history []*productdto.PriceAdjustmentResp
	if scope.ProjectID != "" {
		history, err = h.pricing.ListPriceAdjustments(ctx, &productdto.ListPriceAdjustmentReq{ProjectID: scope.ProjectID, Limit: 10, IncludeItems: true})
		if err != nil {
			return nil, err
		}
	}
	return web.Data{
		"Scope":   scope,
		"History": history}, nil
}

type catalogProductQueries interface {
	QueryProducts(context.Context, *productdto.ListReq) (*productdto.ProductListResp, error)
	CatalogBrands(context.Context, string) ([]*productdto.BrandResp, error)
	CatalogTags(context.Context, string) ([]*productdto.TagResp, error)
	CatalogAttributes(context.Context, string) ([]*productdto.AttributeResp, error)
	CatalogWarehouses(context.Context, string) ([]productdto.WarehouseOptionResp, error)
	CatalogWarehouseSKUs(context.Context, string, []productdto.WarehouseOptionResp) ([]productdto.WarehouseSKUGroupResp, error)
	CatalogEntityTemplates(context.Context, string) (*productdto.EntityTemplateCatalogResp, error)
}
type catalogTaxonomyQueries interface {
	QueryAttributes(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.AttributeResp], error)
	QueryBrands(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.BrandResp], error)
	QueryTags(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.TaxonomyListResp[*productdto.TagResp], error)
	QueryCategories(context.Context, *productdto.CatalogTaxonomyReq) (*productdto.CategorySearchResp, error)
	CategoryNodes(context.Context, string) ([]*productdto.CategoryResp, error)
	SearchCategoryParents(context.Context, *productdto.CatalogTaxonomyReq) ([]*productdto.CategoryResp, error)
}
