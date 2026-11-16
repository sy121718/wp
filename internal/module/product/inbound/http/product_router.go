package producthttp

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
	inventoryoutbound "go_wp/internal/module/product/outbound/inventory"
	publishrecordoutbound "go_wp/internal/module/product/outbound/publishrecord"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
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

// SetupProductRoutes 装配商品模块：审计变更属于必需依赖，随构造一起给齐；
// 发布相关的 setter 仍是装配期的接线点，由 routers 侧按模块就绪顺序接。
func SetupProductRoutes(rg *mw.RouteGroup, db *gorm.DB, project projectcontract.ProjectService,
	changes masterdatacontract.MasterDataService) (productcontract.ProductService, productcontract.ProductPageReader, *ProductHandle) {
	svc := productservice.NewService(productmodel.NewModel(db), project, changes)
	svc.SetContentStore(i18n.NewDBContentStore(db))
	handle := NewProductHandle(svc)

	g := rg.Group("/product")

	registerProductCoreAPI(g, handle)
	registerProductDetailTemplateAPI(g, handle)
	registerProductAttributeAPI(g, handle)
	registerProductTaxonomyAPI(g, handle)
	registerProductTagAPI(g, handle)
	registerProductPricingAPI(g, handle)
	registerProductPublishHistoryAPI(g, NewPublishAttemptHandle(svc))
	return svc, svc, handle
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
