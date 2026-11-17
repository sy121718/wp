package producthttp

import (
	"context"
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmcp "go_wp/internal/module/product/inbound/mcp"
	producttemplates "go_wp/internal/module/product/outbound/contenttemplate"
	productdetail "go_wp/internal/module/product/outbound/detailtemplate"
	productinventory "go_wp/internal/module/product/outbound/inventory"
	productpublish "go_wp/internal/module/product/outbound/publishrecord"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	ProductListPageTemplate    = "admin/product/products.html"
	ProductNewPageTemplate     = "admin/product/products_new.html"
	ProductEditPageTemplate    = "admin/product/product_edit.html"
	ProductDetailPageTemplate  = "admin/product/product_detail.html"
	ProductPricingPageTemplate = "admin/product/product_pricing.html"

	ProductPublishRecordPageTemplate  = "admin/product/product_publish_records.html"
	ProductDetailTemplatePageTemplate = "admin/product/product_detail_template.html"
	ProductAttributesPageTemplate     = "admin/product/product_attributes.html"
	ProductCategoriesPageTemplate     = "admin/product/product_categories.html"
	ProductBrandsPageTemplate         = "admin/product/product_brands.html"
	ProductTagsPageTemplate           = "admin/product/product_tags.html"
	ProductTranslationsPageTemplate   = "admin/product/product_translations.html"
)

// SetupProductRoutes 挂商品 API 与访客公开面。
//
// Service 由应用启动层构造并按契约交出；这里只建写入口句柄、挂路由。详情模板
// 写入口的依赖（内容模板 / 自动发布实例 / 工程）也由启动层按构造参数传入。
func SetupProductRoutes(api *mw.RouteGroup, router *gin.Engine, registry *mw.Registry,
	svc productcontract.ProductService, reader productcontract.ProductPageReader,
	contentTemplates contenttemplatecontract.ContentTemplateService,
	presentations presentationcontract.PresentationService,
	projects projectcontract.ProjectService) *ProductHandle {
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
	registerProductPublishHistoryAPI(g, NewPublishAttemptHandle(reader))

	SetupProductPublicRoutes(registry, router, svc)
	SetupProductCatalogRoutes(registry, router, svc)
	SetupProductOptionsRoutes(registry, router, svc)
	return handle
}

func SetupProductPublicRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicVariantReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/variants", builtin.RequestRateLimitMiddleware(90, time.Minute), NewProductPublicHandle(svc).Variants)
}

func SetupProductCatalogRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicCatalogReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/catalog", builtin.RequestRateLimitMiddleware(90, time.Minute), NewProductCatalogHandle(svc).List)
}

func registerProductPublishHistoryAPI(g *mw.RouteGroup, handle *PublishAttemptHandle) {
	g.GET("/publish-attempts", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.ProductPublishAttempts)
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

	g.POST("/rating/add", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.AddRating)
	g.POST("/rating/delete", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.DeleteRating)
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
	g.POST("/pricing/preview", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.PreviewPricing)
	g.POST("/pricing/apply", pageview.HTMLFragment, handle.ApplyPricing)

	g.POST("/bulk-pricing", pageview.HTMLFragment, handle.BulkPricing)
	g.GET("/pricing/history", handle.ListPriceAdjustments)
	g.GET("/pricing/adjustment", handle.GetPriceAdjustment)
}

func SetupProductPages(reg *mw.Registry, pages *gin.RouterGroup, api *mw.RouteGroup,
	products productcontract.ProductService,
	reader productcontract.ProductPageReader,
	contentTemplates contenttemplatecontract.ContentTemplateService,
	presentations presentationcontract.PresentationService,
	pageSvc pagecontract.PageService,
	contentSvc contentcontract.ContentService) *ProductPageHandle {
	if pages == nil {
		return nil
	}

	productPages := NewProductPageHandle(products, reader, contentTemplates,
		presentations, presentations, pageSvc, contentSvc)

	registerProductReadAPI(api.Group("/product"), productPages)
	registerProductListPages(reg, pages, productPages)
	registerProductTemplatePages(reg, pages, productPages)
	registerProductAttributePages(reg, pages, productPages)
	registerProductTaxonomyPages(reg, pages, productPages)
	registerProductTagPages(reg, pages, productPages)
	registerProductPricingPages(reg, pages, productPages)
	return productPages
}

