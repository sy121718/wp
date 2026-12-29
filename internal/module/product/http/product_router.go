package producthttp

import (
	"net/http"
	"time"

	analyticscontract "go_wp/internal/module/analytics/contract"
	blockcontract "go_wp/internal/module/block/contract"
	commentcontract "go_wp/internal/module/comment/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	fxcontract "go_wp/internal/module/fx/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	producttasks "go_wp/internal/module/product/tasks"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/openapi"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// productScene 是商品模块错误/日志场景名：路由组一次声明，控制器只交错误事实。
const productScene = "product"

// setupProductRoutes 为后台和访客分别注册路由，复用模块构造的商品服务。
func setupProductRoutes(api, router, pages *web.Router, handle *ProductHandle, publicMW ...web.Middleware) {
	if api == nil || handle == nil {
		return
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

	registerProductPublicRoutes(router, handle.svc, publicMW...)
	registerProductPages(pages, handle)
}

// registerProductCoreAPI 挂商品主体（商品、变体、评分）的读写端点。
func registerProductCoreAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gHTML := gBase.Fragment()
	gJSON := gBase.JSON()

	gJSON.GET("/get", handle.Get).OnSuccess(productenums.MsgDetailSuccess)
	gJSON.POST("/variant/generate", handle.GenerateVariants).OnSuccess(productenums.MsgVariantGenerateSuccess)
	gJSON.POST("/variant/update", handle.UpdateVariant).OnSuccess(productenums.MsgUpdateSuccess)
	gJSON.POST("/variant/preview", handle.PreviewVariant)

	gHTML.POST("/create", handle.Create)
	gBase.POST("/update", handle.Update)
	gBase.POST("/delete", handle.Delete)
	gBase.POST("/bulk-delete", handle.BulkDelete)
	gBase.POST("/variant/create", handle.CreateVariant)
	gBase.POST("/variant/save", handle.SaveVariantList)
	gBase.POST("/variant/delete", handle.DeleteVariant)
	gBase.POST("/rating/add", handle.AddRating).Fragment()
	gBase.POST("/rating/delete", handle.DeleteRating).Fragment()
}

// registerProductSeoScoreAPI 挂三个 SEO 评分入口（结果都是 Jet 片段）。
func registerProductSeoScoreAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gBase.POST("/seo-score", handle.SeoScore).Fragment()
	gBase.POST("/category/seo-score", handle.CategorySeoScore).Fragment()
	gBase.POST("/brand/seo-score", handle.BrandSeoScore).Fragment()
}

func registerProductDetailTemplateAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gBase.POST("/detail-template/reapply-preset", handle.ReapplyDetailTemplatePreset)
	gBase.POST("/detail-template/rollback-document", handle.RollbackDetailTemplateDocument)
	gBase.POST("/detail-template/create", handle.CreateDetailTemplate)
	gBase.POST("/detail-template/publish", handle.PublishDetailTemplate)
	gBase.POST("/detail-template/apply", handle.ApplyDetailTemplate)
	gBase.POST("/detail-template/update-url", handle.UpdateDetailTemplateURL)
}

func registerProductAttributeAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gJSON := gBase.JSON()

	gJSON.GET("/attribute/get", handle.GetAttribute).OnSuccess(productenums.MsgDetailSuccess)

	gBase.POST("/attribute/create", handle.CreateAttribute)
	gBase.POST("/attribute/update", handle.UpdateAttribute)
	gBase.POST("/attribute/set-values", handle.SetAttributeValues)
	gBase.POST("/attribute/delete", handle.DeleteAttribute)
	gBase.POST("/attribute/bulk-delete", handle.BulkDeleteAttributes)
}

func registerProductTaxonomyAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gJSON := gBase.JSON()

	gJSON.GET("/category/parents", handle.ProductCategoryParents).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/category/get", handle.GetCategory).OnSuccess(productenums.MsgDetailSuccess)
	gJSON.GET("/brand/get", handle.GetBrand).OnSuccess(productenums.MsgDetailSuccess)

	gBase.POST("/category/create", handle.CreateCategory)
	gBase.POST("/category/update", handle.UpdateCategory)
	gBase.POST("/category/delete", handle.DeleteCategory)
	gBase.POST("/category/bulk-delete", handle.BulkDeleteCategories)
	gBase.POST("/brand/create", handle.CreateBrand)
	gBase.POST("/brand/update", handle.UpdateBrand)
	gBase.POST("/brand/delete", handle.DeleteBrand)
	gBase.POST("/brand/bulk-delete", handle.BulkDeleteBrands)
}

func registerProductTagAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gJSON := gBase.JSON()

	gJSON.GET("/tag/list", handle.ListTags).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/tag/get", handle.GetTag).OnSuccess(productenums.MsgDetailSuccess)
	gJSON.GET("/tag/products", handle.ListTagProducts).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/tag/rule-types", handle.ListTagRuleTypes).OnSuccess(productenums.MsgListSuccess)

	gBase.POST("/tag/create", handle.CreateTag)
	gBase.POST("/tag/update", handle.UpdateTag)
	gBase.POST("/tag/delete", handle.DeleteTag)
	gBase.POST("/tag/bulk-delete", handle.BulkDeleteTags)
	gBase.POST("/tag/recalc", handle.RecalcTags)
}

func registerProductPricingAPI(g *web.Router, handle *ProductHandle) {
	gBase := g.Scene(productScene)
	gJSON := gBase.JSON()

	gJSON.GET("/pricing/rules", handle.ListPricingRuleTypes).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/pricing/roundings", handle.ListPricingRoundingOptions).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/pricing/history", handle.ListPriceAdjustments).OnSuccess(productenums.MsgListSuccess)
	gJSON.GET("/pricing/adjustment", handle.GetPriceAdjustment).OnSuccess(productenums.MsgDetailSuccess)
	gJSON.POST("/bulk-pricing", handle.BulkPricing)

	gBase.POST("/pricing/preview", handle.PreviewPricing).Fragment()
	gBase.POST("/pricing/apply", handle.ApplyPricing)
}

// registerProductPublicRoutes 挂访客面商品数据接口（各自限流，JSON 出口）。
func registerProductPublicRoutes(router *web.Router, svc *productservice.Service, publicMW ...web.Middleware) {
	if router == nil || svc == nil {
		return
	}
	public := NewProductPublicHandle(svc)
	g := router.Group("", publicMW...).JSON()
	g.GET("/api/site/product/variants", mw.RequestRateLimitMiddleware(90, time.Minute), public.Variants)
	g.GET("/api/site/product/catalog", mw.RequestRateLimitMiddleware(90, time.Minute), public.List)
	g.GET("/api/site/product/options", mw.RequestRateLimitMiddleware(90, time.Minute), public.Get)
	router.Group("", publicMW...).GET("/api/site/product/purchase-options", web.NoStore, mw.RequestRateLimitMiddleware(90, time.Minute), public.PurchaseOptions).Fragment("site/product_purchase_options.html")
}

// registerProductPages 挂商品后台页面与页面读入口。
func registerProductPages(pages *web.Router, handle *ProductHandle) {
	if pages == nil {
		return
	}
	pages.JSON().GET("/products/export-drafts", web.NoStore,
		mw.PageAuthz("/api/product/export"), mw.PageAuthz("/admin/products"),
		mw.PageAuthz("/api/product/get"), mw.PageAuthz("/api/product/attribute/get"),
		handle.ExportCatalog).Name("admin.product.exportDrafts")
	pages.JSON().POST("/products/import-drafts",
		mw.CasbinMiddlewareForPath("/api/product/create"),
		mw.CasbinMiddlewareForPath("/api/product/attribute/create"),
		mw.CasbinMiddlewareForPath("/api/product/variant/save"),
		handle.ImportCatalog).Name("admin.product.importDrafts")
	registerProductListPages(pages, handle)
	registerProductTemplatePages(pages, handle)
	registerProductAttributePages(pages, handle)
	registerProductTaxonomyPages(pages, handle)
	registerProductTagPages(pages, handle)
	registerProductPricingPages(pages, handle)
	registerProductSettingsPages(pages, handle)
	pages.GET("/products/publish-records", mw.PageAuthz("/admin/products"), handle.ProductPublishRecordPage).Name("admin.product.publishRecords")
	// 列表行内 / 批量写碎片：沿用 /api/product/update 的既有权限码，不另造新权限。
	pages.POST("/products/status",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.ProductStatusUpdate).Name("admin.product.status")
	pages.POST("/products/bulk-status",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.BulkProductStatus).Name("admin.product.bulkStatus")
	pages.POST("/products/bulk-category",
		mw.CasbinMiddlewareForPath("/api/product/update"), handle.BulkProductCategory).Name("admin.product.bulkCategory")
}

func registerProductListPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products", mw.RouteAuthz(), h.ProductsPage).Name("admin.product.index")
	pages.GET("/products/export", web.NoStore, mw.PageAuthz("/api/product/export"), h.ProductsExport).Name("admin.product.export")
	pages.GET("/products/new", mw.PageAuthzAs("/api/product/create", http.MethodPost), h.ProductNewPage).Name("admin.product.new")
	pages.GET("/products/detail", mw.PageAuthz("/admin/products"), h.ProductDetailPage).Name("admin.product.detail")
	mw.GuardFragment(pages.GET("/products/changes", h.ProductChanges).Fragment().Name("admin.product.changes"), "/api/masterdata/change/entity")
	pages.GET("/my/products", mw.PageAuthz("/admin/my/products"), h.MyProductsPage).Name("admin.product.mine")
	pages.GET("/products/edit", mw.PageAuthzAs("/api/product/update", http.MethodPost), h.ProductEditPage).Name("admin.product.edit")
	pages.Fragment().POST("/products/visual-description", mw.CasbinMiddlewareForPath("/api/product/update"),
		mw.CasbinMiddlewareForPath("/api/block/create"), h.OpenVisualDescription).Name("admin.product.visualDescription")
	pages.POST("/products/rich-description", mw.CasbinMiddlewareForPath("/api/product/update"), h.RestoreRichDescription).Name("admin.product.richDescription")
	pages.GET("/products/variants/import", web.NoStore, mw.PageAuthzAs("/api/product/update", http.MethodPost), h.VariantImportForm).Fragment("admin/product/drawers/variant_import.html").Name("admin.product.variantsImport")
	pages.GET("/products/variants/bind", web.NoStore, mw.PageAuthzAs("/api/product/update", http.MethodPost), h.VariantForm).Fragment("admin/product/drawers/variant_bind.html").Name("admin.product.variantsBind")
	pages.GET("/products/variants/edit", web.NoStore, mw.PageAuthzAs("/api/product/update", http.MethodPost), h.VariantForm).Fragment("admin/product/drawers/variant_edit.html").Name("admin.product.variantsEdit")
	pages.GET("/products/launch-publication", web.NoStore,
		mw.PageAuthzAs("/api/product/update", http.MethodPost), mw.PageAuthz("/admin/products"),
		mw.PageAuthzAs("/api/ai/chat", http.MethodPost), h.ProductLaunchPublication).
		Fragment("admin/product/components/product_launch_publication.html").Name("admin.product.launchPublication")
	pages.GET("/products/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/products/assign", http.MethodPost),
		h.ProductAssignForm).Fragment().Name("admin.product.assignForm")
	pages.POST("/products/assign",
		mw.CasbinMiddlewareForPath("/admin/products/assign"),
		h.ProductAssignSave).Name("admin.product.assign")
	pages.GET("/products/seo", mw.PageAuthzAs("/api/product/seo-score", http.MethodPost), h.ProductSEOPage).Name("admin.product.seo")
	pages.GET("/products/rating", mw.PageAuthz("/api/product/get"), h.ProductInspectionPage).Name("admin.product.rating")
	pages.GET("/products/preview-frame", web.NoStore, mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), h.ProductPreviewFrame).Name("admin.product.previewFrame")
}

func registerProductTemplatePages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products/template", mw.PageAuthz("/api/product/get"), h.ProductDetailTemplatePage).Name("admin.product.template")
	pages.GET("/products/templates/new", mw.PageAuthzAs("/api/product/detail-template/create", http.MethodPost), h.ProductDetailTemplateNewPage).Name("admin.product.templatesNew")
	pages.JSON().POST("/products/template/preview", mw.CasbinMiddlewareForPath("/api/presentation/preview"), h.ProductDetailTemplatePreview).Name("admin.product.templatePreview")
}

func registerProductAttributePages(pages *web.Router, h *ProductHandle) {
	pages.GET("/product-attributes", mw.RouteAuthz(), h.ProductAttributesPage).Name("admin.product.attributes")
	pages.GET("/product-attributes/new",
		mw.PageAuthzAs("/api/product/attribute/create", http.MethodPost), h.ProductAttributeNewPage).Name("admin.product.attributesNew")
	pages.GET("/product-attributes/edit",
		mw.PageAuthzAs("/api/product/attribute/update", http.MethodPost), h.ProductAttributeEditPage).Name("admin.product.attributesEdit")
}

