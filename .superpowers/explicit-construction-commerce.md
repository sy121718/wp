# 显式构造：commerce 八模块（inventory / product / purchase / order / cart / contenttemplate / navigation / block）

状态：模块侧改造已完成（八个模块的 production 代码里已无 `init()`、`wiring.*`、包级消费者注册表、句柄运行期注入点）。
启动层（internal/routers）由集成代理按本文接线。
范围：这八个模块的 `inbound/http`、`service`、`model`、`outbound`、`inbound/mcp` 与模块内测试。

## 判据

- Service 构造函数接 `*gorm.DB` + 跨模块 contract，model 在 service 内部组合；http 层不再 new model。
- HTTP 只接成品 Service：`Setup<Mod>Routes` 建 Handle、挂路由；不构造 service、不取容器、不做跨模块断言接线。
- 模块内不出现 `init()`、`wiring.*`、`caps.AddTasks`；模块内也没有句柄层 setter（跨模块端口一律是构造实参）。
- 无新容器、无全站 Context、无 `module.New` 装配层、无兼容包装、无包级消费者注册表。
- MCP 注册、后台任务、readyz、发布 fanout、包级副作用、service 层跨模块 setter 全归应用启动层显式调用。
- 路由路径与方法、Casbin 判据、发布链、业务校验、事务边界、错误 key/状态码全部保持原样。

## 启动层职责（按此顺序）

1. 平台句柄：`router *gin.Engine`、`registry *mw.Registry`、`api *mw.RouteGroup`（AuthorizedAPI）、`adminPages *gin.RouterGroup`、`tools *mcp.Registry`、`idem mcp.IdempotencyStore`、`fanout *publish.Fanout`、`entities core.EntitySourceRegistry`、`collections core.CollectionRegistry`。
2. 基础模块由启动层按普通构造函数显式创建，以实际依赖确定顺序；跨模块直接传入已构造的实例。
3. `product` 先构造（被 inventory/purchase 反向依赖）：`productsvc := productservice.NewService(db, projects, changes, nil)`（第 4 参 contentStore，nil = 库内实现）。
4. `inventories := inventoryservice.NewService(db, projects, cookieSecret, mediaatt.New(media))`；后续各处需要 InventoryService 或 ProductStockReader 时都直接传入同一实例。
5. 回填 product 的循环端口（setter 只由启动层调用）：
   - `productsvc.SetInventoryService(inventories)`（`ProductStockPort`，同一实例）
   - `productsvc.SetInventory(inventories)`（`ProductStockReader`，同一实例）
   - `productsvc.SetAvailabilityPort(inventories)`（`VariantAvailabilityPort`，同一实例）
   - `productsvc.SetPurchaseChecker(purchasesvc)`（可选：purchase 未构造时跳过）
   - `productsvc.SetDependencyInvalidator(fanout)`
   - 商品页面端口：`SetWarehouseOptionsPort(inventoryoutbound.New(inventories))`、`SetEntityTemplatePort(ctoutbound.New(contentTemplates))`、`SetDetailTemplatePort(dtoutbound.New(contentTemplates, presentations, presentations))`、`SetPublishAttemptPort(publishrecordoutbound.NewWithAttempts(presentations))`
   - 译文端口：`SetTranslationInstances(presentations)`、`SetI18nStaleMarker(page)`（page 为 nil 时跳过）
   - `SetArchiveInstanceEnsurer` / `SetPublishedEntityLocator` 由启动层显式接入 presentation 实例对应端口。
