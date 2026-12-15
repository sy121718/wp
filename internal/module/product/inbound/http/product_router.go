package producthttp

import (
	"net/http"
	"time"

	analyticscontract "go_wp/internal/module/analytics/contract"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	productmcp "go_wp/internal/module/product/inbound/mcp"
	producttasks "go_wp/internal/module/product/inbound/tasks"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// productScene 是商品模块错误/日志场景名：路由组一次声明，控制器只交错误事实。
const productScene = "product"

// setupProductRoutes 挂商品 API 与访客公开面，是模块唯一的 HTTP 装配入口。
func setupProductRoutes(api *web.Router, router, pages *web.Router,
	handle *ProductHandle, svc productcontract.ProductService) *ProductHandle {
	if api == nil || handle == nil {
		return nil
	}
	base := api.Group("/product")

	registerProductCoreAPI(base, handle)
	registerProductDetailTemplateAPI(base, handle)
	registerProductAttributeAPI(base, handle)
	registerProductTaxonomyAPI(base, handle)
	registerProductTagAPI(base, handle)
	registerProductPricingAPI(base, handle)
	registerProductSeoScoreAPI(base, handle)
	base.Scene(productScene).Fragment().GET("/publish-attempts", handle.ProductPublishAttempts)

	registerProductPublicRoutes(router, svc)
	registerProductPages(pages, handle)
	return handle
}

// registerProductCoreAPI 挂商品主体（商品、变体、评分）的读写端点。
func registerProductCoreAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gJSON := g.Scene(productScene).JSON()

	gJSON.GET("/list", handle.List)
	gJSON.GET("/get", handle.Get)
	gJSON.POST("/variant/generate", handle.GenerateVariants)
	gJSON.POST("/variant/update", handle.UpdateVariant)
	gJSON.POST("/variant/save", handle.SaveVariantList)
	gJSON.POST("/variant/preview", handle.PreviewVariant)

	gHTML.POST("/create", handle.Create)
	gHTML.POST("/update", handle.Update)
	gHTML.POST("/delete", handle.Delete)
	gHTML.POST("/bulk-delete", handle.BulkDelete)
	gHTML.POST("/variant/create", handle.CreateVariant)
	gHTML.POST("/variant/delete", handle.DeleteVariant)
	gHTML.POST("/rating/add", handle.AddRating)
	gHTML.POST("/rating/delete", handle.DeleteRating)
}

// registerProductSeoScoreAPI 挂三个 SEO 评分入口（结果都是 Jet 片段）。
func registerProductSeoScoreAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gHTML.POST("/seo-score", handle.SeoScore)
	gHTML.POST("/category/seo-score", handle.CategorySeoScore)
	gHTML.POST("/brand/seo-score", handle.BrandSeoScore)
}

func registerProductDetailTemplateAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gHTML.POST("/detail-template/reapply-preset", handle.ReapplyDetailTemplatePreset)
	gHTML.POST("/detail-template/rollback-document", handle.RollbackDetailTemplateDocument)
	gHTML.POST("/detail-template/create", handle.CreateDetailTemplate)
	gHTML.POST("/detail-template/publish", handle.PublishDetailTemplate)
	gHTML.POST("/detail-template/apply", handle.ApplyDetailTemplate)
	gHTML.POST("/detail-template/update-url", handle.UpdateDetailTemplateURL)
}

func registerProductAttributeAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gJSON := g.Scene(productScene).JSON()

	gJSON.GET("/attribute/list", handle.ListAttributes)
	gJSON.GET("/attribute/get", handle.GetAttribute)

	gHTML.POST("/attribute/create", handle.CreateAttribute)
	gHTML.POST("/attribute/update", handle.UpdateAttribute)
	gHTML.POST("/attribute/set-values", handle.SetAttributeValues)
	gHTML.POST("/attribute/delete", handle.DeleteAttribute)
	gHTML.POST("/attribute/bulk-delete", handle.BulkDeleteAttributes)
}

func registerProductTaxonomyAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gJSON := g.Scene(productScene).JSON()

	gJSON.GET("/category/list", handle.ListCategories)
	gJSON.GET("/category/parents", handle.ProductCategoryParents)
	gJSON.GET("/category/get", handle.GetCategory)
	gJSON.GET("/brand/list", handle.ListBrands)
	gJSON.GET("/brand/get", handle.GetBrand)

	gHTML.POST("/category/create", handle.CreateCategory)
	gHTML.POST("/category/update", handle.UpdateCategory)
	gHTML.POST("/category/delete", handle.DeleteCategory)
	gHTML.POST("/category/bulk-delete", handle.BulkDeleteCategories)
	gHTML.POST("/brand/create", handle.CreateBrand)
	gHTML.POST("/brand/update", handle.UpdateBrand)
	gHTML.POST("/brand/delete", handle.DeleteBrand)
	gHTML.POST("/brand/bulk-delete", handle.BulkDeleteBrands)
}

func registerProductTagAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gJSON := g.Scene(productScene).JSON()

	gJSON.GET("/tag/list", handle.ListTags)
	gJSON.GET("/tag/get", handle.GetTag)
	gJSON.GET("/tag/products", handle.ListTagProducts)
	gJSON.GET("/tag/rule-types", handle.ListTagRuleTypes)

	gHTML.POST("/tag/create", handle.CreateTag)
	gHTML.POST("/tag/update", handle.UpdateTag)
	gHTML.POST("/tag/delete", handle.DeleteTag)
	gHTML.POST("/tag/bulk-delete", handle.BulkDeleteTags)
	gHTML.POST("/tag/recalc", handle.RecalcTags)
}

func registerProductPricingAPI(g *web.Router, handle *ProductHandle) {
	gHTML := g.Scene(productScene).Fragment()
	gJSON := g.Scene(productScene).JSON()

	gJSON.GET("/pricing/rules", handle.ListPricingRuleTypes)
	gJSON.GET("/pricing/roundings", handle.ListPricingRoundingOptions)
	gJSON.GET("/pricing/history", handle.ListPriceAdjustments)
	gJSON.GET("/pricing/adjustment", handle.GetPriceAdjustment)
	gJSON.POST("/bulk-pricing", handle.BulkPricing)

	gHTML.POST("/pricing/preview", handle.PreviewPricing)
	gHTML.POST("/pricing/apply", handle.ApplyPricing)
}

// registerProductPublicRoutes 挂访客面商品数据接口（各自限流，JSON 出口）。
func registerProductPublicRoutes(router *web.Router, svc productcontract.ProductService) {
	if router == nil || svc == nil {
		return
	}
	public := NewProductPublicHandle(svc, svc, svc)
	g := router.Group("").JSON()
	g.GET("/api/site/product/variants", mw.RequestRateLimitMiddleware(90, time.Minute), public.Variants)
	g.GET("/api/site/product/catalog", mw.RequestRateLimitMiddleware(90, time.Minute), public.List)
	g.GET("/api/site/product/options", mw.RequestRateLimitMiddleware(90, time.Minute), public.Get)
}

// registerProductPages 挂商品后台页面与页面读入口。
func registerProductPages(pages *web.Router, handle *ProductHandle) {
	if pages == nil {
		return
	}
	registerProductListPages(pages, handle)
	registerProductTemplatePages(pages, handle)
	registerProductAttributePages(pages, handle)
	registerProductTaxonomyPages(pages, handle)
	registerProductTagPages(pages, handle)
	registerProductPricingPages(pages, handle)
	registerProductSettingsPages(pages, handle)
	pages.GET("/products/publish-records", mw.PageAuthz("/api/product/list"), handle.ProductPublishRecordPage).Name("admin.product.publishRecords")
	// 列表行内 / 批量写碎片：沿用 /api/product/update 的既有权限码，不另造新权限。
	pages.Fragment().POST("/products/status",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.ProductStatusUpdate).Name("admin.product.status")
	pages.Fragment().POST("/products/bulk-status",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.BulkProductStatus).Name("admin.product.bulkStatus")
	pages.Fragment().POST("/products/bulk-category",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.BulkProductCategory).Name("admin.product.bulkCategory")
}

func registerProductListPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products", mw.PageAuthz("/api/product/list"), h.ProductsPage).Name("admin.product.index")
	pages.GET("/products/new", mw.PageAuthzAs("/api/product/create", http.MethodPost), h.ProductNewPage).Name("admin.product.new")
	pages.GET("/products/detail", mw.PageAuthz("/api/product/list"), h.ProductDetailPage).Name("admin.product.detail")
	pages.GET("/my/products", mw.PageAuthz("/admin/my/products"), h.MyProductsPage).Name("admin.product.mine")
	pages.GET("/products/edit", mw.PageAuthzAs("/api/product/update", http.MethodPost), h.ProductEditPage).Name("admin.product.edit")
	pages.GET("/products/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/products/assign", http.MethodPost),
		h.ProductAssignForm).Name("admin.product.assignForm")
	pages.POST("/products/assign",
		mw.CasbinMiddlewareForPath("/admin/products/assign"),
		h.ProductAssignSave).Name("admin.product.assign")
	pages.GET("/products/seo", mw.PageAuthzAs("/api/product/seo-score", http.MethodPost), h.ProductSEOPage).Name("admin.product.seo")
	pages.GET("/products/rating", mw.PageAuthz("/api/product/get"), h.ProductRatingPage).Name("admin.product.rating")
	pages.GET("/products/preview-frame", mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), h.ProductPreviewFrame).Name("admin.product.previewFrame")
}

func registerProductTemplatePages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products/template", mw.PageAuthz("/api/product/get"), h.ProductDetailTemplatePage).Name("admin.product.template")
	pages.GET("/products/templates/new", mw.PageAuthzAs("/api/product/detail-template/create", http.MethodPost), h.ProductDetailTemplateNewPage).Name("admin.product.templatesNew")
	pages.POST("/products/template/preview", mw.CasbinMiddlewareForPath("/api/presentation/preview"), h.ProductDetailTemplatePreview).Name("admin.product.templatePreview")
}

func registerProductAttributePages(pages *web.Router, h *ProductHandle) {
	pages.GET("/product-attributes", mw.PageAuthz("/api/product/attribute/list"), h.ProductAttributesPage).Name("admin.product.attributes")
	pages.GET("/product-attributes/new",
		mw.PageAuthzAs("/api/product/attribute/create", http.MethodPost), h.ProductAttributeNewPage).Name("admin.product.attributesNew")
	pages.GET("/product-attributes/edit",
		mw.PageAuthzAs("/api/product/attribute/update", http.MethodPost), h.ProductAttributeEditPage).Name("admin.product.attributesEdit")
}

func registerProductTaxonomyPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/product-categories", mw.PageAuthz("/api/product/category/list"), h.ProductCategoriesPage).Name("admin.product.categories")
	pages.GET("/product-categories/new",
		mw.PageAuthzAs("/api/product/category/create", http.MethodPost), h.ProductCategoryNewPage).Name("admin.product.categoriesNew")
	pages.GET("/product-categories/edit",
		mw.PageAuthzAs("/api/product/category/update", http.MethodPost), h.ProductCategoryEditPage).Name("admin.product.categoriesEdit")
	pages.GET("/product-brands", mw.PageAuthz("/api/product/brand/list"), h.ProductBrandsPage).Name("admin.product.brands")
	pages.GET("/product-brands/new",
		mw.PageAuthzAs("/api/product/brand/create", http.MethodPost), h.ProductBrandNewPage).Name("admin.product.brandsNew")
	pages.GET("/product-brands/edit",
		mw.PageAuthzAs("/api/product/brand/update", http.MethodPost), h.ProductBrandEditPage).Name("admin.product.brandsEdit")
	pages.GET("/product-taxonomy/preview",
		mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), h.TaxonomyLandingPreview).Name("admin.product.taxonomyPreview")
	pages.Fragment().POST("/product-taxonomy/apply-template",
		mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.TaxonomyLandingApplyTemplate).Name("admin.product.taxonomyApply")
	pages.Fragment().POST("/product-taxonomy/publish",
		mw.CasbinMiddlewareForPath("/api/presentation/create"), h.TaxonomyLandingPublish).Name("admin.product.taxonomyPublish")
	pages.Fragment().POST("/product-taxonomy/visual",
		mw.CasbinMiddlewareForPath("/api/presentation/create"), h.TaxonomyLandingVisualOpen).Name("admin.product.taxonomyVisual")
	pages.Fragment().POST("/product-taxonomy/reset",
		mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.TaxonomyLandingReset).Name("admin.product.taxonomyReset")
}

func registerProductTagPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/product-tags", mw.PageAuthz("/api/product/tag/list"), h.ProductTagsPage).Name("admin.product.tags")
	pages.GET("/product-tags/new",
		mw.PageAuthzAs("/api/product/tag/create", http.MethodPost), h.ProductTagNewPage).Name("admin.product.tagsNew")
	pages.GET("/product-tags/edit",
		mw.PageAuthzAs("/api/product/tag/update", http.MethodPost), h.ProductTagEditPage).Name("admin.product.tagsEdit")
}

func registerProductPricingPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/product-pricing", mw.PageAuthz("/api/product/list"), h.ProductPricingPage).Name("admin.product.pricing")
	pages.GET("/product-pricing/history", mw.PageAuthz("/api/product/list"), h.ProductPricingHistoryPage).Name("admin.product.pricingHistory")
}

// registerProductSettingsPages 挂商品设置页与三条设置写入口：它们与工程无关，必须无条件注册。
func registerProductSettingsPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products/settings", mw.PageAuthz("/api/product/list"), h.ProductSettingsPage).Name("admin.product.settings")
	pages.Fragment().POST("/products/settings/save",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.ProductSettingsSave).Name("admin.product.settingsSave")
	pages.Fragment().POST("/products/variants/bulk-price",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.BulkVariantPrice).Name("admin.product.variantsBulkPrice")
	pages.Fragment().POST("/products/bundle/config",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SaveBundleConfig).Name("admin.product.bundleConfig")
	pages.Fragment().POST("/products/bundle/save",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SaveBundle).Name("admin.product.bundleSave")
	pages.Fragment().POST("/products/variants/synthesize",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SynthesizeVariants).Name("admin.product.variantsSynthesize")
	pages.Fragment().POST("/products/settings/template-bind",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.ProductSettingsTemplateBind).Name("admin.product.settingsTemplateBind")
	pages.GET("/products/settings/template-preview",
		mw.PageAuthzAs("/api/presentation/preview", http.MethodPost),
		h.ProductTemplatePreviewFrame).Name("admin.product.settingsTemplatePreview")
}

// RegisterProductSources 登记构建期实体源与集合源：
// 商品既是实体源（实体字段供模板与自动发布读取），也是集合源。
func RegisterProductSources(entities core.EntitySourceRegistry, collections core.CollectionRegistry,
	svc productcontract.ProductService) {
	if entities != nil {
		if err := svc.RegisterEntityTypes(entities); err != nil {
			panic("商品实体类型注册失败: " + err.Error())
		}
	}
	if collections == nil {
		return
	}
	provider, ok := svc.(core.CollectionSourceProvider)
	if !ok {
		panic("商品模块未实现集合源契约（CollectionResolver + CollectionSchemaProvider）")
	}
	if err := collections.Register(provider); err != nil {
		panic("商品集合源注册失败: " + err.Error())
	}
}

// RegisterProductTools 注册商品查询 / 写 / 变体写 / 分类维度 / 属性工具。
// 写工具的幂等存储由应用启动层交出。
func RegisterProductTools(tools *mcp.Registry, idem mcp.IdempotencyStore,
	svc productcontract.ProductService) {
	registerCatalogTools(tools, idem, svc)
	registerTaxonomyTools(tools, svc)
}