func registerProductTaxonomyPages(pages *web.Router, h *ProductHandle) {
	adminPages := pages.Group("", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{})
	adminPages.GET("/product-categories", h.ProductCategoriesPage).Name("admin.product.categories")
	pages.GET("/product-categories/new",
		mw.PageAuthzAs("/api/product/category/create", http.MethodPost), h.ProductCategoryNewPage).Name("admin.product.categoriesNew")
	pages.GET("/product-categories/edit",
		mw.PageAuthzAs("/api/product/category/update", http.MethodPost), h.ProductCategoryEditPage).Name("admin.product.categoriesEdit")
	adminPages.GET("/product-brands", h.ProductBrandsPage).Name("admin.product.brands")
	pages.GET("/product-brands/new",
		mw.PageAuthzAs("/api/product/brand/create", http.MethodPost), h.ProductBrandNewPage).Name("admin.product.brandsNew")
	pages.GET("/product-brands/edit",
		mw.PageAuthzAs("/api/product/brand/update", http.MethodPost), h.ProductBrandEditPage).Name("admin.product.brandsEdit")
	pages.GET("/product-taxonomy/preview", web.NoStore,
		mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), h.TaxonomyLandingPreview).Name("admin.product.taxonomyPreview")
	pages.POST("/product-taxonomy/apply-template",
		mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.TaxonomyLandingApplyTemplate).Name("admin.product.taxonomyApply")
	pages.POST("/product-taxonomy/publish",
		mw.CasbinMiddlewareForPath("/api/presentation/create"), h.TaxonomyLandingPublish).Name("admin.product.taxonomyPublish")
	pages.Fragment().POST("/product-taxonomy/visual",
		mw.CasbinMiddlewareForPath("/api/presentation/create"), h.TaxonomyLandingVisualOpen).Name("admin.product.taxonomyVisual")
	pages.POST("/product-taxonomy/reset",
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
	pages.GET("/product-pricing", mw.PageAuthz("/admin/products"), h.ProductPricingPage).Name("admin.product.pricing")
	pages.GET("/product-pricing/history", mw.PageAuthz("/admin/products"), h.ProductPricingHistoryPage).Name("admin.product.pricingHistory")
	mw.GuardFragment(pages.GET("/products/detail/price-history", h.ProductPriceHistoryFragment).Fragment().Name("admin.product.detailPriceHistory"), "/admin/products")
}

// registerProductSettingsPages 挂商品设置页与三条设置写入口：它们与工程无关，必须无条件注册。
func registerProductSettingsPages(pages *web.Router, h *ProductHandle) {
	pages.GET("/products/settings", mw.PageAuthz("/admin/products"), h.ProductSettingsPage).Name("admin.product.settings")
	pages.POST("/products/settings/save",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.ProductSettingsSave).Name("admin.product.settingsSave")
	pages.POST("/products/variants/bulk-price",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.BulkVariantPrice).Name("admin.product.variantsBulkPrice")
	pages.POST("/products/variants/update",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.QuickUpdateVariant).Name("admin.product.variantUpdate")
	pages.GET("/products/purchase-options", mw.CasbinMiddlewareForPathAs("/api/product/get", http.MethodGet), h.PurchaseOptions).Fragment("admin/product/components/purchase_options.html")
	pages.GET("/products/purchase-rules", mw.CasbinMiddlewareForPathAs("/api/product/get", http.MethodGet), h.PurchaseRules).Fragment("admin/product/components/purchase_rules.html")
	pages.POST("/products/purchase-rules/save", mw.CasbinMiddlewareForPath("/api/product/update"), h.SavePurchaseRule)
	pages.POST("/products/bundle/item-rule", mw.CasbinMiddlewareForPath("/api/product/update"), h.SaveBundleItemRule)
	pages.POST("/products/bundle/config",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SaveBundleConfig).Name("admin.product.bundleConfig")
	pages.POST("/products/bundle/save",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SaveBundle).Name("admin.product.bundleSave")
	pages.POST("/products/variants/synthesize",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.SynthesizeVariants).Name("admin.product.variantsSynthesize")
	pages.POST("/products/settings/template-bind",
		mw.CasbinMiddlewareForPath("/api/product/update"), h.ProductSettingsTemplateBind).Name("admin.product.settingsTemplateBind")
	pages.GET("/products/settings/template-preview", web.NoStore,
		mw.PageAuthzAs("/api/presentation/preview", http.MethodPost),
		h.ProductTemplatePreviewFrame).Name("admin.product.settingsTemplatePreview")
}