6. `inventories.SetVariantWarehouseStocks(productsvc)`（product 实现 `VariantWarehouseStockPort`）。
7. 其余模块构造：
   - `ordersvc := orderservice.NewService(db, productsvc, orderstock.New(inventories), orderstock.New(inventories), guestProvisioner, webhooks, projects, orderstock.NewWarehouseResolver(inventories), orderstock.NewWarehouseSource(inventories), orderstock.NewShipProbe(inventories, productsvc), currencies, membership)`（`orderstock.New(inventories)` 一个实例同时满足 `StockOperator` 与 `StockRowLocator`）
   - `purchasesvc := purchaseservice.NewService(db, projects, purchasestock.New(inventories, inventories, inventories), productsvc, changes)`（`StockPort` 由 `inventory/outbound/purchasestock` 适配；`VariantCostPort` 由 product 实现）
   - `cartsvc := cartservice.NewService(ordersvc, productsvc, productsvc, payGateway, cookieSecret, membership, projects)`
   - `ctsvc := contenttemplateservice.NewService(db, projects, entities)`
   - `blocksvc := blockservice.NewService(db, projects, blockhttp.BusinessPresetResolver())`
   - `navsvc := navigationservice.NewService(db, projects)`
8. service 层跨模块 setter（全部由启动层调用，模块内不再调用）：
   - contenttemplate：`ctsvc.SetInvalidator(ctports.NewDependencyInvalidator(fanout))`、`ctsvc.SetImpactSources(page, presentation.TemplateImpactReader)`、`ctsvc.SetReferencePort(...)`
   - block：`blocksvc.SetStalePropagator(page.PropagateBlockStale)`、`blocksvc.SetReferenceSources(page, ctsvc, presentation, projects)`、`blocksvc.RequireWiring()`
   - navigation：`navsvc.SetMenuStaleDispatcher(pipeline.NewMenuStaleAdapter(fanout))`、`navsvc.SetSourceResolver(navsource.New(page, content, presentation, blocksvc))`、`navsvc.SetWritePorts(navigationservice.NewWriteDepsFromServices(page, presentation, build))`
9. 挂路由与页面（依赖齐了才挂）：
   ```go
   inventoryhttp.SetupInventoryRoutes(api, inventories, projects)
   inventoryhttp.SetupInventoryPages(registry, adminPages, inventories, projects, productsvc)
   producthttp.SetupProductRoutes(api, router, registry, productsvc, productsvc, ctsvc, presentations, projects)
   producthttp.SetupProductPages(registry, adminPages, api, productsvc, productsvc, ctsvc, presentations, page, content)
   producthttp.SetupProductTranslationRoutes(api, adminPages, productsvc)
   purchasehttp.SetupPurchaseRoutes(api, purchasesvc)
   purchasehttp.SetupPurchasePages(registry, adminPages, purchasesvc, inventories, projects, purchasestock.NewCatalog(productsvc, inventories))
   orderhttp.SetupOrderRoutes(api, ordersvc)
   orderhttp.SetupOrderPages(registry, adminPages, ordersvc, projects, productsvc, orderstock.NewWarehouseSource(inventories), dict, stockAlerts)
   cart ResolveSecrets → carthttp.SetupCartRoutes(router, registry, cartsvc, users)
   contenttemplatehttp.SetupContentTemplateRoutes(api, ctsvc)
   contenttemplatehttp.SetupContentTemplatePages(registry, adminPages, ctsvc, projects, productsvc, content)
   blockhttp.SetupBlockRoutes(api, blocksvc)
   blockhttp.SetupBlockPages(registry, adminPages, blocksvc, projects, page)
   navigationhttp.SetupNavigationRoutes(api, navsvc, translationWriter)
   navigationhttp.SetupNavigationPages(registry, adminPages, navsvc, projects, blocksvc)
   ```
   `translationWriter`：`navsvc.NewTranslationWriterFor(navigationservice.TranslationWriterWiring{Pages: page, Instances: presentation, Queue: build, Content: contentWriter})`。
   `stockAlerts`：销售页库存告警计数函数，启动层用 inventory/order 的既有读口构造后传入（原来走包级 `salesPageAlertSinks`，已删除）。
   `users`：`usercontract.UserService`，只用于购物车访客会话校验。
