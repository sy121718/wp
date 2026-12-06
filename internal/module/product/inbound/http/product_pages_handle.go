package producthttp

import (
	"context"

	l10ncontract "go_wp/internal/module/l10n/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/l10n"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	ProductPublishRecordPageTemplate = "admin/product/product_publish_records.html"
	publishAttemptRowsTemplate       = "admin/product/components/publish_attempt_rows.html"
)

// ProductsPage 渲染商品列表页。
func (h *ProductHandle) ProductsPage(c *web.Ctx) (web.Result, error) {
	return h.productsPage(c, false)
}

// MyProductsPage 渲染分配给我的商品。
func (h *ProductHandle) MyProductsPage(c *web.Ctx) (web.Result, error) {
	return h.productsPage(c, true)
}

func (h *ProductHandle) productsPage(c *web.Ctx, mineOnly bool) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductListPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	var ids []string
	if mineOnly {
		ids, err = h.myProductIDs(c)
		if err != nil {
			return nil, err
		}
	}
	result, err := h.svc.QueryProducts(ctx, &productdto.ListReq{ProjectID: scope.ProjectID, Keyword: req.Keyword, Status: req.Status, Page: req.Page, Size: 20, IDs: ids})
	if err != nil {
		return nil, err
	}
	categories, err := h.svc.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	brands, err := h.svc.CatalogBrands(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	tags, err := h.svc.CatalogTags(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	warehouses, err := h.svc.CatalogWarehouses(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.View(ProductListPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req),
		pageview.Object("Result", result), pageview.Object("Categories", categories), pageview.Object("Brands", brands),
		pageview.Object("Tags", tags), pageview.Object("WarehouseOptions", warehouses),
		pageview.Object("Rules", h.svc.ListPricingRuleTypes(ctx)),
		pageview.Object("Roundings", h.svc.ListPricingRoundingOptions(ctx)),
		pageview.Object("MineOnly", mineOnly))), nil
}

// ProductNewPage 渲染新建商品页。
func (h *ProductHandle) ProductNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductNewPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	warehouses, err := h.svc.CatalogWarehouses(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	attributes, err := h.svc.CatalogAttributes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	skus, err := h.svc.CatalogWarehouseSKUs(ctx, scope.ProjectID, warehouses)
	if err != nil {
		return nil, err
	}
	templates, err := h.svc.CatalogEntityTemplates(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.View(ProductNewPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("WarehouseOptions", warehouses),
		pageview.Object("Attributes", attributes), pageview.Object("WarehouseSKUOptions", skus), pageview.Object("TemplateCatalog", templates))), nil
}

// ProductEditPage 渲染商品编辑页。
func (h *ProductHandle) ProductEditPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductEditPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	facts, err := h.svc.ProductEditPageResp(ctx, scope.ProjectID, req.ProductID)
	if err != nil {
		return nil, err
	}
	editFacts := h.editFactsOf(ctx, scope.ProjectID, req.ProductID, req.Lang)
	return c.View(ProductEditPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", facts.Product),
		pageview.Object("L10n", editFacts), pageview.Object("Categories", facts.Categories),
		pageview.Object("Brands", facts.Brands), pageview.Object("Tags", facts.Tags), pageview.Object("Attributes", facts.Attributes),
		pageview.Object("WarehouseOptions", facts.WarehouseOptions), pageview.Object("WarehouseSKUOptions", facts.WarehouseSKUOptions), pageview.Object("TplPanel", facts.TplPanel),
		pageview.Object("BundleItems", facts.BundleItems), pageview.Object("BundleCandidates", facts.BundleCandidates),
		pageview.Object("SKUCatalog", facts.SKUCatalog), pageview.Object("BundleRows", facts.BundleRows))), nil
}

// editFactsOf 取该商品在当前语种下的本地化槽位事实；未装配或读取失败时给空事实。
func (h *ProductHandle) editFactsOf(ctx context.Context, projectID, productID, lang string) l10ncontract.EditFacts {
	if h.l10n == nil {
		return l10ncontract.EditFacts{}
	}
	facts, err := h.l10n.EditFacts(ctx, projectID, l10n.EntityProduct, productID, lang)
	if err != nil {
		return l10ncontract.EditFacts{}
	}
	return facts
}