// RegisterProductSources 登记构建期实体源与集合源：
// 商品既是实体源（实体字段供模板与自动发布读取），也是集合源。
func RegisterProductSources(entities core.EntitySourceRegistry, collections core.CollectionRegistry,
	svc *productservice.Service) {
	if entities != nil {
		if err := svc.RegisterEntityTypes(entities); err != nil {
			panic("商品实体类型注册失败: " + err.Error())
		}
	}
	if collections == nil {
		return
	}

	if err := collections.Register(svc); err != nil {
		panic("商品集合源注册失败: " + err.Error())
	}
}

// ProductDeps 是 product 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ProductDeps struct {
	Features projectcontract.FeatureReader

	Platform       *platform.Platform
	Projects       projectcontract.ProjectReader
	ModuleSettings projectcontract.ModuleSettingsPort
	Blocks         blockcontract.BlockService
	Sites          projectcontract.SiteReader
	// 编辑页读取投放站点，商品服务在实体事务内同步投放。
	Targets      presentationcontract.PublishTargetService
	MasterData   masterdatacontract.MasterDataService
	Translator   l10n.SourceTranslator
	L10nEnqueuer l10ncontract.PreTranslateEnqueuer

	Inventory             ProductInventoryLink
	PurchaseChecker       productcontract.PurchaseChecker
	DependencyInvalidator productcontract.DependencyInvalidator
	Templates             contenttemplatecontract.ContentTemplateService
	Presentations         ProductPresentationLink
	Pages                 ProductPagePort
	ContentsConfigured    bool
	Assignables           assignment.Directory
	FX                    fxcontract.Service
	PathViews             analyticscontract.PathViewReader
	EditReader            l10ncontract.EditReader
	PublicMiddleware      []web.Middleware
}

// ProductPagePort 是 product 模块所需的最小页面端口（SEO 重复标题扫描 + i18n 失效标记）。
type ProductPagePort interface {
	productservice.DraftPageLister
	productservice.I18nStaleMarker
}

// ProductModule 是 product 模块的装配结果：Service 供其他模块共享。
type ProductModule struct {
	projects projectcontract.ProjectReader
	sites    projectcontract.SiteReader
	targets  presentationcontract.PublishTargetReader
	Service  *productservice.Service

	platform           *platform.Platform
	publicMiddleware   []web.Middleware
	tasks              []lifecycle.BackgroundTask
	templates          contenttemplatecontract.ContentTemplateService
	presentations      presentationcontract.PresentationService
	pages              ProductPagePort
	contentsConfigured bool
	assignables        assignment.Directory

	// l10n 是编辑页的本地化读口（组合根注入）。
	l10n l10ncontract.EditReader
}

// NewProductModule 构造 product 服务；晚接端口由 Link 在依赖就位后接入。
func NewProductModule(d ProductDeps) *ProductModule {
	svc := productservice.NewService(d.Platform.DB, projectcontract.ModulePorts{ProjectReader: d.Projects, ModuleSettingsPort: d.ModuleSettings}, d.MasterData, d.Translator)
	svc.Link(productservice.ProductLinkDeps{Features: d.Features, Targets: d.Targets, Blocks: d.Blocks})
	m := &ProductModule{
		Service:            svc,
		platform:           d.Platform,
		projects:           d.Projects,
		sites:              d.Sites,
		targets:            d.Targets,
		publicMiddleware:   d.PublicMiddleware,
		tasks:              producttasks.Tasks(svc),
		templates:          d.Templates,
		presentations:      d.Presentations,
		pages:              d.Pages,
		contentsConfigured: d.ContentsConfigured,
		assignables:        d.Assignables,
	}
	return m
}