10. MCP：`Register<Mod>Tools(tools, idem, svc)`——product、order、inventory、block、navigation 五个模块（purchase/contenttemplate/cart 原本也没有 MCP 工具）。全部注册完再 `tools.Freeze()`。
11. 实体源/集合源：`producthttp.RegisterProductSources(entities, collections, productsvc)`。
12. 后台任务（顺序敏感）：先 `orderhttp.OrderBackgroundTasks(ordersvc)`，最后 `producthttp.ProductBackgroundTasks(productsvc)`；交给平台的 `lifecycle.StartBackground`。product.outbox 必须最后启动。
13. 发布扇出：`fanout.RequireSources(publish.SourceTypePage, publish.SourceTypePresentation)` 在全部模块装配之后、后台任务启动之前。
14. readyz：本组不注册 readyz 探针。

## 新签名（与实现一致）

### inventory

```go
// service
func NewService(db *gorm.DB, project projectcontract.ProjectService,
    cipherSecret string, attachments inventorycontract.AttachmentResolver) *Service
func (s *Service) SetVariantWarehouseStocks(refs productcontract.VariantWarehouseStockPort)   // 保留：循环端口

// inbound/http
func SetupInventoryRoutes(api *mw.RouteGroup, svc inventorycontract.InventoryService,
    project projectcontract.ProjectService)
func SetupInventoryPages(reg *mw.Registry, pages *gin.RouterGroup, svc inventorycontract.InventoryService,
    project projectcontract.ProjectService, products productcontract.VariantOptionsReader)
func NewInventoryPageHandle(inventory inventorycontract.InventoryService,
    projects projectcontract.ProjectService, products productcontract.VariantOptionsReader) *inventoryPageHandle
func RegisterInventoryTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc inventorycontract.InventoryService)

// outbound/orderstock：直接传具体 service，不再经容器转型
func New(svc *inventoryservice.Service) *Operator
```

接口断言（同一实例多接口，启动层只需 Provide 一次）：
`_ inventorycontract.InventoryService`、`_ inventorycontract.ProductStockReader`（`inventory/service/inventory_service.go` 的 var 块）、`_ inventorycontract.ProductStockPort`（`inventory_stock.go`，已含 Lookup + Writer）、`_ productcontract.VariantAvailabilityPort`。
删除：`buildStockOperator`、`buildProductStockReader`、`SetProductCatalog`、`pageCatalogConsumers`、`productCatalogConsumer`。

### product

```go
// service
func NewService(db *gorm.DB, project projectcontract.ProjectService,
    changes masterdatacontract.MasterDataService, contentStore i18n.ContentStore) *Service
// contentStore 为 nil 时内部 i18n.NewDBContentStore(db)；测试传计数实现观测集合翻译查询次数
// 保留 setter（启动层回填）：SetInventoryService / SetInventory / SetAvailabilityPort /
// SetPurchaseChecker / SetDependencyInvalidator / SetArchiveInstanceEnsurer / SetPublishedEntityLocator /
// SetDetailTemplatePort / SetPublishAttemptPort / SetWarehouseOptionsPort / SetEntityTemplatePort /
// SetTranslationInstances / SetI18nStaleMarker / SetTranslationStore

// inbound/http
func SetupProductRoutes(api *mw.RouteGroup, router *gin.Engine, registry *mw.Registry,
    svc productcontract.ProductService, reader productcontract.ProductPageReader,
    contentTemplates contenttemplatecontract.ContentTemplateService,
    presentations presentationcontract.PresentationService,
    projects projectcontract.ProjectService) *ProductHandle
func SetupProductPages(reg *mw.Registry, pages *gin.RouterGroup, api *mw.RouteGroup,
    products productcontract.ProductService,
    reader productcontract.ProductPageReader,
    contentTemplates contenttemplatecontract.ContentTemplateService,
    presentations presentationcontract.PresentationService,
    pageSvc pagecontract.PageService, contentSvc contentcontract.ContentService) *ProductPageHandle
func SetupProductTranslationRoutes(apiRoot *mw.RouteGroup, adminPages *gin.RouterGroup,
    products productcontract.ProductService) *ProductTranslationHandle
func NewProductHandle(svc productcontract.ProductService, deps productservice.DetailTemplateDeps,
    modePort presentationcontract.DetailTemplateModePort) *ProductHandle
func NewProductPageHandle(products productcontract.ProductService, reader productcontract.ProductPageReader,
    templates contenttemplatecontract.ContentTemplateService, instances ProductDetailTemplatePort,
    modePort ProductDetailTemplateModePort, seoPages pagecontract.PageService,
    seoContents contentcontract.ContentService) *ProductPageHandle
func RegisterProductTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc productcontract.ProductService)
func RegisterProductSources(entities core.EntitySourceRegistry, collections core.CollectionRegistry,
    svc productcontract.ProductService)
func ProductBackgroundTasks(svc productcontract.ProductService) []lifecycle.BackgroundTask   // 名 product.outbox
// 公开面：SetupProductRoutes 内部已调用这三个；启动层不要再单独调（重复注册同一路径会让 gin panic）
func SetupProductPublicRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicVariantReader)
func SetupProductCatalogRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.PublicCatalogReader)
func SetupProductOptionsRoutes(reg *mw.Registry, router *gin.Engine, svc productcontract.ProductOptionsReader)
```

