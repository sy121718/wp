package producthttp

import (
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	productmcp "go_wp/internal/module/product/inbound/mcp"
	producttasks "go_wp/internal/module/product/inbound/tasks"
	producttemplates "go_wp/internal/module/product/outbound/contenttemplate"
	productdetail "go_wp/internal/module/product/outbound/detailtemplate"
	productinventory "go_wp/internal/module/product/outbound/inventory"
	productpublish "go_wp/internal/module/product/outbound/publishrecord"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"

	"go_wp/pkg/web"
	"gorm.io/gorm"
)

// setupProductRoutes 挂商品 API 与访客公开面，是模块唯一的 HTTP 装配入口。
//
// Service 由应用启动层构造并按契约交出；这里只建写入口句柄、挂路由。详情模板
// 写入口的依赖（内容模板 / 自动发布实例 / 工程）也由启动层按构造参数传入。
func setupProductRoutes(api *mw.RouteGroup, router *web.Router, registry *mw.Registry,
	svc productcontract.ProductService, reader productcontract.ProductPageReader,
	contentTemplates contenttemplatecontract.ContentTemplateService,
	presentations presentationcontract.PresentationService,
	projects projectcontract.ProjectReader) *ProductHandle {
	if api == nil || svc == nil {
		return nil
	}

	handle := NewProductHandle(svc, productservice.DetailTemplateDeps{
		Templates: contentTemplates, Instances: presentations, Products: svc, Projects: projects,
	}, presentations)

	g := api.Group("/product")

	registerProductCoreAPI(g, handle)
	registerProductDetailTemplateAPI(g, handle)
	registerProductAttributeAPI(g, handle)
	registerProductTaxonomyAPI(g, handle)
	registerProductTagAPI(g, handle)
	registerProductPricingAPI(g, handle)
	registerProductPublishHistoryAPI(g, &publishAttemptHandle{reader: reader})

	registerProductPublicRoutes(registry, router, svc)
	registerProductCatalogRoutes(registry, router, svc)
	registerProductOptionsRoutes(registry, router, svc)
	return handle
}

func registerProductPublicRoutes(reg *mw.Registry, router *web.Router, svc productcontract.PublicVariantReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/variants", builtin.RequestRateLimitMiddleware(90, time.Minute), NewProductPublicHandle(svc).Variants)
}

func registerProductCatalogRoutes(reg *mw.Registry, router *web.Router, svc productcontract.PublicCatalogReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/catalog", builtin.RequestRateLimitMiddleware(90, time.Minute), NewProductCatalogHandle(svc).List)
}

func registerProductOptionsRoutes(reg *mw.Registry, router *web.Router, svc productcontract.PublicProductOptionsReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/options", builtin.RequestRateLimitMiddleware(90, time.Minute), (&ProductOptionsHandle{svc: svc}).Get)
}

func registerProductPublishHistoryAPI(g *mw.RouteGroup, handle *publishAttemptHandle) {
	g.GET("/publish-attempts", pageview.HTMLFragment, handle.ProductPublishAttempts)
}

func registerProductCoreAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.GET("/list", handle.List)
	g.GET("/get", handle.Get)
	g.POST("/create", pageview.HTMLFragment, handle.Create)
	g.POST("/update", pageview.HTMLFragment, handle.Update)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)

	g.POST("/bulk-delete", pageview.HTMLFragment, handle.BulkDelete)
	g.POST("/variant/create", pageview.HTMLFragment, handle.CreateVariant)

	g.POST("/variant/generate", handle.GenerateVariants)
	g.POST("/variant/update", handle.UpdateVariant)
	g.POST("/variant/delete", pageview.HTMLFragment, handle.DeleteVariant)

	g.POST("/variant/save", handle.SaveVariantList)

	g.POST("/rating/add", pageview.HTMLFragment, handle.AddRating)
	g.POST("/rating/delete", pageview.HTMLFragment, handle.DeleteRating)
}

func registerProductDetailTemplateAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.POST("/detail-template/reapply-preset", pageview.HTMLFragment, handle.ReapplyDetailTemplatePreset)
	g.POST("/detail-template/rollback-document", pageview.HTMLFragment, handle.RollbackDetailTemplateDocument)
	g.POST("/detail-template/create", pageview.HTMLFragment, handle.CreateDetailTemplate)
	g.POST("/detail-template/publish", pageview.HTMLFragment, handle.PublishDetailTemplate)
	g.POST("/detail-template/apply", pageview.HTMLFragment, handle.ApplyDetailTemplate)
	g.POST("/detail-template/update-url", pageview.HTMLFragment, handle.UpdateDetailTemplateURL)
}

func registerProductAttributeAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.GET("/attribute/list", handle.ListAttributes)
	g.GET("/attribute/get", handle.GetAttribute)
	g.POST("/attribute/create", pageview.HTMLFragment, handle.CreateAttribute)
	g.POST("/attribute/update", pageview.HTMLFragment, handle.UpdateAttribute)
	g.POST("/attribute/set-values", pageview.HTMLFragment, handle.SetAttributeValues)
	g.POST("/attribute/delete", pageview.HTMLFragment, handle.DeleteAttribute)

	g.POST("/attribute/bulk-delete", pageview.HTMLFragment, handle.BulkDeleteAttributes)
}

func registerProductTaxonomyAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.GET("/category/list", handle.ListCategories)
	g.GET("/category/parents", handle.ProductCategoryParents)
	g.GET("/category/get", handle.GetCategory)
	g.POST("/category/create", pageview.HTMLFragment, handle.CreateCategory)
	g.POST("/category/update", pageview.HTMLFragment, handle.UpdateCategory)
	g.POST("/category/delete", pageview.HTMLFragment, handle.DeleteCategory)
	g.POST("/category/bulk-delete", pageview.HTMLFragment, handle.BulkDeleteCategories)
	g.GET("/brand/list", handle.ListBrands)
	g.GET("/brand/get", handle.GetBrand)
	g.POST("/brand/create", pageview.HTMLFragment, handle.CreateBrand)
	g.POST("/brand/update", pageview.HTMLFragment, handle.UpdateBrand)
	g.POST("/brand/delete", pageview.HTMLFragment, handle.DeleteBrand)
	g.POST("/brand/bulk-delete", pageview.HTMLFragment, handle.BulkDeleteBrands)
}

func registerProductTagAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.GET("/tag/list", handle.ListTags)
	g.GET("/tag/get", handle.GetTag)
	g.GET("/tag/products", handle.ListTagProducts)
	g.GET("/tag/rule-types", handle.ListTagRuleTypes)
	g.POST("/tag/create", pageview.HTMLFragment, handle.CreateTag)
	g.POST("/tag/update", pageview.HTMLFragment, handle.UpdateTag)
	g.POST("/tag/delete", pageview.HTMLFragment, handle.DeleteTag)
	g.POST("/tag/bulk-delete", pageview.HTMLFragment, handle.BulkDeleteTags)
	g.POST("/tag/recalc", pageview.HTMLFragment, handle.RecalcTags)
}

func registerProductPricingAPI(g *mw.RouteGroup, handle *ProductHandle) {
	g.GET("/pricing/rules", handle.ListPricingRuleTypes)
	g.GET("/pricing/roundings", handle.ListPricingRoundingOptions)
	g.POST("/pricing/preview", pageview.HTMLFragment, handle.PreviewPricing)
	g.POST("/pricing/apply", pageview.HTMLFragment, handle.ApplyPricing)

	g.POST("/bulk-pricing", pageview.HTMLFragment, handle.BulkPricing)
	g.GET("/pricing/history", handle.ListPriceAdjustments)
	g.GET("/pricing/adjustment", handle.GetPriceAdjustment)
}

