package inventoryhttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/config"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymodel "go_wp/internal/module/inventory/model"
	inventoryservice "go_wp/internal/module/inventory/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

type productCatalogConsumer interface {
	setProductCatalog(products productcontract.VariantOptionsReader)
}

var pageCatalogConsumers []productCatalogConsumer

func SetProductCatalog(products productcontract.ProductService) {

	catalog, ok := products.(productcontract.VariantOptionsReader)
	if !ok {
		panic("inventory.SetProductCatalog: 商品契约未实现 VariantOptionsReader（两处接口不同步）")
	}
	for _, consumer := range pageCatalogConsumers {
		consumer.setProductCatalog(catalog)
	}
}

func SetupInventoryRoutes(rg *mw.RouteGroup, pages *gin.RouterGroup, db *gorm.DB,
	project projectcontract.ProjectService) inventorycontract.InventoryService {
	svc := inventoryservice.NewService(inventorymodel.NewModel(db), project)

	if v, err := config.GetViper(); err == nil && v != nil {
		svc.SetCipherSecret(v.GetString("app.secret"))
	}
	handle := NewHandle(svc)

	g := rg.Group("/inventory")

	g.GET("/warehouse/list", handle.ListWarehouses)
	g.GET("/warehouse/get", handle.GetWarehouse)
	g.POST("/warehouse/create", handle.CreateWarehouse)
	g.POST("/warehouse/update", handle.UpdateWarehouse)
	g.POST("/warehouse/delete", handle.DeleteWarehouse)

	g.GET("/stock/list", handle.ListStocks)
	g.GET("/stock/sku", handle.ListStocksBySKU)
	g.GET("/stock/get", handle.GetStock)
	g.POST("/stock/ensure", handle.EnsureStock)

	g.GET("/stock/alert", handle.StockAlert)

	g.POST("/stock/change", handle.ChangeStock)
	g.POST("/stock/deduct", handle.DeductStock)
	g.GET("/movement/list", handle.ListMovements)
	g.GET("/reason/list", handle.ListReasons)
	g.POST("/reason/create", handle.CreateReason)
	g.POST("/reason/update", handle.UpdateReason)

	transferPages := NewInventoryTransferPageHandle(svc, project, nil)
	tg := rg.Group("/inventory/transfer")
	tg.GET("/list", transferPages.InventoryTransferListJSON)
	tg.GET("/get", transferPages.InventoryTransferDetail)

	tg.GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.POST("/create", pageview.HTMLFragment, transferPages.CreateTransfer)
	tg.POST("/approve", pageview.HTMLFragment, transferPages.ApproveTransfer)
	tg.POST("/reject", pageview.HTMLFragment, transferPages.RejectTransfer)
	tg.POST("/ship", pageview.HTMLFragment, transferPages.ShipTransfer)
	tg.POST("/receive", pageview.HTMLFragment, transferPages.ReceiveTransfer)
	tg.POST("/cancel", pageview.HTMLFragment, transferPages.CancelTransfer)

	SetupInventoryPages(rg.Registry(), pages, svc, project)

	return svc
}