删除：`SetContentStore`、`SetSeoTitleSources`、`SetDetailTemplateWriteDeps`、`mountPublicProductRoutes`、`registerEntitySources`、`startOutboxWorker`、`wireInventoryPorts`、`wirePublishPorts`、`mountProductPages`、`productPagePortWiring`、`SetPublishRecordDeps`、`SetInventoryDeps`、句柄侧 `SetDetailTemplateModePort`。

### purchase

```go
// service
func NewService(db *gorm.DB, project projectcontract.ProjectService,
    stock purchasecontract.StockPort, variantCost productcontract.VariantCostPort,
    changes masterdatacontract.MasterDataService) *Service

// inbound/http
func SetupPurchaseRoutes(api *mw.RouteGroup, svc purchasecontract.PurchaseService)
func SetupPurchasePages(reg *mw.Registry, pages *gin.RouterGroup, svc purchasecontract.PurchaseService,
    stock purchasecontract.StockPort, project projectcontract.ProjectService,
    catalog purchasecontract.VariantCatalog)
func NewPurchasePageHandle(purchase purchasecontract.PurchaseService, stock purchasecontract.StockPort,
    projects projectcontract.ProjectService, catalog purchasecontract.VariantCatalog) *purchasePageHandle
```

删除：`SetStock`、`SetVariantCost`、`SetMasterDataChanges`、`pageCatalogConsumers`、`variantCatalogConsumer`、`SetVariantCatalog`、`SetCatalog`。变体下拉由启动层构造 `purchasestock.NewCatalog(products, inventories)` 作为 `catalog` 实参；nil 表示无候选。

### order

