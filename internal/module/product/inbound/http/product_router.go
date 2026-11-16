package producthttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go_wp/internal/middleware/builtin"
	aicontract "go_wp/internal/module/ai/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	ordercontract "go_wp/internal/module/order/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmcp "go_wp/internal/module/product/inbound/mcp"
	productmodel "go_wp/internal/module/product/model"
	inventoryoutbound "go_wp/internal/module/product/outbound/inventory"
	publishrecordoutbound "go_wp/internal/module/product/outbound/publishrecord"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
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

func init() {
	wiring.Register[productcontract.ProductService](productcontract.CapProductService, SetupProductRoutes)
}

// SetupProductRoutes 是商品模块唯一入口：构造服务与写入口句柄、挂 API / 公开面、
// 登记实体类型与集合源、注册商品工具、起依赖事件消费循环，交出商品能力。
//
// 主数据变更记录是构造型依赖（主数据在本模块之前装配）；库存的可用量、库存
// service 与库存读模型，采购侧的购买事实，发布管线的依赖失效扇出，自动发布的
// 详情模板模式都是注入型依赖，延迟到 Resolve 阶段接线。
func SetupProductRoutes(caps *wiring.Caps) productcontract.ProductService {
	db := wiring.DB(caps)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	changes := wiring.Must[masterdatacontract.MasterDataService](caps, masterdatacontract.CapMasterDataService)

	svc := productservice.NewService(productmodel.NewModel(db), projects, changes)
	svc.SetContentStore(i18n.NewDBContentStore(db))
	var products productcontract.ProductService = svc
	handle := NewProductHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/product")

	registerProductCoreAPI(g, handle)
	registerProductDetailTemplateAPI(g, handle)
	registerProductAttributeAPI(g, handle)
	registerProductTaxonomyAPI(g, handle)
	registerProductTagAPI(g, handle)
	registerProductPricingAPI(g, handle)
	registerProductPublishHistoryAPI(g, NewPublishAttemptHandle(svc))

	caps.Provide(productcontract.CapProductService, products)

	mountPublicProductRoutes(caps, products)
	registerEntitySources(caps, products)
	registerCatalogTools(caps, products)
	registerTaxonomyTools(caps, products)
	startOutboxWorker(caps, products)

	wireInventoryPorts(caps, products)
	wirePublishPorts(caps, products, handle)
	mountProductPages(caps, products, svc, handle, projects)

	return products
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

func SetupProductPages(reg *mw.Registry, pages *gin.RouterGroup, api *mw.RouteGroup, writeHandle *ProductHandle,
	products productcontract.ProductService,
	reader productcontract.ProductPageReader,
	projects projectcontract.ProjectService,
	contentTemplates contenttemplatecontract.ContentTemplateService,
	presentations presentationcontract.PresentationService,
	inventories inventorycontract.InventoryService,
	pageSvc pagecontract.PageService,
	contentSvc contentcontract.ContentService) *ProductPageHandle {
	if pages == nil {
		return nil
	}

	productPages := NewProductPageHandle(products, reader)

	productPages.SetDetailTemplateDeps(contentTemplates, presentations)

	productPages.SetInventoryDeps(inventories)

	productPages.SetDetailTemplateModePort(presentations)

	productPages.SetPublishRecordDeps(presentations)

	writeHandle.SetDetailTemplateWriteDeps(productservice.DetailTemplateDeps{
		Templates: contentTemplates, Instances: presentations, Products: products, Projects: projects,
	})

	productPages.SetSeoTitleSources(pageSvc, contentSvc)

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

func SetupProductTranslationRoutes(apiRoot *mw.RouteGroup, reg *mw.Registry, adminPages *gin.RouterGroup,
	products productcontract.ProductService, pages pagecontract.PageService,
	instances ProductTranslationInstancePort) *ProductTranslationHandle {
	handle := NewProductTranslationHandle(products, pages, instances)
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

	warehouses      productcontract.WarehouseOptionsPort
	entityTemplates productcontract.EntityTemplatePort

	seoPages    pagecontract.PageService
	seoContents contentcontract.ContentService
}

func (h *ProductPageHandle) SetPublishRecordDeps(attempts presentationcontract.PublishAttemptPort) {
	port := publishrecordoutbound.NewWithAttempts(attempts)
	if wiring, ok := h.products.(productPagePortWiring); ok {
		wiring.SetPublishAttemptPort(port)
	}
}

type productPagePortWiring interface {
	SetWarehouseOptionsPort(productcontract.WarehouseOptionsPort)
	SetEntityTemplatePort(productcontract.EntityTemplatePort)
	SetDetailTemplatePort(productcontract.DetailTemplatePort)

	SetPublishAttemptPort(productcontract.PublishAttemptReader)
}

func NewProductPageHandle(products productcontract.ProductService, reader productcontract.ProductPageReader) *ProductPageHandle {
	return &ProductPageHandle{products: products, reader: reader}
}

func (h *ProductPageHandle) SetInventoryDeps(inventory inventorycontract.InventoryService) {
	port := inventoryoutbound.New(inventory)
	h.warehouses = port
	if wiring, ok := h.products.(productPagePortWiring); ok {
		wiring.SetWarehouseOptionsPort(port)
	}
}

type ProductHandle struct {
	svc          productcontract.ProductService
	templateDeps productservice.DetailTemplateDeps
	modePort     presentationcontract.DetailTemplateModePort
}

func NewProductHandle(svc productcontract.ProductService) *ProductHandle {
	return &ProductHandle{svc: svc}
}

func SetupProductOptionsRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicProductOptionsReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/product/options", builtin.RequestRateLimitMiddleware(90, time.Minute), (&ProductOptionsHandle{svc: svc}).Get)
}

// mountPublicProductRoutes 挂访客面：商品详情变体、公开目录、选项清单。
func mountPublicProductRoutes(caps *wiring.Caps, svc productcontract.ProductService) {
	reg := wiring.RouteRegistry(caps)
	router := wiring.Router(caps)
	SetupProductPublicRoutes(reg, router, svc)
	SetupProductCatalogRoutes(reg, router, svc)
	SetupProductOptionsRoutes(reg, router, svc)
}

// registerEntitySources 商品既是构建期实体源（实体字段供模板与自动发布读取），也是集合源。
func registerEntitySources(caps *wiring.Caps, svc productcontract.ProductService) {
	if err := svc.RegisterEntityTypes(wiring.Must[core.EntitySourceRegistry](caps, contentcontract.CapEntitySourceRegistry)); err != nil {
		panic("商品实体类型注册失败: " + err.Error())
	}
	provider, ok := svc.(core.CollectionSourceProvider)
	if !ok {
		panic("商品模块未实现集合源契约（CollectionResolver + CollectionSchemaProvider）")
	}
	if err := wiring.Must[core.CollectionRegistry](caps, contentcontract.CapCollectionRegistry).Register(provider); err != nil {
		panic("商品集合源注册失败: " + err.Error())
	}
}

// registerCatalogTools 注册商品查询 / 写 / 变体写工具。写工具的幂等存储由 ai 模块交出。
func registerCatalogTools(caps *wiring.Caps, svc productcontract.ProductService) {
	store := wiring.Must[mcp.IdempotencyStore](caps, aicontract.CapIdempotencyStore)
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
	} else if err := wiring.Tools(caps).RegisterAll(productTools...); err != nil {
		panic("商品工具注册失败：" + err.Error())
	}

	variantWriter, ok := svc.(productmcp.VariantWriter)
	if !ok {
		panic("商品模块未实现变体写工具所需的三个方法，装配缺陷")
	}
	if variantTools, err := productmcp.VariantWriteTools(variantWriter); err != nil {
		panic("商品变体写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(variantTools...); err != nil {
		panic("商品变体写工具注册失败：" + err.Error())
	}
}

// registerTaxonomyTools 注册分类维度（清单 + 写）与属性写工具。
func registerTaxonomyTools(caps *wiring.Caps, svc productcontract.ProductService) {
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
	} else if err := wiring.Tools(caps).RegisterAll(taxonomyTools...); err != nil {
		panic("分类维度清单工具注册失败：" + err.Error())
	}
	if taxonomyWriteTools, err := productmcp.TaxonomyWriteTools(taxonomyWriter); err != nil {
		panic("分类维度写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(taxonomyWriteTools...); err != nil {
		panic("分类维度写工具注册失败：" + err.Error())
	}

	attributeWriter, ok := svc.(productmcp.AttributeWriter)
	if !ok {
		panic("商品模块未实现属性写工具所需的四个方法，装配缺陷")
	}
	if attributeTools, err := productmcp.AttributeTools(attributeWriter); err != nil {
		panic("属性工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(attributeTools...); err != nil {
		panic("属性工具注册失败：" + err.Error())
	}
}

// startOutboxWorker 起依赖事件消费：商品内容变更写进 outbox，由这个循环异步派发失效。
func startOutboxWorker(caps *wiring.Caps, svc productcontract.ProductService) {
	starter, ok := svc.(interface {
		StartOutboxWorker(ctx context.Context, interval time.Duration) func()
	})
	if !ok {
		panic("商品模块未提供依赖事件消费入口（StartOutboxWorker）")
	}
	caps.AddTasks(lifecycle.BackgroundTask{Name: "product.outbox", Start: func(ctx context.Context) func() {
		return starter.StartOutboxWorker(ctx, 0)
	}})
}

// wireInventoryPorts 延迟接线库存：下单占用 / 释放（必需）、库存读模型（必需）、可售量（必需）。
func wireInventoryPorts(caps *wiring.Caps, svc productcontract.ProductService) {
	wiring.Require[inventorycontract.ProductStockPort](caps, inventorycontract.CapInventoryService,
		"商品下单占用与释放库存", func(port inventorycontract.ProductStockPort) error {
			setter, ok := svc.(interface {
				SetInventoryService(inventorycontract.ProductStockPort)
			})
			if !ok {
				return errors.New("商品模块未提供库存 service 注入点（SetInventoryService）")
			}
			setter.SetInventoryService(port)
			return nil
		})

	wiring.Require[inventorycontract.ProductStockReader](caps, inventorycontract.CapProductStockReader,
		"变体删除与库存行事实需要库存读模型", func(reader inventorycontract.ProductStockReader) error {
			setter, ok := svc.(interface {
				SetInventory(inventorycontract.ProductStockReader)
			})
			if !ok {
				return errors.New("商品模块未提供库存 reader 注入点（SetInventory）")
			}
			setter.SetInventory(reader)
			return nil
		})

	wiring.Require[productcontract.VariantAvailabilityPort](caps, inventorycontract.CapInventoryService,
		"商品详情可售量来自库存", func(port productcontract.VariantAvailabilityPort) error {
			setter, ok := svc.(interface {
				SetAvailabilityPort(productcontract.VariantAvailabilityPort)
			})
			if !ok {
				return errors.New("商品模块未提供可用量端口注入点（SetAvailabilityPort）")
			}
			setter.SetAvailabilityPort(port)
			return nil
		})
}

// wirePublishPorts 延迟接线购买事实（可选）、详情模板模式与依赖失效扇出。
func wirePublishPorts(caps *wiring.Caps, svc productcontract.ProductService, handle *ProductHandle) {
	// 购买事实：「评论必须买过」这条规则的事实来源（可选，缺了只退化为不校验）。
	wiring.Opt[productcontract.PurchaseChecker](caps, ordercontract.CapOrderService,
		"商品评论的「必须买过」校验", func(checker productcontract.PurchaseChecker) error {
			setter, ok := svc.(interface {
				SetPurchaseChecker(productcontract.PurchaseChecker)
			})
			if !ok {
				return errors.New("商品模块未提供购买事实校验注入点（SetPurchaseChecker）")
			}
			setter.SetPurchaseChecker(checker)
			return nil
		})

	// 详情模板模式：商品详情页按页面 / 自动发布实例的模板模式出图（必需）。
	wiring.Require[presentationcontract.DetailTemplateModePort](caps, presentationcontract.CapPresentationService,
		"商品详情页需要自动发布的详情模板模式", func(port presentationcontract.DetailTemplateModePort) error {
			handle.SetDetailTemplateModePort(port)
			return nil
		})

	// 依赖失效扇出：商品内容变更标记引用它的页面与实例待重建（平台能力，必需）。
	wiring.Require[productcontract.DependencyInvalidator](caps, wiring.KeyPublishFanout,
		"商品内容变更标记依赖页面与实例待重建", func(invalidator productcontract.DependencyInvalidator) error {
			setter, ok := svc.(interface {
				SetDependencyInvalidator(productcontract.DependencyInvalidator)
			})
			if !ok {
				return errors.New("商品模块未提供依赖失效端口注入点（SetDependencyInvalidator）")
			}
			setter.SetDependencyInvalidator(invalidator)
			return nil
		})
}

// mountProductPages 后台页面组：模板 / 实例 / 库存 / 内容四份契约齐了才挂。
func mountProductPages(caps *wiring.Caps, svc productcontract.ProductService,
	reader productcontract.ProductPageReader, handle *ProductHandle, projects projectcontract.ProjectService) {
	wiring.Require[pagecontract.PageService](caps, pagecontract.CapPageService,
		"商品后台页面组需要模板 / 实例 / 库存 / 内容", func(pages pagecontract.PageService) error {
			templates, ok := wiring.Try[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService)
			if !ok {
				return errors.New("缺少 contenttemplate.ContentTemplateService：商品后台页面组无法挂载")
			}
			instances, ok := wiring.Try[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
			if !ok {
				return errors.New("缺少 presentation.PresentationService：商品后台页面组无法挂载")
			}
			inventories, ok := wiring.Try[inventorycontract.InventoryService](caps, inventorycontract.CapInventoryService)
			if !ok {
				return errors.New("缺少 inventory.InventoryService：商品后台页面组无法挂载")
			}
			contents, ok := wiring.Try[contentcontract.ContentService](caps, contentcontract.CapContentService)
			if !ok {
				return errors.New("缺少 content.ContentService：商品后台页面组无法挂载")
			}
			SetupProductPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), wiring.AuthorizedAPI(caps),
				handle, svc, reader, projects, templates, instances, inventories, pages, contents)
			SetupProductTranslationRoutes(wiring.AuthorizedAPI(caps), wiring.RouteRegistry(caps), wiring.AdminPages(caps),
				svc, pages, instances)
			return nil
		})
}