// setupProductPages 挂商品后台页面与页面读 / 评分入口，只由 setupProductRoutes 调用。
func setupProductPages(pages *web.Router, api *mw.RouteGroup,
	products productcontract.ProductService,
	reader productcontract.ProductPageReader,
	contentTemplates contenttemplatecontract.ContentTemplateService,
	presentations presentationcontract.PresentationService,
	pageSvc productservice.DraftPageLister,
	contentSvc contentcontract.ContentService,
	assignables assignment.Directory, db *gorm.DB, projects projectcontract.ProjectLister, l10nEditor l10ncontract.EditReader) *ProductPageHandle {
	if pages == nil {
		return nil
	}

	productPages := NewProductPageHandle(products, reader, contentTemplates,
		presentations, presentations, pageSvc, contentSvc)
	productPages.assignments = assignment.NewStore(db)
	productPages.assignables = assignables
	productPages.l10n = l10nEditor

	registerProductReadAPI(api.Group("/product"), productPages)
	registerProductListPages(pages, productPages)
	registerProductTemplatePages(pages, productPages)
	registerProductAttributePages(pages, productPages)
	registerProductTaxonomyPages(pages, productPages)
	registerProductTagPages(pages, productPages)
	registerProductPricingPages(pages, productPages)
	if projects != nil {
		settings := &productSettingsHandle{products: products, projects: projects, templates: contentTemplates}
		pages.GET("/products/settings", mw.PageAuthz("/api/product/list"), settings.ProductSettingsPage).Name("admin.product.settings")
		pages.POST("/products/settings/save",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, settings.ProductSettingsSave).Name("admin.product.settingsSave")
		pages.POST("/products/variants/bulk-price",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, productPages.BulkVariantPrice).Name("admin.product.variantsBulkPrice")
		pages.POST("/products/bundle/config",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, productPages.SaveBundleConfig).Name("admin.product.bundleConfig")
		pages.POST("/products/bundle/save",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, productPages.SaveBundle).Name("admin.product.bundleSave")
		pages.POST("/products/variants/synthesize",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, productPages.SynthesizeVariants).Name("admin.product.variantsSynthesize")
		pages.POST("/products/settings/template-bind",
			builtin.CasbinMiddlewareForPath("/api/product/update"), pageview.HTMLFragment, settings.ProductSettingsTemplateBind).Name("admin.product.settingsTemplateBind")
	}
	return productPages
}

func registerProductReadAPI(g *mw.RouteGroup, handle *ProductPageHandle) {
	g.POST("/variant/preview", handle.PreviewVariant)
	g.POST("/seo-score", handle.SeoScore)
	g.POST("/category/seo-score", handle.CategorySeoScore)
	g.POST("/brand/seo-score", handle.BrandSeoScore)
}

func registerProductListPages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/products", mw.PageAuthz("/api/product/list"), productPages.ProductsPage).Name("admin.product.index")

	pages.GET("/products/new", mw.PageAuthzAs("/api/product/create", http.MethodPost), productPages.ProductNewPage).Name("admin.product.new")

	pages.GET("/products/detail", mw.PageAuthz("/api/product/list"), productPages.ProductDetailPage).Name("admin.product.detail")

	pages.GET("/my/products", mw.PageAuthz("/admin/my/products"), productPages.MyProductsPage).Name("admin.product.mine")

	pages.GET("/products/edit", mw.PageAuthzAs("/api/product/update", http.MethodPost), productPages.ProductEditPage).Name("admin.product.edit")

	pages.GET("/products/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/products/assign", http.MethodPost),
		productPages.ProductAssignForm).Name("admin.product.assignForm")

	pages.POST("/products/assign",
		builtin.CasbinMiddlewareForPath("/admin/products/assign"),
		pageview.HTMLFragment, productPages.ProductAssignSave).Name("admin.product.assign")

	pages.GET("/products/seo", mw.PageAuthzAs("/api/product/seo-score", http.MethodPost), productPages.ProductSEOPage).Name("admin.product.seo")

	pages.GET("/products/rating", mw.PageAuthz("/api/product/get"), productPages.ProductRatingPage).Name("admin.product.rating")

	pages.GET("/products/publish-records", mw.PageAuthz("/api/product/list"), productPages.ProductPublishRecordPage).Name("admin.product.publishRecords")

	pages.GET("/products/preview-frame", mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), productPages.ProductPreviewFrame).Name("admin.product.previewFrame")
}

func registerProductTemplatePages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/products/template", mw.PageAuthz("/api/product/get"), productPages.ProductDetailTemplatePage).Name("admin.product.template")

	pages.GET("/products/templates/new", mw.PageAuthzAs("/api/product/detail-template/create", http.MethodPost), productPages.ProductDetailTemplateNewPage).Name("admin.product.templatesNew")

	pages.POST("/products/template/preview", builtin.CasbinMiddlewareForPath("/api/presentation/preview"), productPages.ProductDetailTemplatePreview).Name("admin.product.templatePreview")
}

