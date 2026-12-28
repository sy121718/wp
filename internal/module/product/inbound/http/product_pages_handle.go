package producthttp

import (
	"context"
	json "go_wp/pkg/jsonx"
	"sort"
	"strings"

	"go_wp/internal/middleware/builtin"
	l10ncontract "go_wp/internal/module/l10n/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/l10n"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	publishAttemptDrawerTemplate = "admin/product/drawers/publish_attempt.html"
	productPriceHistoryLimit     = 20
)

// ProductsPage 渲染商品列表页。
func (h *ProductHandle) ProductsPage(c *web.Ctx) (any, error) {
	return h.productsPage(c, false)
}

// MyProductsPage 渲染分配给我的商品。
func (h *ProductHandle) MyProductsPage(c *web.Ctx) (any, error) {
	return h.productsPage(c, true)
}

func (h *ProductHandle) productsPage(c *web.Ctx, mineOnly bool) (web.Data, error) {
	ctx := c.Context()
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
	listReq := productservice.CatalogQuery(scope.ProjectID, req, ids)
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
	return web.Data{"Scope": scope, "Query": req,
		"Result": productservice.MatchCatalog(result, listReq, categories, brands, tags, warehouses), "Categories": categories, "Brands": brands,
		"Tags":      tags,
		"Rules":     h.svc.ListPricingRuleTypes(ctx),
		"Roundings": h.svc.ListPricingRoundingOptions(ctx),
		"MineOnly":  mineOnly}, nil
}

// ProductNewPage 渲染新建商品页。
func (h *ProductHandle) ProductNewPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, "")
	return web.Data{"Scope": scope, "WarehouseOptions": warehouses,
		"DefaultProductStatus": productservice.NewProductStatus(ctx, h.svc, scope.ProjectID),
		"Sites":                sites.Sites, "TargetSiteIDs": sites.TargetIDs, "TargetSites": sites.Targets,
		"Attributes": attributes, "WarehouseSKUOptions": skus, "TemplateCatalog": templates}, nil
}

// ProductLaunchPublication 仅读取当前请求已授权工程内的投放与发布状态。
func (h *ProductHandle) ProductLaunchPublication(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.LaunchPublicationReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, req.ProductID)
	return h.reader.QueryLaunchPublication(ctx, scope.ProjectID, req.ProductID, sites)
}

// ProductEditPage 渲染商品编辑页。
func (h *ProductHandle) ProductEditPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductEditPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	checkStock := pageview.CanAccess(c, "/api/ai/chat", "POST") && pageview.CanAccess(c, "/api/inventory/stock/list", "GET")
	facts, err := h.svc.ProductEditPageResp(ctx, scope.ProjectID, req.ProductID, checkStock)
	if err != nil {
		return nil, err
	}
	productservice.MarkBelowCostVariants(h.svc.BelowCostWarning(ctx, scope.ProjectID, facts.Product.Variants), facts.Product)
	editFacts := h.editFactsOf(ctx, scope.ProjectID, facts.Product.ID, req.Lang)
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, facts.Product.ID)
	return web.Data{"Scope": scope, "Product": facts.Product,
		"Sites": sites.Sites, "TargetSiteIDs": sites.TargetIDs, "TargetSites": sites.Targets,
		"Launch": productservice.CheckProductLaunch(facts, sites, editFacts),
		"L10n":   editFacts, "Categories": facts.Categories,
		"Brands": facts.Brands, "Tags": facts.Tags, "Attributes": facts.Attributes,
		"WarehouseOptions": facts.WarehouseOptions, "WarehouseSKUOptions": facts.WarehouseSKUOptions, "TplPanel": facts.TplPanel,
		"BundleItems": facts.BundleItems, "BundleCandidates": facts.BundleCandidates,
		"SKUCatalog": facts.SKUCatalog, "BundleRows": facts.BundleRows,
		"BundleLayout": facts.BundleLayout, "BundlePricing": facts.BundlePricing,
		"BundleDiscount": facts.BundleDiscount, "BundleMinimum": facts.BundleMinimum, "BundleMaximum": facts.BundleMaximum,
		"BundleShowThumb": facts.BundleShowThumb, "BundleShowQuantity": facts.BundleShowQuantity}, nil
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
func (h *ProductHandle) ProductDetailPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	detail := productservice.MatchProductDetail(product, panel.Bound.TemplateID, defaultTemplateID, candidates)
	detailPath := h.reader.ProductDetailPath(ctx, scope.ProjectID, product)
	// 低于成本提醒：开启时把命中变体标在业务对象上，模板只按事实显示徽标。
	productservice.MarkBelowCostVariants(h.svc.BelowCostWarning(ctx, scope.ProjectID, product.Variants), product)
	// 调价历史已迁入 pd-pricehist 非默认页签按需加载（ProductPriceHistoryFragment），
	// 主详情页不再同步查询。
	return web.Data{
		"Scope": scope, "Product": product, "TplPanel": panel,
		"Detail":     detail,
		"DetailPath": detailPath,
	}, nil
}