```go
// service
func NewService(db *gorm.DB,
    product productcontract.VariantSnapshotPort,
    stock ordercontract.StockOperator,
    stockRows ordercontract.StockRowLocator,            // 与 stock 同一实例：orderstock.Operator
    guest usercontract.GuestAccountProvisioner,
    webhooks webhookcontract.Dispatcher,
    projects projectcontract.ProjectService,
    warehouses ordercontract.WarehouseResolver,         // orderstock.NewWarehouseResolver(inventoryLookup)
    warehouseSource ordercontract.ReturnWarehouseSource, // orderstock.NewWarehouseSource(inventory)
    stockProbe ordercontract.ShipStockProbe,            // orderstock.NewShipProbe(inventoryLookup, productVariantWarehouseStockPort)
    currencies ordercontract.CurrencyLister,            // 可 nil
    membership membershipcontract.Reader) *Service      // 可 nil
// 内部构造 OrderModel / OrderItemModel / OrderStatusLogModel / CouponModel / ReturnModel /
// OrderShipmentModel / OrderCarrierModel

// inbound/http
func SetupOrderRoutes(api *mw.RouteGroup, svc ordercontract.OrderService)
func SetupOrderPages(reg *mw.Registry, pages *gin.RouterGroup, svc ordercontract.OrderService,
    projects projectcontract.ProjectService, product productcontract.ProductService,
    warehouses ordercontract.ReturnWarehouseSource, dict sysconfigcontract.DictReader,
    stockAlerts func(ctx context.Context, projectID string) (int, error))
func SetupOrderPublicRoutes(reg *mw.Registry, router *gin.Engine,
    svc ordercontract.VisitorOrderPort, middleware ...gin.HandlerFunc)
func NewOrderSalesPageHandle(svc ordercontract.OrderService, projects projectcontract.ProjectService,
    shipments orderShipmentCounter, stockAlerts func(ctx context.Context, projectID string) (int, error)) *orderSalesPageHandle
func RegisterOrderTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc ordercontract.OrderService)
func OrderBackgroundTasks(svc *orderservice.Service) []lifecycle.BackgroundTask  // 名 order.pending_expiry
```

删除：`SetProjects`、`SetShipmentModels`、`SetWarehouseResolver`、`SetStockRowLocator`、`SetShipStockProbe`、`SetWarehouseSource`、`SetCurrencyLister`、`SetMembershipReader`（service 侧）与 `SetStockAlerts`、`SetShipmentCounter`（句柄侧）、`salesPageAlertSinks`、`registerSalesPageAlerts`、`SetSalesStockAlerts`、`wireOrderStockPorts`、`wireOrderMembership`、`mountPublicOrderRoutes`。

### cart

```go
// service（不建 model，购物车无自有表）
func NewService(orders ordercontract.OrderService,
    product productcontract.VariantSnapshotPort,
    availability productcontract.VariantAvailabilityLookupPort,
    pay cartcontract.PaymentGateway, secret string,
    membership membershipcontract.Reader,
    shippingPolicy projectcontract.ShippingPolicyReader) *Service

// inbound/http
func SetupCartRoutes(router *gin.Engine, registry *mw.Registry,
    svc cartcontract.CartService, users usercontract.UserService)
func SetupCartCallbackRoute(router *gin.Engine, svc cartcontract.CartService)
func SetupCartPublicRoutes(reg *mw.Registry, router *gin.Engine, svc cartcontract.CartService,
    middleware ...gin.HandlerFunc)
func ResolveSecrets() (cookieSecret, paymentCallbackSecret string)   // 保留 resolvePurposeSecret 的配置键与告警
```

删除：`SetMembershipReader`、`SetShippingPolicyReader`。

### contenttemplate

```go
// service
func NewService(db *gorm.DB, project projectcontract.ProjectService,
    registry core.EntitySourceRegistry) *Service
// 保留：SetInvalidator / SetReferencePort / SetImpactSources（启动层回填）

// inbound/http
func SetupContentTemplateRoutes(api *mw.RouteGroup, svc contenttemplatecontract.ContentTemplateService)
func SetupContentTemplatePages(reg *mw.Registry, pages *gin.RouterGroup,
    templates contenttemplatecontract.ContentTemplateService,
    projects projectcontract.ProjectService, products productcontract.ProductService,
    contents contentcontract.ContentService)
```

启动层另需把结构模板端口交给容器里的其它模块：`wiring.Provide[pipeline.StructureTemplatePort](caps, ctports.NewStructureTemplate(ctsvc))`。

### navigation