func registerCatalogTools(tools *mcp.Registry, store mcp.IdempotencyStore,
	svc productcontract.ProductService) {
	if tools == nil || svc == nil {
		return
	}
	productWriter, ok := svc.(productmcp.ProductWriter)
	if !ok {
		panic("商品模块未实现写工具所需的三个方法（Create / Update / Delete），装配缺陷")
	}
	productReader, ok := svc.(productmcp.ProductReader)
	if !ok {
		panic("商品模块未实现 product_get 所需的 Get，装配缺陷")
	}
	if productTools, err := productmcp.Tools(productReader, productWriter, store); err != nil {
		panic("商品模块工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(productTools...); err != nil {
		panic("商品工具注册失败：" + err.Error())
	}

	variantWriter, ok := svc.(productmcp.VariantWriter)
	if !ok {
		panic("商品模块未实现变体写工具所需的三个方法，装配缺陷")
	}
	if variantTools, err := productmcp.VariantWriteTools(variantWriter); err != nil {
		panic("商品变体写工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(variantTools...); err != nil {
		panic("商品变体写工具注册失败：" + err.Error())
	}
}

// registerTaxonomyTools 注册分类维度（清单 + 写）与属性写工具。
func registerTaxonomyTools(tools *mcp.Registry, svc productcontract.ProductService) {
	if tools == nil || svc == nil {
		return
	}
	taxonomyWriter, ok := svc.(productmcp.TaxonomyWriter)
	if !ok {
		panic("商品模块未实现分类维度写工具所需的九个方法，装配缺陷")
	}
	taxonomyReader, ok := svc.(productmcp.TaxonomyReader)
	if !ok {
		panic("商品模块未实现分类维度清单工具所需的三个方法，装配缺陷")
	}
	if taxonomyTools, err := productmcp.TaxonomyTools(taxonomyReader); err != nil {
		panic("分类维度清单工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(taxonomyTools...); err != nil {
		panic("分类维度清单工具注册失败：" + err.Error())
	}
	if taxonomyWriteTools, err := productmcp.TaxonomyWriteTools(taxonomyWriter); err != nil {
		panic("分类维度写工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(taxonomyWriteTools...); err != nil {
		panic("分类维度写工具注册失败：" + err.Error())
	}

	attributeWriter, ok := svc.(productmcp.AttributeWriter)
	if !ok {
		panic("商品模块未实现属性写工具所需的四个方法，装配缺陷")
	}
	if attributeTools, err := productmcp.AttributeTools(attributeWriter); err != nil {
		panic("属性工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(attributeTools...); err != nil {
		panic("属性工具注册失败：" + err.Error())
	}
}

// ProductDeps 是 product 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ProductDeps struct {
	Platform     *platform.Platform
	Projects     projectcontract.ProjectReader
	MasterData   masterdatacontract.MasterDataService
	Translator   l10n.SourceTranslator
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer

	Inventory             ProductInventoryLink
	PurchaseChecker       productcontract.PurchaseChecker
	DependencyInvalidator productcontract.DependencyInvalidator
	Templates             contenttemplatecontract.ContentTemplateService
	Presentations         ProductPresentationLink
	Pages                 ProductPagePort
	Content               contentcontract.ContentService
	Assignables           assignment.Directory
	FX                    fxcontract.Service
	PathViews             analyticscontract.PathViewReader
}

// ProductPagePort 是 product 模块所需的最小页面端口（SEO 重复标题扫描 + i18n 失效标记）。
type ProductPagePort interface {
	productservice.DraftPageLister
	productservice.I18nStaleMarker
}

// ProductModule 是 product 模块的装配结果：Service 供其他模块共享。
type ProductModule struct {
	projects projectcontract.ProjectReader
	Service  *productservice.Service

	platform      *platform.Platform
	tasks         []lifecycle.BackgroundTask
	templates     contenttemplatecontract.ContentTemplateService
	presentations presentationcontract.PresentationService
	pages         ProductPagePort
	content       contentcontract.ContentService
	assignables   assignment.Directory

	// l10n 是编辑页的本地化读口（组合根注入）。
	l10n l10ncontract.EditReader
}

// SetEditReader 接编辑页的本地化读口；由组合根在依赖就位后注入。
func (m *ProductModule) SetEditReader(r l10ncontract.EditReader) {
	if m == nil {
		return
	}
	m.l10n = r
}

// NewProductModule 构造 product 服务；晚接端口由 Link 在依赖就位后接入。
func NewProductModule(d ProductDeps) *ProductModule {
	svc := productservice.NewService(d.Platform.DB, d.Projects, d.MasterData, d.Translator)
	m := &ProductModule{
		Service:  svc,
		platform: d.Platform, projects: d.Projects,
		tasks:         producttasks.Tasks(svc),
		templates:     d.Templates,
		presentations: d.Presentations,
		pages:         d.Pages,
		content:       d.Content,
		assignables:   d.Assignables,
	}
	return m
}

// ProductInventoryLink 是商品侧需要的库存能力集合。
type ProductInventoryLink interface {
	inventorycontract.InventoryService
	inventorycontract.ProductStockReader
	inventorycontract.ProductStockPort
	productcontract.VariantAvailabilityPort
}

// ProductPresentationLink 是商品侧需要的展示实例能力集合。
type ProductPresentationLink interface {
	presentationcontract.PresentationService
	presentationcontract.PublishedEntityLocator
}

// Link 接齐 product 的晚接端口与页面读口；组合根可以分批调用。
func (m *ProductModule) Link(d ProductDeps) {
	if d.Platform != nil {
		m.platform = d.Platform
	}
	if d.Templates != nil {
		m.templates = d.Templates
	}
	if d.Presentations != nil {
		m.presentations = d.Presentations
	}
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.Content != nil {
		m.content = d.Content
	}
	if d.Assignables != nil {
		m.assignables = d.Assignables
	}
	m.Service.Link(productservice.ProductLinkDeps{
		Inventory:             d.Inventory,
		Availability:          d.Inventory,
		PurchaseChecker:       d.PurchaseChecker,
		DependencyInvalidator: d.DependencyInvalidator,
		I18nStaleMarker:       d.Pages,
		Presentations:         d.Presentations,
		Templates:             d.Templates,
		FX:                    d.FX,
		Translator:            d.Translator,
		Enqueuer:              d.L10nEnqueuer,
		PathViews:             d.PathViews,
	})
}

// Setup 挂载 product 的 API、后台页面与翻译入口。
func (m *ProductModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	handle := NewProductHandle(ProductHandleDeps{
		Service:     m.Service,
		Reader:      m.Service,
		Templates:   m.templates,
		Instances:   m.presentations,
		ModePort:    m.presentations,
		DetailDeps:  productservice.DetailTemplateDeps{Templates: m.templates, Instances: m.presentations, Products: m.Service, Projects: m.projects},
		L10n:        m.l10n,
		SeoPages:    m.pages,
		SeoContents: m.content,
		Assignments: assignment.NewStore(p.DB),
		Assignables: m.assignables,
		Projects:    m.projects,
	})
	setupProductRoutes(p.API, p.Router, p.AdminPages, handle, m.Service)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

// RegisterSources 登记商品的实体源与集合源。
func (m *ProductModule) RegisterSources(entities core.EntitySourceRegistry, collections core.CollectionRegistry) {
	RegisterProductSources(entities, collections, m.Service)
}

// RegisterTools 把 product 的 MCP 工具注册到应用工具表。
func (m *ProductModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterProductTools(tools, idem, m.Service)
}

// Tasks 交出 product 的后台循环；组合根排在其它任务之后启动。
func (m *ProductModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}

// CommentEntityType 声明商品模块可挂载评论的实体类型，由组合根登记给 comment 模块（AGENTS.md 不变量 9）。
func CommentEntityType() commentcontract.EntityType {
	return commentcontract.EntityType{
		Type:  productcontract.EntityTypeProduct,
		Label: commentcontract.LabelPair{Key: productenums.ProductTranslationsEntityTypeProduct, Fallback: "商品"},
	}
}