// ProductInventoryLink 是商品侧需要的库存能力集合。
type ProductInventoryLink interface {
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
	if d.Sites != nil {
		m.sites = d.Sites
	}
	if d.Targets != nil {
		m.targets = d.Targets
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
	if d.EditReader != nil {
		m.l10n = d.EditReader
	}
	if d.ContentsConfigured {
		m.contentsConfigured = true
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
		Targets:               d.Targets,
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
		Service: m.Service,

		Templates:   m.templates,
		Instances:   m.presentations,
		ModePort:    m.presentations,
		DetailDeps:  productservice.DetailTemplateDeps{Templates: m.templates, Instances: m.presentations, Products: m.Service, Projects: m.projects},
		L10n:        m.l10n,
		SeoTitles:   productservice.SeoTitleExtraSources{Pages: m.pages, ContentsConfigured: m.contentsConfigured},
		Assignments: assignment.NewStore(p.DB),
		Assignables: m.assignables,
		Projects:    m.projects,
		Sites:       m.sites,
		Targets:     m.targets,
	})
	setupProductRoutes(p.API, p.Router, p.AdminPages, handle, m.publicMiddleware...)
	setupProductOpenAPI(p.OpenAPI, &productOpenAPIHandle{svc: m.Service, pricing: m.Service, draftCopy: m.Service.DraftCopy})
}

func setupProductOpenAPI(api *web.Router, h *productOpenAPIHandle) {
	if api == nil || h == nil {
		return
	}
	pg := api.Group("/products")
	pg.GET("", h.ListProducts).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/admin/products", Method: "GET"}}, Summary: "按工程与筛选条件列出商品", Query: productdto.ListReq{}, Resp: []productdto.ProductResp{}})
	pg.GET("/{id}", h.GetProduct).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/get", Method: "GET"}}, Summary: "读取商品详情（含变体 SKU）", Query: productdto.OpenAPIProjectQueryReq{}, Resp: productdto.ProductResp{}})
	pg.POST("", h.CreateProduct).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/create", Method: "POST"}}, Summary: "创建商品（支持 ?dryRun=true）", Req: productdto.CreateReq{}, Resp: productdto.ProductResp{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/draft-copy", h.DraftCopy).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/get", Method: "GET"}, {Path: "/api/product/update", Method: "POST"}}, Summary: "按商品详情的 draftRevision 修改草稿副标题或 SEO 标题和描述，不发布", Req: productdto.DraftCopyReq{}, Resp: openapi.Mutation{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/import-drafts", h.ImportDrafts).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/create", Method: "POST"}}, Summary: "批量创建商品草稿", Req: productdto.ImportDraftsReq{}, Resp: productdto.ImportDraftsResp{}, SupportsDryRun: true, RequiresIdem: true})
	h.updateRoute = pg.PATCH("/{id}", h.UpdateProduct).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/update", Method: "POST"}}, Summary: "局部更新商品字段（支持 ?dryRun=true）", Req: productdto.OpenAPIProductPatchReq{}, Resp: productdto.ProductResp{}, SupportsDryRun: true, RequiresIdem: true}).APIEntry()
	pg.DELETE("/{id}", h.DeleteProduct).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/delete", Method: "POST"}}, Summary: "删除商品（支持 ?dryRun=true）", Query: productdto.OpenAPIProjectQueryReq{}, SupportsDryRun: true, RequiresIdem: true})
	pg.POST("/variants/bulk-price", h.BulkPricing).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/pricing/apply", Method: "POST"}}, Summary: "批量调价规则（?dryRun=true 时执行预览计价不写库）", Req: productdto.PricingApplyReq{}, SupportsDryRun: true, RequiresIdem: true})

	api.GET("/product-categories", h.ListProductCategories).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/admin/product-categories", Method: "GET"}}, Summary: "列出工程商品分类", Query: productdto.ListCategoryReq{}})
	api.GET("/product-brands", h.ListProductBrands).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/admin/product-brands", Method: "GET"}}, Summary: "列出工程商品品牌", Query: productdto.ListBrandReq{}})
	api.GET("/product-tags", h.ListProductTags).OpenAPI(web.APIMeta{Domain: "products", ActingAs: []web.APITarget{{Path: "/api/product/tag/list", Method: "GET"}}, Summary: "列出工程商品标签", Query: productdto.ListTagReq{}})
}

// RegisterSources 登记商品的实体源与集合源。
func (m *ProductModule) RegisterSources(entities core.EntitySourceRegistry, collections core.CollectionRegistry) {
	RegisterProductSources(entities, collections, m.Service)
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