```go
// service
func NewService(db *gorm.DB, projects projectcontract.ProjectService) *Service
// 保留：SetMenuStaleDispatcher / SetSourceResolver / SetWritePorts / NewTranslationWriterFor

// inbound/http
func SetupNavigationRoutes(api *mw.RouteGroup, svc navigationcontract.NavigationService,
    writerSvc navigationcontract.TranslationWriteService)
func SetupNavigationPages(reg *mw.Registry, adminPages *gin.RouterGroup,
    navigations navigationcontract.NavigationService, projects projectcontract.ProjectService,
    blocks blockcontract.BlockService)
func RegisterNavigationTools(tools *mcp.Registry, svc navigationcontract.NavigationService)
func NewHandle(svc navigationcontract.NavigationService,
    writerSvc navigationcontract.TranslationWriteService) *Handle
func NewNavigationPageHandle(navigations navigationcontract.NavigationService,
    projects projectcontract.ProjectService, blocks BlockPanelPort) *navigationPageHandle
func NewNavigationTranslationHandle(navigations navigationcontract.NavigationService,
    projects projectcontract.ProjectService, writer *i18n.ContentWriter) *navigationTranslationHandle
```

删除：句柄层 `SetTranslationWriteService`、`SetBlockPanelPort`、`SetContentWriter`（改为构造实参）；路由装配不再接收未使用的 `page.PageService`。

### block

```go
// service
func NewService(db *gorm.DB, projects projectcontract.ProjectService,
    presetResolver blockcontract.PresetResolver) *Service
// 保留：SetStalePropagator / SetReferenceChecker / SetReferenceUsageChecker / SetReferenceSources / RequireWiring

// inbound/http
func SetupBlockRoutes(api *mw.RouteGroup, svc blockcontract.BlockService)
func SetupBlockPages(reg *mw.Registry, adminPages *gin.RouterGroup,
    blocks blockcontract.BlockService, projects projectcontract.ProjectService,
    pages ...pagecontract.PageService)
func RegisterBlockTools(tools *mcp.Registry, idem mcp.IdempotencyStore, svc blockcontract.BlockService)
func BusinessPresetResolver() blockcontract.PresetResolver   // presets.BusinessPresetRegistry{}
```

删除：`SetPresetResolver`（受控预设进构造函数）。

## 依赖与循环

| 模块 | 构造需要的跨模块 contract |
|---|---|
| inventory | project、media 附件解析（`mediaatt.New`）、product.VariantWarehouseStockPort（setter 回填） |
| product | project、masterdata；setter 回填 inventory 三端口 + purchase.VariantCost（可选）+ presentation 端口 |
| purchase | project、inventory（StockPort）、product.VariantCostPort、masterdata |
| order | product、inventory（经 orderstock 适配器）、user、webhook、project、sysconfig、membership |
| cart | order、product、membership、project.ShippingPolicyReader、payment gateway |
| contenttemplate | project、core.EntitySourceRegistry；setter 回填 page/presentation/fanout |
| navigation | project；setter 回填 page/presentation/build/content/fanout |
| block | project、presets；setter 回填 page/contenttemplate/presentation |

循环只有 product ↔ inventory：先 product（Provide）→ inventory（消费 product 的 VariantOptionsReader / VariantWarehouseStockPort）→ 回填 product 的库存端口。其余依赖单向。

## 模块内测试同步（已完成）

- product：`NewProductHandle(x)` → `NewProductHandle(x, productservice.DetailTemplateDeps{}, nil)`；`NewProductPageHandle` 7 参；`product_reader_injection_test.go` 改判「构造必收 ProductPageReader / 装配入口不得收 *wiring.Caps / 生产文件不得出现 wiring. 与 func init()」。
- purchase / order / cart / contenttemplate / block / inventory：模块内测试只用 Service 字面量与短参构造，无需改。
- navigation：`NewNavigationPageHandle(svc, nil, blocks)`、`NewHandle(svc, writer)`、`NewNavigationTranslationHandle(nav, stub, nil)`、`SetupNavigationPages(nil, pages, svc, projects, blocks)`。