func registerProductReadAPI(g *mw.RouteGroup, handle *ProductPageHandle) {
	g.POST("/variant/preview", handle.PreviewVariant)
	g.POST("/seo-score", handle.SeoScore)
	g.POST("/category/seo-score", handle.CategorySeoScore)
	g.POST("/brand/seo-score", handle.BrandSeoScore)
}

func registerProductListPages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/products", mw.PageAuthz("/api/product/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductsPage)

	pages.GET("/products/new", mw.PageAuthzAs("/api/product/create", http.MethodPost), pageview.UseRenderer(pageview.RenderPage), productPages.ProductNewPage)

	pages.GET("/products/detail", mw.PageAuthz("/api/product/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductDetailPage)

	pages.GET("/products/edit", mw.PageAuthzAs("/api/product/update", http.MethodPost), pageview.UseRenderer(pageview.RenderPage), productPages.ProductEditPage)

	pages.GET("/products/publish-records", mw.PageAuthz("/api/product/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductPublishRecordPage)

	pages.GET("/products/preview-frame", mw.PageAuthzAs("/api/presentation/preview", http.MethodPost), productPages.ProductPreviewFrame)

}

func registerProductTemplatePages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/products/template", mw.PageAuthz("/api/product/get"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductDetailTemplatePage)

	pages.POST("/products/template/preview", builtin.CasbinMiddlewareForPath("/api/presentation/preview"), productPages.ProductDetailTemplatePreview)

}

func registerProductAttributePages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/product-attributes", mw.PageAuthz("/api/product/attribute/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductAttributesPage)

}

func registerProductTaxonomyPages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/product-categories", mw.PageAuthz("/api/product/category/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductCategoriesPage)

	pages.GET("/product-brands", mw.PageAuthz("/api/product/brand/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductBrandsPage)

}

func registerProductTagPages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/product-tags", mw.PageAuthz("/api/product/tag/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductTagsPage)

}

func registerProductPricingPages(reg *mw.Registry, pages *gin.RouterGroup, productPages *ProductPageHandle) {

	pages.GET("/product-pricing", mw.PageAuthz("/api/product/list"), pageview.UseRenderer(pageview.RenderPage), productPages.ProductPricingPage)

}

func SetupProductTranslationRoutes(apiRoot *mw.RouteGroup, adminPages *gin.RouterGroup,
	products productcontract.ProductService) *ProductTranslationHandle {
	handle := NewProductTranslationHandle(products)
	adminPages.GET("/products/translations", mw.PageAuthz("/api/product/list"), pageview.UseRenderer(pageview.RenderPage), handle.ProductTranslations)

	apiRoot.Group("/product").POST("/translations/save", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderPage), handle.SaveProductTranslations)
	return handle
}

const variantSelectionPrefix = "attr:"

type ProductPageHandle struct {
	products productcontract.ProductService

	reader productcontract.ProductPageReader

	templates contenttemplatecontract.ContentTemplateService
	instances ProductDetailTemplatePort

	modePort ProductDetailTemplateModePort

	seoPages    pagecontract.PageService
	seoContents contentcontract.ContentService
}

// NewProductPageHandle 交出商品后台页面句柄：渲染所需的跨模块端口全部是构造实参，
// 句柄不再接受运行期注入；商品 service 的端口回填由应用启动层直接对它做。
func NewProductPageHandle(products productcontract.ProductService,
	reader productcontract.ProductPageReader,
	templates contenttemplatecontract.ContentTemplateService,
	instances ProductDetailTemplatePort,
	modePort ProductDetailTemplateModePort,
	seoPages pagecontract.PageService,
	seoContents contentcontract.ContentService) *ProductPageHandle {
	return &ProductPageHandle{
		products: products, reader: reader,
		templates: templates, instances: instances, modePort: modePort,
		seoPages: seoPages, seoContents: seoContents,
	}
}

type ProductHandle struct {
	svc          productcontract.ProductService
	templateDeps productservice.DetailTemplateDeps
	modePort     presentationcontract.DetailTemplateModePort
}