// ProductDetailPage 渲染商品详情页。
func (h *ProductHandle) ProductDetailPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	panel, err := h.svc.QueryDetailTemplatePanel(ctx, scope.ProjectID, product.ID)
	if err != nil {
		return nil, err
	}
	// 详情页展示模板名而不是内部 ID：候选清单同时供「当前模板 / 类型默认」两处解析。
	candidates, defaultTemplateID, err := h.svc.QueryDetailTemplatePicker(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	detailPath := h.reader.ProductDetailPath(ctx, scope.ProjectID, product)
	return c.View(ProductDetailPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope), pageview.Object("Product", product), pageview.Object("TplPanel", panel),
		pageview.Object("Templates", candidates), pageview.Object("DefaultTemplateID", defaultTemplateID),
		pageview.Object("DetailPath", detailPath))), nil
}

// ProductSEOPage 渲染商品的独立 SEO 检查页（编辑页只保留单实体主表单）。
func (h *ProductHandle) ProductSEOPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	return c.View(ProductSEOPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", product))), nil
}

// ProductRatingPage 渲染商品的独立评分维护页。
func (h *ProductHandle) ProductRatingPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	return c.View(ProductRatingPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", product))), nil
}

// PreviewVariant 预览变体组合。变体预览由 product_variant_write.js 以 FormData 提交；
// 显式表单入口保留 DTO 的 BindForm 钩子（attr:<id> 重复键 → Selections）。
func (h *ProductHandle) PreviewVariant(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.VariantPreviewFormReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.PreviewVariantCombinations(c.Request().Context(), form.ServiceReq())
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

// ProductPreviewFrame 渲染已保存商品的预览帧。
func (h *ProductHandle) ProductPreviewFrame(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[productdto.ProductPreviewFrameReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewSavedProduct(c.Request().Context(), h.svc, h.reader, h.instances, req.ProjectID, req.ProductID)
	if err != nil {
		return nil, err
	}
	return web.Bytes("text/html; charset=utf-8", []byte(res.HTML)), nil
}

// SynthesizeVariants 从 SKU 目录多选合成变量（每 SKU 一条变量）。
func (h *ProductHandle) SynthesizeVariants(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.SynthesizeVariantsFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SynthesizeVariantsFromSKUs(c.Request().Context(), form.ToReq()); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// SaveBundle 保存套装明细（文本行 productId|min|default|max）。
func (h *ProductHandle) SaveBundle(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.SaveBundleFormReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveBundleItems(c.Request().Context(), form.ToReq()); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// SaveBundleConfig 保存套装整体配置（定价方式/折扣、整套上下限、展示样式）。
func (h *ProductHandle) SaveBundleConfig(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.BundleConfigFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.Update(c.Request().Context(), &productdto.UpdateReq{
		ID: form.ProductID, ProjectID: form.ProjectID, BundleConfig: form.ToJSON(),
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkVariantPrice 变量区批量设价。
func (h *ProductHandle) BulkVariantPrice(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.BulkVariantPriceFormReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.BulkUpdateVariantPrices(c.Request().Context(), form.ToReq()); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ProductPublishRecordPage 渲染商品发布记录页。
func (h *ProductHandle) ProductPublishRecordPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductPublishRecordPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.reader.QueryPublishRecords(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.View(ProductPublishRecordPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Records", result))), nil
}

// ProductPublishAttempts 渲染发布历史片段。
func (h *ProductHandle) ProductPublishAttempts(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.PublishAttemptListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.reader.ProductPublishAttempts(ctx, req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(publishAttemptRowsTemplate, pageview.Objects(
		pageview.Object("Attempts", res), pageview.Object("ProjectID", req.ProjectID),
		pageview.Object("ProductID", req.ProductID), pageview.Object("NextPage", req.Page+1))), nil
}