## 跨模块测试与 fixture（不在本次独占范围，需集成/测试代理同步）

机械改写规则：
1. `xxxservice.NewService(xxxmodel.NewModel(db), ` → `xxxservice.NewService(db, `，并补构造参数（见上文签名；测试里常用 nil stub）。删除因此变成未使用的 `xxxmodel` import。
2. `blockservice.NewService(blockmodel.NewBlockModel(db), projects)` → `blockservice.NewService(db, projects, nil)`（60 处左右，主要在 public/test/page、public/test/product、public/test/workbench、public/test/rls）。
3. `producthttp.NewProductHandle(h)` → `NewProductHandle(h, productservice.DetailTemplateDeps{}, nil)`；`NewProductPageHandle` 7 参。
4. `handle.SetDetailTemplateWriteDeps(...)`（public/test/product/feature/product_detail_template_choice_test.go:444、product_detail_template_project_scope_test.go:61、product_detail_template_page_scope_test.go:60）→ 改为构造时传 deps。
5. `handle.SetCatalog(...)`（public/test/purchase/feature/inventory_purchase_page_test.go:51）→ 构造时传 catalog。
6. `handle.SetTranslationWriteService(writer)`（public/test/presentation/unit/navigation_translation_ports_test.go:60、public/test/navigation/feature/navigation_translation_ports_test.go:64）→ `NewHandle(svc, writer)`。
7. `navigationhttp.SetupNavigationPages(nil, adminPages, navSvc, projects, pages, blocks)` → 去掉 `pages`（public/test/navigation/feature/navigation_translation_authz_test.go:140）。
8. `orderservice.NewService` 的 5 个 model 实参全部删除，按上文 12 参顺序补（fixture 里已有 stock/warehouse 桩）。
9. `cartservice.NewService(...)` 追加 membership 与 shippingPolicy 实参。
10. `contenttemplateservice.NewService(model, ...)` → `(db, projects, registry)`；`purchaseservice.NewService(model, ...)` → `(db, projects, stock, variantCost, changes)`。

## 保留不变

- 所有路由路径与方法（Casbin 按 (路径, 方法) enforce；`internal/routers/testdata/routes.snapshot` 不应变化）。
- 发布链：Fanout sources、contenttemplate 的 StructureTemplatePort、product 的实体源/集合源注册。
- 业务校验、事务边界、错误 key/状态码、模板与响应协议。
- `pkg/wiring` 容器本身（其它未迁移模块仍用），本组只是不再使用。

## 附录：public/test 待同步点（2026-11-16 扫描，供测试代理）

| 模式 | 处数 | 文件数 |
|---|---|---|
| `blockservice.NewService(blockmodel.NewBlockModel(db), projects)` | 39 | 33 |
| `contenttemplateservice.NewService(contenttemplatemodel.NewModel(db), ...)` | 18 | 16 |
| `NewProductPageHandle(`（7 参） | 25 | 22 |
| `NewProductHandle(`（3 参） | 17 | 15 |
| `navigation NewService(navigationmodel.NewModel(db), projects)` | 15 | 12 |
| `orderservice.NewService(...5 个 model...)` | 13 | 10 |
| `purchaseservice.NewService(purchasemodel.NewModel(db), ...)` | 3 | 3 |
| `cartservice.NewService(` | 1 | 1 |
| `SetDetailTemplateWriteDeps(` | 3 | 3 |
| `SetCatalog(` | 1 | 1 |
| `SetTranslationWriteService(` | 2 | 2 |
| `SetupNavigationPages(`（去掉 page 实参） | 1 | 1 |
| `NewNavigationPageHandle(`（3 参） | 2 | 1 |
| `NewPurchasePageHandle(`（4 参，未变，仅为齐） | 1 | 1 |

`Setup*Routes` 在 public/test 里没有直接调用（都走 routers 或 fixture），所以签名变化不影响它们。
