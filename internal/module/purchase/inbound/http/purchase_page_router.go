package purchasehttp

import (
	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

const (
	SourcesPageTemplate = "admin/purchase/sources.html"

	PurchasesPageTemplate = "admin/purchase/purchases.html"
)

var pageCatalogConsumers []variantCatalogConsumer

type variantCatalogConsumer interface {
	setVariantCatalog(catalog purchasecontract.VariantCatalog)
}

func SetVariantCatalog(catalog purchasecontract.VariantCatalog) {
	for _, consumer := range pageCatalogConsumers {
		consumer.setVariantCatalog(catalog)
	}
}

func SetupPurchasePages(reg *mw.Registry, pages *gin.RouterGroup, svc purchasecontract.PurchaseService,
	stock purchasecontract.StockPort, project projectcontract.ProjectService) {
	if pages == nil {
		return
	}

	sourcePages := NewSourcePageHandle(svc, project)
	purchases := NewPurchasePageHandle(svc, stock, project)
	pageCatalogConsumers = append(pageCatalogConsumers, purchases)

	pages.GET("/inventory/sources", mw.PageAuthz("/api/inventory/source/list"),
		pageview.Slot(SourcesPageTemplate, pageview.RenderPage), sourcePages.SourcesPage)

	pages.POST("/inventory/sources/create", builtin.CasbinMiddlewareForPath("/api/inventory/source/create"), pageview.HTMLFragment, sourcePages.SourceCreate)

	pages.POST("/inventory/sources/update", builtin.CasbinMiddlewareForPath("/api/inventory/source/update"), pageview.HTMLFragment, sourcePages.SourceUpdate)

	pages.POST("/inventory/sources/delete", builtin.CasbinMiddlewareForPath("/api/inventory/source/delete"), pageview.HTMLFragment, sourcePages.SourceDelete)

	pages.POST("/inventory/sources/bulk-delete", builtin.CasbinMiddlewareForPath("/api/inventory/source/delete"), pageview.HTMLFragment, sourcePages.SourcesBulkDelete)

	pages.GET("/inventory/purchases", mw.PageAuthz("/api/inventory/purchase/list"),
		pageview.Slot(PurchasesPageTemplate, pageview.RenderPage), purchases.PurchasesPage)

	pages.POST("/inventory/purchases/create", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/create"), pageview.HTMLFragment, purchases.PurchaseCreate)

	pages.POST("/inventory/purchases/update", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchaseUpdate)

	pages.POST("/inventory/purchases/receipt", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/receipt"), pageview.HTMLFragment, purchases.PurchaseReceipt)

	pages.POST("/inventory/purchases/production", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/production"), pageview.HTMLFragment, purchases.PurchaseProduction)

	pages.POST("/inventory/purchases/finish", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchaseFinish)

	pages.POST("/inventory/purchases/cancel", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchaseCancel)

	pages.POST("/inventory/purchases/place", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchasePlace)

	pages.POST("/inventory/purchases/exception", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchaseException)

	pages.POST("/inventory/purchases/resume", builtin.CasbinMiddlewareForPath("/api/inventory/purchase/update"), pageview.HTMLFragment, purchases.PurchaseResume)

}
