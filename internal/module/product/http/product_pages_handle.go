package producthttp

import (
	"context"
	"errors"

	"go_wp/internal/middleware/builtin"
	l10ncontract "go_wp/internal/module/l10n/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/l10n"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type editorActions interface {
	BelowCostWarning(ctx context.Context, projectID string, variants []*productdto.VariantResp) []string
	ProductEditPageResp(ctx context.Context, projectID, productID string, checkStock bool) (*productdto.EditPageResp, error)
	ProductPriceAdjustments(ctx context.Context, projectID, productID string, limit int) ([]*productdto.ProductPriceAdjustmentRowResp, error)
	QueryDetailTemplatePanel(ctx context.Context, projectID, productID, siteID string) (productcontract.DetailTemplatePanelFacts, error)
	QueryDetailTemplatePicker(ctx context.Context, projectID string) ([]productcontract.DetailTemplateCandidateView, string, error)
	GetProductSettings(ctx context.Context, projectID string) (*productdto.ProductSettingsResp, error)
}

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
	scope, err := h.resolveScope(ctx, req.ProjectID)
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
	result, err := h.catalog.QueryProducts(ctx, listReq)
	if err != nil {
		return nil, err
	}
	categories, err := h.terms.CategoryNodes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	brands, err := h.catalog.CatalogBrands(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	tags, err := h.catalog.CatalogTags(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	warehouses, err := h.catalog.CatalogWarehouses(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return web.Data{"Scope": scope, "Query": req,
		"Result": productservice.MatchCatalog(result, listReq, categories, brands, tags, warehouses), "Categories": categories, "Brands": brands,
		"Tags":      tags,
		"Rules":     h.pricing.ListPricingRuleTypes(ctx),
		"Roundings": h.pricing.ListPricingRoundingOptions(ctx),
		"MineOnly":  mineOnly}, nil
}

// ProductNewPage 渲染新建商品页。
func (h *ProductHandle) ProductNewPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductNewPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	warehouses, err := h.catalog.CatalogWarehouses(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	attributes, err := h.catalog.CatalogAttributes(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	skus, err := h.catalog.CatalogWarehouseSKUs(ctx, scope.ProjectID, warehouses)
	if err != nil {
		return nil, err
	}
	templates, err := h.catalog.CatalogEntityTemplates(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, "")
	return web.Data{"Scope": scope, "WarehouseOptions": warehouses,
		"DefaultProductStatus": productservice.NewProductStatus(ctx, h.editor.GetProductSettings, scope.ProjectID),
		"Sites":                sites.Sites, "TargetSites": sites.Targets,
		"Attributes": attributes, "WarehouseSKUOptions": skus, "TemplateCatalog": templates}, nil
}

// ProductLaunchPublication 仅读取当前请求已授权工程内的投放与发布状态。
func (h *ProductHandle) ProductLaunchPublication(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.LaunchPublicationReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, req.ProductID)
	return h.svc.QueryLaunchPublication(ctx, scope.ProjectID, req.ProductID, sites)
}

// ProductEditPage 渲染商品编辑页。
func (h *ProductHandle) ProductEditPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductEditPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	checkStock := pageview.CanAccess(c, "/api/ai/chat", "POST") && pageview.CanAccess(c, "/api/inventory/stock/list", "GET")
	facts, err := h.editor.ProductEditPageResp(ctx, scope.ProjectID, req.ProductID, checkStock)
	if err != nil {
		return nil, err
	}
	var editFacts l10ncontract.EditFacts
	if h.l10n != nil {
		editFacts, err = h.l10n.EditFacts(ctx, scope.ProjectID, l10n.EntityProduct, facts.Product.ID, req.Lang)
		if err != nil {
			return nil, err
		}
	} else if req.Lang != "" {
		return nil, errors.New("商品编辑页指定了编辑语种，但未装配本地化读服务")
	}
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, facts.Product.ID)
	canvas, err := productservice.EditProductCanvas(ctx, h.instances, sites, scope.ProjectID, facts.Product.ID, req.SiteID)
	if err != nil {
		return nil, err
	}
	return productEditView{
		Canvas:       canvas,
		EditPageResp: facts, Scope: scope, L10n: editFacts,
		Sites: sites.Sites, TargetSites: sites.Targets,
		Launch: productservice.CheckProductLaunch(facts, sites, editFacts),
	}, nil
}

type productEditView struct {
	Canvas productservice.ProductCanvas
	*productdto.EditPageResp
	Scope       *productcontract.CatalogScope
	Sites       []projectcontract.SiteResp
	TargetSites map[string]bool
	Launch      productservice.ProductLaunch
	L10n        l10ncontract.EditFacts
}

func (h *ProductHandle) VariantForm(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.VariantFormReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.VariantForm(c.Context(), req.ProjectID, req.ProductID, req.ID)
}

func (h *ProductHandle) VariantImportForm(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.VariantImportReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.VariantForm(c.Context(), req.ProjectID, req.ProductID, "")
}

// ProductDetailPage 渲染商品详情页。
func (h *ProductHandle) ProductDetailPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.read.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	sites := productservice.ReadProductSites(ctx, h.sites, h.targets, scope.ProjectID, product.ID)
	canvas := productservice.SelectProductCanvas(sites, scope.ProjectID, req.SiteID)
	panel, err := h.editor.QueryDetailTemplatePanel(ctx, scope.ProjectID, product.ID, canvas.SiteID)
	if err != nil {
		return nil, err
	}
	// 详情页展示模板名而不是内部 ID：候选清单同时供「当前模板 / 类型默认」两处解析。
	candidates, defaultTemplateID, err := h.editor.QueryDetailTemplatePicker(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	detail := productservice.MatchProductDetail(product, panel.Bound.TemplateID, defaultTemplateID, candidates)
	detailPath := h.publication.ProductDetailPath(ctx, scope.ProjectID, product)
	// 低于成本提醒：开启时把命中变体标在业务对象上，模板只按事实显示徽标。
	productservice.MarkBelowCostVariants(h.editor.BelowCostWarning(ctx, scope.ProjectID, product.Variants), product)
	// 侧栏展开时按需读取调价历史，主详情页不发起该查询。
	return web.Data{
		"Scope": scope, "Product": product, "TplPanel": panel,
		"Canvas":     canvas.WithBinding(panel.Bound),
		"Detail":     detail,
		"DetailPath": detailPath,
	}, nil
}

func (h *ProductHandle) ProductChanges(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ProductChangesReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ProductChanges(c.Context(), req)
}

// ProductPriceHistoryFragment 供商品详情和编辑页展开侧栏的「调价历史」时按需读取。
// 明确区分空历史与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *ProductHandle) ProductPriceHistoryFragment(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	_, err = h.read.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	rows, err := h.editor.ProductPriceAdjustments(ctx, scope.ProjectID, req.ProductID, productPriceHistoryLimit)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"SelectedProject":  scope.ProjectID,
		"PriceAdjustments": rows,
	}, nil
}

