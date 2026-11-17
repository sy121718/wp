package inventoryhttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymcp "go_wp/internal/module/inventory/inbound/mcp"
	inventoryservice "go_wp/internal/module/inventory/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupInventoryRoutes 把库存 API 挂到给定路由组上。
//
// Service 由应用启动层构造：数据库、工程契约与跨模块端口都在启动层给齐；这里只建
// 句柄、挂路由，不构造 service、不取容器、不做跨模块接线。
func SetupInventoryRoutes(api *mw.RouteGroup, svc inventorycontract.InventoryService,
	project projectcontract.ProjectService) {
	if api == nil || svc == nil {
		return
	}

	handle := NewHandle(svc)

	g := api.Group("/inventory")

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
	tg := api.Group("/inventory/transfer")
	tg.GET("/list", transferPages.InventoryTransferListJSON)
	tg.GET("/get", transferPages.InventoryTransferDetail)

	tg.GET("/stock-options", transferPages.InventoryTransferStockOptions)
	tg.POST("/create", pageview.HTMLFragment, transferPages.CreateTransfer)
	tg.POST("/approve", pageview.HTMLFragment, transferPages.ApproveTransfer)
	tg.POST("/reject", pageview.HTMLFragment, transferPages.RejectTransfer)
	tg.POST("/ship", pageview.HTMLFragment, transferPages.ShipTransfer)
	tg.POST("/receive", pageview.HTMLFragment, transferPages.ReceiveTransfer)
	tg.POST("/cancel", pageview.HTMLFragment, transferPages.CancelTransfer)
}

// RegisterInventoryTools 注册库存工具：查询 / 变动原因 / 写工具。
// 写工具的幂等存储由应用启动层交出。
func RegisterInventoryTools(tools *mcp.Registry, idem mcp.IdempotencyStore,
	svc inventorycontract.InventoryService) {
	if tools == nil || svc == nil {
		return
	}
	if stockTools, err := inventorymcp.Tools(svc); err != nil {
		panic("库存工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(stockTools...); err != nil {
		panic("库存工具注册失败：" + err.Error())
	}

	stockWriter, ok := svc.(inventorycontract.StockWriter)
	if !ok {
		panic("库存模块未实现写工具所需的 ChangeStock，装配缺陷")
	}
	if stockWriteTools, err := inventorymcp.WriteTools(stockWriter, svc, idem); err != nil {
		panic("库存写工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(stockWriteTools...); err != nil {
		panic("库存写工具注册失败：" + err.Error())
	}

	reasonWriter, ok := svc.(inventorycontract.ReasonWriter)
	if !ok {
		panic("库存模块未实现写工具所需的变动原因能力，装配缺陷")
	}
	if reasonTools, err := inventorymcp.ReasonTools(reasonWriter); err != nil {
		panic("变动原因工具装配失败：" + err.Error())
	} else if err := tools.RegisterAll(reasonTools...); err != nil {
		panic("变动原因工具注册失败：" + err.Error())
	}
}

// InventoryConfig 是 inventory 模块构造自身所需的依赖。
type InventoryConfig struct {
	DB *gorm.DB

	Projects     projectcontract.ProjectService
	CipherSecret string
	Attachments  inventorycontract.AttachmentResolver
}

// InventoryModule 是 inventory 模块的装配结果：Service 供其他模块共享。
type InventoryModule struct {
	Service *inventoryservice.Service
}

// NewInventoryModule 构造 inventory 服务；商品侧端口由 Link 在商品就位后接入。
func NewInventoryModule(c InventoryConfig) *InventoryModule {
	return &InventoryModule{
		Service: inventoryservice.NewService(c.DB, c.Projects, c.CipherSecret, c.Attachments),
	}
}

// Link 接齐 inventory 的晚接端口。
func (m *InventoryModule) Link(d inventoryservice.InventoryLinkDeps) {
	m.Service.Link(d)
}

// InventorySetupDeps 是挂载 inventory 入口时需要的平台句柄与页面读口。
type InventorySetupDeps struct {
	API        *mw.RouteGroup
	Registry   *mw.Registry
	AdminPages *gin.RouterGroup
	Projects   projectcontract.ProjectService
	Products   productcontract.VariantOptionsReader
}

// Setup 挂载 inventory 的 API 与后台页面。
func (m *InventoryModule) Setup(d InventorySetupDeps) {
	SetupInventoryRoutes(d.API, m.Service, d.Projects)
	SetupInventoryPages(d.Registry, d.AdminPages, m.Service, d.Projects, d.Products)
}

// RegisterTools 把 inventory 的 MCP 工具注册到应用工具表。
func (m *InventoryModule) RegisterTools(tools *mcp.Registry, idem mcp.IdempotencyStore) {
	RegisterInventoryTools(tools, idem, m.Service)
}
