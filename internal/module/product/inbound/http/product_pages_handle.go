package producthttp

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

const (
	ProductPublishRecordPageTemplate = "admin/product/product_publish_records.html"
	publishAttemptRowsTemplate       = "admin/product/components/publish_attempt_rows.html"
	publishAttemptDrawerTemplate     = "admin/product/components/publish_attempt_drawer.html"
	productPriceHistoryLimit         = 20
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
	listReq := &productdto.ListReq{ProjectID: scope.ProjectID, Keyword: req.Keyword, Statuses: req.Statuses,
		CategoryIDs: req.CategoryIDs, BrandIDs: req.BrandIDs, TagIDs: req.TagIDs,
		AttrKey: req.AttrKey, AttrValue: req.AttrValue, Page: req.Page, Size: 20, IDs: ids}
	result, err := h.svc.QueryProducts(ctx, listReq)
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
	return c.View(ProductListPageTemplate, web.Data{"Scope": scope, "Query": req,
		"Result": result, "Categories": categories, "Brands": brands,
		"Tags": tags, "WarehouseOptions": warehouses,
		"Rules":     h.svc.ListPricingRuleTypes(ctx),
		"Roundings": h.svc.ListPricingRoundingOptions(ctx),
		"MineOnly":  mineOnly}), nil
}

func attachProductSites(ctx context.Context, h *ProductHandle, projectID, productID string, data web.Data) web.Data {
	sites, targetSiteIDs, targetSites := productSitesAndTargets(ctx, h, projectID, productID)
	data["Sites"] = sites
	data["TargetSiteIDs"] = targetSiteIDs
	data["TargetSites"] = targetSites
	return data
}

func targetProductIDOf(fallback string, p *productdto.ProductResp) string {
	if p != nil && strings.TrimSpace(p.ID) != "" {
		return p.ID
	}
	return fallback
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
	return c.View(ProductNewPageTemplate, attachProductSites(ctx, h, scope.ProjectID, "", web.Data{"Scope": scope, "WarehouseOptions": warehouses,
		"Attributes": attributes, "WarehouseSKUOptions": skus, "TemplateCatalog": templates})), nil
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
	markBelowCostVariants(h.svc.BelowCostWarning(ctx, scope.ProjectID, facts.Product.Variants), facts.Product)
	editFacts := h.editFactsOf(ctx, scope.ProjectID, req.ProductID, req.Lang)
	return c.View(ProductEditPageTemplate, attachProductSites(ctx, h, scope.ProjectID, targetProductIDOf(req.ProductID, facts.Product), web.Data{"Scope": scope, "Product": facts.Product,
		"L10n": editFacts, "Categories": facts.Categories,
		"Brands": facts.Brands, "Tags": facts.Tags, "Attributes": facts.Attributes,
		"WarehouseOptions": facts.WarehouseOptions, "WarehouseSKUOptions": facts.WarehouseSKUOptions, "TplPanel": facts.TplPanel,
		"BundleItems": facts.BundleItems, "BundleCandidates": facts.BundleCandidates,
		"SKUCatalog": facts.SKUCatalog, "BundleRows": facts.BundleRows,
		"BundleLayout": facts.BundleLayout})), nil
}

// productSitesAndTargets 读取当前工程可投放站点与商品已投放站点；新建商品默认勾选 IsDefault 站点。
func productSitesAndTargets(ctx context.Context, h *ProductHandle, projectID, productID string) ([]projectcontract.SiteResp, []string, map[string]bool) {
	if h == nil || h.sites == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil, nil
	}
	sites, err := h.sites.ListSites(ctx, projectID)
	if err != nil {
		logger.Scene(productScene).Error(err, "读取工程站点列表失败")
		return nil, nil, nil
	}
	if len(sites) == 0 {
		return sites, nil, nil
	}
	var targetIDs []string
	if strings.TrimSpace(productID) != "" {
		if h.targets != nil {
			ids, terr := h.targets.ListTargetSiteIDs(ctx, projectID, productcontract.EntityTypeProduct, productID)
			if terr != nil {
				logger.Scene(productScene).Error(terr, "读取商品投放站点失败")
			} else {
				targetIDs = utils.MergeTrimmed("", ids)
			}
		}
	} else {
		for _, s := range sites {
			if s.IsDefault && strings.TrimSpace(s.ID) != "" {
				targetIDs = append(targetIDs, strings.TrimSpace(s.ID))
			}
		}
	}
	if len(targetIDs) == 0 {
		return sites, nil, nil
	}
	targetMap := make(map[string]bool, len(targetIDs))
	for _, tid := range targetIDs {
		targetMap[tid] = true
	}
	return sites, targetIDs, targetMap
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
	return c.View(ProductDetailPageTemplate,
		h.detailPageViewData(ctx, scope, product, panel, candidates, defaultTemplateID)), nil
}