func (h *ProductHandle) ProductSEOPage(c *web.Ctx) (any, error) {
	return h.productInspection(c, h.sites)
}

func (h *ProductHandle) ProductInspectionPage(c *web.Ctx) (any, error) {
	return h.productInspection(c, nil)
}

func (h *ProductHandle) productInspection(c *web.Ctx, reader projectcontract.SiteReader) (web.Data, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.read.Get(ctx, &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		return nil, err
	}
	sites, selected, err := productservice.TemplateSites(ctx, reader, scope.ProjectID, "", true)
	if err != nil {
		return nil, err
	}
	return web.Data{"Scope": scope, "Product": product, "Sites": sites, "SelectedSiteID": selected}, nil
}

func (h *ProductHandle) PreviewVariant(c *web.Ctx) (any, error) {
	form, err := binding.Form[productdto.PreviewVariantReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewVariantCombinations(c.Context(), form)
}

// ProductPreviewFrame 渲染已保存商品的预览帧。
func (h *ProductHandle) ProductPreviewFrame(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ProductPreviewFrameReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewSavedProduct(c.Context(), h.svc, h.svc, h.instances, req.ProjectID, req.ProductID)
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
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = scope.ProjectID
	result, err := h.publication.QueryPublishRecords(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := productservice.MatchPublishRecordSites(ctx, h.sites, scope.ProjectID, result.Records); err != nil {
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
	res, err := h.publication.ProductPublishAttempts(c.Context(), req)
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