// ProductPriceHistoryFragment 渲染商品详情「调价历史」按需片段（非默认页签首次激活时加载）。
// 明确区分空历史与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *ProductHandle) ProductPriceHistoryFragment(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	_, err = h.svc.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.ProductPriceAdjustments(ctx, scope.ProjectID, req.ProductID, productPriceHistoryLimit)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"SelectedProject":  scope.ProjectID,
		"PriceAdjustments": rows,
	}, nil
}

// ProductSEOPage 渲染商品的独立 SEO 检查页（编辑页只保留单实体主表单）。
func (h *ProductHandle) ProductSEOPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	return web.Data{"Scope": scope, "Product": product}, nil
}

// ProductRatingPage 渲染商品的独立评分维护页。
func (h *ProductHandle) ProductRatingPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	return web.Data{"Scope": scope, "Product": product}, nil
}

func previewFromForm(r *productdto.VariantPreviewFormReq) *productdto.PreviewVariantReq {
	req := &productdto.PreviewVariantReq{
		ProductID:   r.ProductID,
		ProjectID:   r.ProjectID,
		WarehouseID: r.WarehouseID,

		IgnoreExisting: r.IgnoreExisting,
	}
	keys := make([]string, 0, len(r.Attributes))
	for key := range r.Attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		req.Selections = append(req.Selections, productdto.VariantSelectionReq{AttributeID: key, ValueIDs: r.Attributes[key]})
	}
	for _, raw := range r.OptionValues {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			req.ExistingOptionValues = append(req.ExistingOptionValues, json.RawMessage(trimmed))
		}
	}
	return req
}

// PreviewVariant 按属性 ID 排序，保留每个属性重复选项的提交顺序。
func (h *ProductHandle) PreviewVariant(c *web.Ctx) (any, error) {
	form, err := binding.Form[productdto.VariantPreviewFormReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewVariantCombinations(c.Context(), previewFromForm(form))
}

// ProductPreviewFrame 渲染已保存商品的预览帧。
func (h *ProductHandle) ProductPreviewFrame(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ProductPreviewFrameReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewSavedProduct(c.Context(), h.svc, h.reader, h.instances, req.ProjectID, req.ProductID)
	if err != nil {
		return nil, err
	}
	return web.Bytes("text/html; charset=utf-8", []byte(res.HTML)), nil
}

// SynthesizeVariants 从 SKU 目录多选合成变量（每 SKU 一条变量）。
func (h *ProductHandle) SynthesizeVariants(c *web.Ctx) error {
	form, err := binding.Form[productdto.SynthesizeVariantsReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.SynthesizeVariantsFromSKUs(c.Context(), form)
	return err
}

// SaveBundle 保存已勾选的套装明细。
func (h *ProductHandle) SaveBundle(c *web.Ctx) error {
	form, err := binding.Form[productdto.SaveBundleFormReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveBundleSelection(c.Context(), form)
}

// SaveBundleConfig 保存套装整体配置（定价方式/折扣、整套上下限、展示样式）。
func (h *ProductHandle) SaveBundleConfig(c *web.Ctx) error {
	form, err := binding.Form[productdto.BundleConfigFormReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveBundleConfig(c.Context(), form)
}

// BulkVariantPrice 变量区批量设价。
func (h *ProductHandle) BulkVariantPrice(c *web.Ctx) error {
	form, err := binding.Form[productdto.BulkVariantPriceReq](c)
	if err != nil {
		return err
	}
	return h.svc.BulkUpdateVariantPrices(c.Context(), form)
}

// QuickUpdateVariant 保存单个变体的 SKU、价格、对比价与启用状态。
func (h *ProductHandle) QuickUpdateVariant(c *web.Ctx) error {
	form, err := binding.Form[productdto.VariantQuickEditFormReq](c)
	if err != nil {
		return err
	}
	return h.svc.QuickUpdateVariant(c.Context(), form, builtin.OperatorName(c))
}

// ProductPublishRecordPage 渲染商品发布记录页。
func (h *ProductHandle) ProductPublishRecordPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	return web.Data{
		"Scope": scope, "Query": req, "Records": result}, nil
}

// ProductPublishAttempts 渲染发布历史片段。
func (h *ProductHandle) ProductPublishAttempts(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.PublishAttemptListReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.reader.ProductPublishAttempts(c.Context(), req)
	if err != nil {
		return nil, err
	}
	data := web.Data{
		"Attempts": res, "ProjectID": req.ProjectID,
		"ProductID": req.ProductID}
	if req.Drawer {
		return c.Fragment(publishAttemptDrawerTemplate, data), nil
	}
	return c.Block(publishAttemptDrawerTemplate, "publishAttemptRows", data), nil
}