func (h *ProductHandle) detailPageViewData(ctx context.Context, scope *productcontract.CatalogScope,
	product *productdto.ProductResp, panel any, candidates any, defaultTemplateID string) web.Data {
	detailPath := h.reader.ProductDetailPath(ctx, scope.ProjectID, product)
	// 低于成本提醒：开启时把命中变体标在业务对象上，模板只按事实显示徽标。
	markBelowCostVariants(h.svc.BelowCostWarning(ctx, scope.ProjectID, product.Variants), product)
	// 调价历史已迁入 pd-pricehist 非默认页签按需加载（ProductPriceHistoryFragment），
	// 主详情页不再同步查询。
	return web.Data{
		"Scope": scope, "Product": product, "TplPanel": panel,
		"Templates": candidates, "DefaultTemplateID": defaultTemplateID,
		"DetailPath": detailPath,
	}
}

// ProductPriceHistoryFragment 渲染商品详情「调价历史」按需片段（非默认页签首次激活时加载）。
// 明确区分空历史与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *ProductHandle) ProductPriceHistoryFragment(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID}); err != nil {
		return nil, err
	}
	rows, err := h.svc.ProductPriceAdjustments(ctx, scope.ProjectID, req.ProductID, productPriceHistoryLimit)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/product/components/product_price_history_panel.html", web.Data{
		"SelectedProject":  scope.ProjectID,
		"PriceAdjustments": rows,
	}), nil
}

// markBelowCostVariants 把低于成本的 SKU 命中事实写回变体对象，供模板显示提示。
func markBelowCostVariants(hits []string, product *productdto.ProductResp) {
	if product == nil || len(hits) == 0 {
		return
	}
	hit := make(map[string]bool, len(hits))
	for _, code := range hits {
		hit[code] = true
	}
	for _, v := range product.Variants {
		if v != nil && hit[v.SKUCode] {
			v.BelowCost = true
		}
	}
}

// productPriceAdjustments 取详情页「调价历史」Tab 的数据；读取失败不阻断详情页（其余事实仍可看）。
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
	return c.View(ProductSEOPageTemplate, web.Data{"Scope": scope, "Product": product}), nil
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
	return c.View(ProductRatingPageTemplate, web.Data{"Scope": scope, "Product": product}), nil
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

// QuickUpdateVariant 保存单个变体的 SKU、价格、对比价与启用状态。
func (h *ProductHandle) QuickUpdateVariant(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.VariantQuickEditFormReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateVariant(c.Request().Context(), form.ToReq()); err != nil {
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
	return c.View(ProductPublishRecordPageTemplate, web.Data{
		"Scope": scope, "Query": req, "Records": result}), nil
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
	// 抽屉模式套一层 drawer 片段根：右抽屉只认带 data-drawer-fragment 的单根片段。
	if c.QueryValue("drawer") == "1" {
		return c.Fragment(publishAttemptDrawerTemplate, web.Data{
			"Attempts": res, "ProjectID": req.ProjectID,
			"ProductID": req.ProductID, "NextPage": res.Page + 1}), nil
	}
	return c.Fragment(publishAttemptRowsTemplate, web.Data{
		"Attempts": res, "ProjectID": req.ProjectID,
		"ProductID": req.ProductID, "NextPage": res.Page + 1}), nil
}