func registerProductAttributePages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/product-attributes", mw.PageAuthz("/api/product/attribute/list"), productPages.ProductAttributesPage).Name("admin.product.attributes")

	pages.GET("/product-attributes/new",
		mw.PageAuthzAs("/api/product/attribute/create", http.MethodPost), productPages.ProductAttributeNewPage).Name("admin.product.attributesNew")

	pages.GET("/product-attributes/edit",
		mw.PageAuthzAs("/api/product/attribute/update", http.MethodPost), productPages.ProductAttributeEditPage).Name("admin.product.attributesEdit")
}

func registerProductTaxonomyPages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/product-categories", mw.PageAuthz("/api/product/category/list"), productPages.ProductCategoriesPage).Name("admin.product.categories")

	pages.GET("/product-categories/new",
		mw.PageAuthzAs("/api/product/category/create", http.MethodPost), productPages.ProductCategoryNewPage).Name("admin.product.categoriesNew")

	pages.GET("/product-categories/edit",
		mw.PageAuthzAs("/api/product/category/update", http.MethodPost), productPages.ProductCategoryEditPage).Name("admin.product.categoriesEdit")

	pages.GET("/product-brands", mw.PageAuthz("/api/product/brand/list"), productPages.ProductBrandsPage).Name("admin.product.brands")

	pages.GET("/product-brands/new",
		mw.PageAuthzAs("/api/product/brand/create", http.MethodPost), productPages.ProductBrandNewPage).Name("admin.product.brandsNew")

	pages.GET("/product-brands/edit",
		mw.PageAuthzAs("/api/product/brand/update", http.MethodPost), productPages.ProductBrandEditPage).Name("admin.product.brandsEdit")
}

func registerProductTagPages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/product-tags", mw.PageAuthz("/api/product/tag/list"), productPages.ProductTagsPage).Name("admin.product.tags")

	pages.GET("/product-tags/new",
		mw.PageAuthzAs("/api/product/tag/create", http.MethodPost), productPages.ProductTagNewPage).Name("admin.product.tagsNew")

	pages.GET("/product-tags/edit",
		mw.PageAuthzAs("/api/product/tag/update", http.MethodPost), productPages.ProductTagEditPage).Name("admin.product.tagsEdit")
}

func registerProductPricingPages(pages *web.Router, productPages *ProductPageHandle) {
	pages.GET("/product-pricing", mw.PageAuthz("/api/product/list"), productPages.ProductPricingPage).Name("admin.product.pricing")
	pages.GET("/product-pricing/history", mw.PageAuthz("/api/product/list"), productPages.ProductPricingHistoryPage).Name("admin.product.pricingHistory")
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
	Platform   *platform.Platform
	Projects   projectcontract.ProjectReader
	MasterData masterdatacontract.MasterDataService
	Translator l10n.SourceTranslator

	Inventory             ProductInventoryLink
	PurchaseChecker       productcontract.PurchaseChecker
	DependencyInvalidator productcontract.DependencyInvalidator
	Templates             contenttemplatecontract.ContentTemplateService
	Presentations         ProductPresentationLink
	Pages                 ProductPagePort
	Content               contentcontract.ContentService
	Assignables           assignment.Directory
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

// SetSourceTranslator 晚接构建期内容译文读口；本地化服务构造后由组合根注入。
func (m *ProductModule) SetSourceTranslator(t l10n.SourceTranslator) {
	if m == nil {
		return
	}
	m.Service.SetSourceTranslator(t)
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
		Inventory:              d.Inventory,
		InventoryService:       d.Inventory,
		Availability:           d.Inventory,
		PurchaseChecker:        d.PurchaseChecker,
		DependencyInvalidator:  d.DependencyInvalidator,
		WarehouseOptions:       productinventory.New(d.Inventory),
		EntityTemplate:         producttemplates.New(d.Templates),
		DetailTemplate:         productdetail.New(d.Templates, d.Presentations, d.Presentations),
		PublishAttempt:         productpublish.NewWithAttempts(d.Presentations),
		I18nStaleMarker:        d.Pages,
		ArchiveInstanceEnsurer: d.Presentations,
		PublishedEntityLocator: d.Presentations,
	})
}

// Setup 挂载 product 的 API、后台页面与翻译入口。
func (m *ProductModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupProductRoutes(p.API, p.Router, p.Registry, m.Service, m.Service,
		m.templates, m.presentations, m.projects)
	setupProductPages(p.AdminPages, p.API, m.Service, m.Service,
		m.templates, m.presentations, m.pages, m.content, m.assignables, p.DB, m.projects, m.l10n)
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