func NewProductHandle(svc productcontract.ProductService, deps productservice.DetailTemplateDeps,
	modePort presentationcontract.DetailTemplateModePort) *ProductHandle {
	return &ProductHandle{svc: svc, templateDeps: deps, modePort: modePort}
}

func SetupProductOptionsRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicProductOptionsReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/options", builtin.RequestRateLimitMiddleware(90, time.Minute), (&ProductOptionsHandle{svc: svc}).Get)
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

// ProductBackgroundTasks 交出商品的后台循环。
//
// outbox 消费依赖失效事件：应用启动层必须把它排在任务列表末尾启动，保证其它
// 模块的失效来源都已就绪。
func ProductBackgroundTasks(svc productcontract.ProductService) []lifecycle.BackgroundTask {
	starter, ok := svc.(interface {
		StartOutboxWorker(ctx context.Context, interval time.Duration) func()
	})
	if !ok {
		panic("商品模块未提供依赖事件消费入口（StartOutboxWorker）")
	}
	return []lifecycle.BackgroundTask{{
		Name: "product.outbox",
		Start: func(ctx context.Context) func() {
			return starter.StartOutboxWorker(ctx, 0)
		},
	}}
}

// ProductConfig 是 product 模块构造自身所需的依赖。
type ProductConfig struct {
	DB *gorm.DB

	Projects     projectcontract.ProjectService
	MasterData   masterdatacontract.MasterDataService
	ContentStore i18n.ContentStore
}

// ProductModule 是 product 模块的装配结果：Service 供其他模块共享。
type ProductModule struct {
	Service *productservice.Service

	db    *gorm.DB
	tasks []lifecycle.BackgroundTask
}

// NewProductModule 构造 product 服务；晚接端口由 Link 在依赖就位后接入。
func NewProductModule(c ProductConfig) *ProductModule {
	svc := productservice.NewService(c.DB, c.Projects, c.MasterData, c.ContentStore)
	return &ProductModule{Service: svc, db: c.DB, tasks: ProductBackgroundTasks(svc)}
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

// ProductLinkDeps 是组合根交给商品模块的共享能力；
// 模块内部把库存、内容模板与展示实例适配成商品端口。
type ProductLinkDeps struct {
	Inventory             ProductInventoryLink
	PurchaseChecker       productcontract.PurchaseChecker
	DependencyInvalidator productcontract.DependencyInvalidator
	Templates             contenttemplatecontract.ContentTemplateService
	Presentations         ProductPresentationLink
	PublishedPages        pagecontract.PageService
	TranslationStore      productservice.ProductTranslationStorePort
}

// Link 接齐 product 的晚接端口；组合根可以分批调用。
func (m *ProductModule) Link(d ProductLinkDeps) {
	store := d.TranslationStore
	if store == nil {
		store = i18n.NewContentWriter(m.db)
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
		TranslationStore:       store,
		TranslationInstances:   d.Presentations,
		I18nStaleMarker:        d.PublishedPages,
		ArchiveInstanceEnsurer: d.Presentations,
		PublishedEntityLocator: d.Presentations,
	})
}

// ProductSetupDeps 是挂载 product 入口时需要的平台句柄与页面读口。
type ProductSetupDeps struct {
	*platform.Platform

	Projects      projectcontract.ProjectService
	Templates     contenttemplatecontract.ContentTemplateService
	Presentations presentationcontract.PresentationService
	Pages         pagecontract.PageService
	Content       contentcontract.ContentService
}

// Setup 挂载 product 的 API、后台页面与翻译入口。
func (m *ProductModule) Setup(d ProductSetupDeps) {
	SetupProductRoutes(d.API, d.Router, d.Registry, m.Service, m.Service,
		d.Templates, d.Presentations, d.Projects)
	SetupProductPages(d.Registry, d.AdminPages, d.API, m.Service, m.Service,
		d.Templates, d.Presentations, d.Pages, d.Content)
	SetupProductTranslationRoutes(d.API, d.AdminPages, m.Service)
	if d.Tools != nil {
		m.RegisterTools(d.Tools, d.Idem)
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
