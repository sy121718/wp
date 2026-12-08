# 显式构造（本域：ai / masterdata / analytics / comment / membership / plugin / user / content）

本文件是**集成代理的接口事实表**：这 8 个模块已取消 `init` + `pkg/wiring` 自动容器装配，
改为「构造函数吃 db 与跨模块 contract，Setup 只吃成品 Service 与路由参数」。启动层必须按本文签名显式调用。

状态（2026-11-16）：八个模块的生产代码与本模块测试已全部改完；除本域外的调用点仍有 40 处旧签名
（逐条清单见 §10.1），由各属主或集成代理按新签名调整。启动层 `internal/routers/modules.go` 仍是 `runAssembly` + `pkg/wiring`，未由本域改动（不在写权限内）。

验证口径：本域改动**只做了 `gofmt` 与静态扫描**（签名/参数个数/限定引用存在性/未用导入/裸 NUL 字节），
按要求未跑 `go build` / `go test` / `go vet` / 门禁脚本 —— 首次整仓编译由集成方执行。

---

## 1. 统一约定

| 层 | 允许 | 禁止 |
|---|---|---|
| `service` | `NewService(db *gorm.DB, 跨模块 contract…, 基础设施端口…)`，内部构造 Model；跨模块端口只收接口 | 接收 `*gorm.DB` 以外的装配对象、保存容器、提供 `Set*` 注入点 |
| `model` | `NewXxxModel(db *gorm.DB)`（不变） | 被启动层直接调用（启动层只交给 service） |
| `inbound/http` | `Setup<Mod>Routes(路由句柄…, 成品 Service, 页面需要的跨模块端口)`：只建 Handle、注册路由 | 构造 service/model、读配置、注册 MCP 工具、登记后台任务、设置全局探针 |

- 路由参数一律是 gin 原生句柄：`*gin.Engine`（访客面/`/mcp`）、`*mw.RouteGroup`（后台 API，已挂鉴权链）、
  `*gin.RouterGroup`（后台页面组）。**不引入 RouteMount / Deps / Context 之类的中间结构**。
- 跨模块 setter 全部变成构造参数（`SetEntityPolicy` / `SetPurchaseSource` / `SetAdminAuthz` / `SetProjects` /
  `SetDependencyInvalidator` / `SetContentStore` / `SetCipherSecret` / `SetCallLogWriter` / `SetChatPort` /
  `SetToolProvider` / `SetToolCallLogWriter|Reader` / `SetCallLogReader` / `SetScopeValidator` 已删除）。
  仅保留两个**测试专用**缝：`aiservice.Service.SetHTTPClient`（上游 HTTP 重定向）、`comment.Service.SetTimeSource`。

### 1.1 Setup 调用关系（启动层别重复挂）

| 模块 | 启动层只调这一个 | 它内部已经调了 |
|---|---|---|
| ai | `SetupAIRoutes(...)` | `SetupAIPages(...)` |
| masterdata | `SetupMasterDataRoutes(...)` | `SetupMasterDataPages(...)` |
| analytics | `SetupAnalyticsRoutes(...)` | `SetupAnalyticsPages(...)` |
| comment | `SetupCommentRoutes(...)` | `SetupCommentPages(...)` |
| membership | `SetupMembershipRoutes(...)` | `SetupMembershipPages(...)` |
| plugin | `SetupPluginRoutes(...)` | `SetupPluginPages(...)` |
| user | `SetupUserRoutes(engine, api, users)` + `SetupCustomerPages(adminPages, …)` | 只含访客面与后台客户 API |
| content | `SetupContentRoutes(api, svc, collections)` + `SetupContentPages(adminPages, …)` + `SetupContentPublicRoutes(engine, reader)` | 三条互不嵌套 |

user 与 content 的页面组要的跨模块端口（订单/会员/模板/页面/实例/译文写入器）不是路由参数，
所以页面装配是**独立入口**，启动层两个都要调，重复调用会重复挂同一批路由。

## 2. ai

```go
// internal/module/ai/service
func NewService(db *gorm.DB, cipherSecret string, calls CallLogWriter) *Service
func (s *Service) SetHTTPClient(c *http.Client)                       // 仅测试缝，生产不调用

func NewSessionService(db *gorm.DB, chat ChatPort, tools ToolProvider,
    callLog CallLogReader, toolCalls ToolCallLogWriter, toolLog ToolCallLogReader) *SessionService

func NewAccessTokenService(db *gorm.DB, scopeOK ScopeValidator) *AccessTokenService
func NewToolCallLogRecorder(db *gorm.DB) *ToolCallRecorder             // 只写：端点记流水用
func NewToolCallRecorder(w ToolCallLogWriter) *ToolCallRecorder        // 只写：显式传写入器
func NewToolIdempotencyStore(db *gorm.DB) *ToolIdempotencyStore        // 幂等 store 正常构造接口（唯一一份）

// 模型组合：调用方给一次 db 就够，不必自己拼两个模型
type CallLogPort interface { CallLogWriter; CallLogReader }
func NewCallLogPort(db *gorm.DB) CallLogPort
type ToolCallLogPort interface { ToolCallLogWriter; ToolCallLogReader }
func NewToolCallLogPort(db *gorm.DB) ToolCallLogPort
```

```go
// internal/module/ai/inbound/mcp
func Register(reg *mcp.Registry, known func(name string) bool) error   // guide + ui_render 两类工具
```

```go
// internal/module/ai/inbound/http
// 站内 Runner 与外部 MCP 端点共用的授权闭包仍由本包构造（它是 http 适配物，不是装配）。
func NewToolProvider(registry *mcp.Registry, authorize AccountAuthorizer) aiservice.ToolProvider
func NewMcpEndpoint(tokens *aiservice.AccessTokenService, registry *mcp.Registry,
    recorder *aiservice.ToolCallRecorder, authorize AccountAuthorizer,
    config sysconfigcontract.ConfigReader) *McpEndpoint       // 端点本身：授权与配置都是构造参数
func NewTokenHandle(svc *aiservice.AccessTokenService, cfg sysconfigcontract.Service) *TokenHandle
func NewMcpPageHandle(tokens *aiservice.AccessTokenService, registry *mcp.Registry,
    config sysconfigcontract.Service, dir aicontract.PermDirectory) *McpPageHandle
func RouteAuthorizer(index *mw.PermIndex) AccountAuthorizer            // 改：直接吃索引值，不再是 **mw.PermIndex

func SetupAIRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, mcpRoot *gin.Engine,
    svc *aiservice.Service, sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
    tools *mcp.Registry, cfg sysconfigcontract.Service, dir aicontract.PermDirectory,
    perms *mw.PermIndex, recorder *aiservice.ToolCallRecorder)

func SetupAIPages(adminPages *gin.RouterGroup, svc aicontract.AIService,
    sessionSvc *aiservice.SessionService, tokenSvc *aiservice.AccessTokenService,
    tools *mcp.Registry, cfg sysconfigcontract.Service, dir aicontract.PermDirectory)
```

启动层职责（ai，按依赖顺序）：
1. `cfg, err := config.Current()`；`secret := cfg.App.Secret`（配置是 yaml.v3 解析出的强类型快照，启动层读字段）；`calls := aiservice.NewCallLogPort(db)`（一个 db 拿到读+写端口）；
   `svc := aiservice.NewService(db, secret, calls)`。启动层不 import `aimodel`。
2. 权限索引：`perms := aihttp.PermIndexFromPolicy()`（读数据库 Casbin 策略；失败返回空索引并 Warn）。
3. `authorize := aihttp.RouteAuthorizer(perms)`；`toolCalls := aiservice.NewToolCallLogPort(db)`；
   `sess := aiservice.NewSessionService(db, svc, aihttp.NewToolProvider(tools, authorize), calls, toolCalls, toolCalls)`。
4. 令牌：`tokens := aiservice.NewAccessTokenService(db, aihttp.NewScopeValidator(dir, perms))`。
5. 审计记录器：`recorder := aiservice.NewToolCallRecorder(toolCalls)`（只写；读走 `sessionSvc`）。
6. 工具：`aimcp.Register(tools, func(n string) bool { _, ok := tools.Lookup(n); return ok })`；
   `known` 可为 nil（不校验 ui_render 的 source）。
7. 幂等 store：`idem := aiservice.NewToolIdempotencyStore(db)` —— 全仓唯一一份，content 写工具也复用它。
   它满足 `mcp.IdempotencyStore`（Lookup/Save），直接传给 `contentmcp.RegisterContentTools`。
8. `SetupAIRoutes(api, adminPages, engine, svc, sess, tokens, tools, cfg, dir, perms, recorder)`。
9. 全部模块的工具都注册完之后，启动层调 `tools.Freeze()`；冻结不在模块里做。

## 3. masterdata

```go
func NewService(db *gorm.DB, project projectcontract.ProjectService) *Service
func SetupMasterDataRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, svc masterdatacontract.MasterDataService, project projectcontract.ProjectService)
func SetupMasterDataPages(adminPages *gin.RouterGroup, svc masterdatacontract.MasterDataService,
    project projectcontract.ProjectService)
```
启动层：无 MCP、无后台任务、无副作用。

## 4. analytics

```go
// service
func NewService(db *gorm.DB, projects projectcontract.ProjectService, pepper string) *Service
func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask   // retention + rollup，各一条
func ResolveAnonSalt(independent, sessionSecret string) (salt string, independentSalt bool)  // 第 1 参是配置项 analytics.pepper
func WeakAnonSalt(salt string) bool                                                   // 保留

// inbound/http
func SetupAnalyticsRoutes(engine *gin.Engine, api *mw.RouteGroup, adminPages *gin.RouterGroup,
    svc analyticscontract.AnalyticsService, projects projectcontract.ProjectService)
func SetupAnalyticsPages(pages *gin.RouterGroup, analytics analyticscontract.AnalyticsService,
    projects projectcontract.ProjectService)          // SetupAnalyticsRoutes 内部调用，启动层不必单独调

// inbound/mcp
func RegisterTrafficTools(reg *mcp.Registry, reader analyticscontract.TrafficReader) error
```
启动层：
1. 盐：`cfg, err := config.Current()`；`configured := cfg.Analytics.Pepper`（读强类型配置快照的字段），`salt, indep := analyticsservice.ResolveAnonSalt(configured, auth.SessionSecret())`，
   按 `indep`/`WeakAnonSalt` 打 Warn（文案与原来一致，逻辑留在 service 包：`func SaltWarnings(configured, salt string, independent bool)` 返回待打印的 warn 文本，启动层只负责 logger）。
2. 任务：`tasks = append(tasks, analyticsservice.BackgroundTasks(svc)...)`。
3. 工具：`analyticsmcp.RegisterTrafficTools(tools, svc)`（svc 同时满足 `TrafficReader`）。

## 5. comment

```go
func NewService(db *gorm.DB, entityTypes []commentcontract.EntityType, policy commentcontract.EntityPolicy) *Service
func EntityTypes() []commentcontract.EntityType    // 原来 router 里的 commentEntityTypes 上移

func SetupCommentRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, svc commentcontract.CommentService,
    projects projectcontract.ProjectService)
func SetupCommentPages(adminPages *gin.RouterGroup, svc commentcontract.CommentService,
    projects projectcontract.ProjectService)

// inbound/mcp
func RegisterCommentTools(reg *mcp.Registry, svc commentcontract.CommentService) error
```
启动层：`entityTypes := commentservice.EntityTypes()`；`policy` 由 product 提供（`commentcontract.EntityPolicy`，
可为 nil → 提交一律进审核队列）；`commentservice.NewService(db, entityTypes, policy)`；
工具一次注册：`commentmcp.RegisterCommentTools(tools, svc)` —— 契约 `CommentService` 本身已含
`AdminList` 与 `Review`，注册处不再做接口断言。

## 6. membership

```go
func NewService(db *gorm.DB, projects projectcontract.ProjectService,
    purchases membershipcontract.PurchaseSource) *Service
func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask    // 日结一条

func SetupMembershipRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
    member membershipcontract.MembershipService, projects projectcontract.ProjectService)
func SetupMembershipPages(adminPages *gin.RouterGroup, svc membershipcontract.MembershipService,
    projects projectcontract.ProjectService)

// inbound/mcp
func RegisterMembershipTools(reg *mcp.Registry, svc membershipcontract.MembershipService) error
```
启动层：`purchases` 由 order 的实现提供（`ordercontract.OrderService` 满足 `PurchaseSource`），
作为 `NewService` 第 3 参传入 —— 传 nil 时日结不会启动（服务会 Warn 一句，不再靠 setter）；
任务用 `BackgroundTasks(svc)`；工具 `membershipmcp.RegisterMembershipTools(tools, svc)` 一次注册。

## 7. plugin

```go
func NewService(db *gorm.DB, adminAuthz admincontract.AuthzContextService) *Service
func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask    // 巡检一条

func SetupPluginRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, svc plugincontract.PluginService)
func SetupPluginPages(adminPages *gin.RouterGroup, plugins plugincontract.PluginService)
```

## 8. user

```go
func NewService(db *gorm.DB, mail usercontract.MailSender, siteName string) *Service
// siteName 为空时页面标题回退 "本站"；mail 可为 nil。

// 包级副作用改为启动层显式调用（原来散在 SetupUserRoutes 里）
func SetupVisitorSessionStore() error                       // 原 setupUserCookieStore
func SetVisitorLoginProbe(svc usercontract.UserService)      // 原 builtin.SetAccessGuardLoginProbe(visitorLoginProbe(svc))

func SetupUserRoutes(engine *gin.Engine, api *mw.RouteGroup, svc *userservice.Service)
    // 访客面 + 后台客户 API；*userservice.Service 自身满足 CustomerAdminPort（service 包编译期断言）
func SetupCustomerAdminRoutes(api *mw.RouteGroup, svc usercontract.CustomerAdminPort)
func SetupCustomerPages(adminPages *gin.RouterGroup,
    users usercontract.CustomerAdminPort, orders ordercontract.CustomerOrderSummaryReader,
    projects projectcontract.ProjectService, membership membershipcontract.Reader,
    growth ordercontract.CustomerGrowthReader, segments ordercontract.CustomerSegmentReader,
    rfm ordercontract.CustomerRfmReader, cohort ordercontract.CustomerCohortReader,
    membershipAdmin membershipcontract.AssignmentAdminPort, membershipTiers membershipcontract.TierAdminPort)

// 客户页 Handle：跨模块端口打包成导出结构，给不齐的字段留 nil（页面按缺口降级）
type CustomerPagePorts struct {
    Membership      membershipcontract.Reader
    Growth          ordercontract.CustomerGrowthReader
    Segments        ordercontract.CustomerSegmentReader
    Rfm             ordercontract.CustomerRfmReader
    Cohort          ordercontract.CustomerCohortReader
    MembershipAdmin membershipcontract.AssignmentAdminPort
    MembershipTiers membershipcontract.TierAdminPort
}
func NewCustomerPageHandle(users usercontract.CustomerAdminPort,
    orders ordercontract.CustomerOrderSummaryReader, projects projectcontract.ProjectService,
    ports CustomerPagePorts) *customerPageHandle

// inbound/mcp
func RegisterCustomerTools(reg *mcp.Registry, svc usercontract.CustomerAdminPort) error
```
启动层顺序：
1. `userhttp.SetupVisitorSessionStore()`（失败即 fatal）—— 访客会话存储是包级事实，必须早于任何访客路由。
2. `users := userservice.NewService(db, mail, siteName)`；`userhttp.SetVisitorLoginProbe(users)`。
3. `userhttp.SetupUserRoutes(engine, api, users)`，再 `userhttp.SetupCustomerPages(adminPages, users, orders, projects,
   membership, growth, segments, rfm, cohort, membershipAdmin, membershipTiers)`。
4. 工具：`usermcp.RegisterCustomerTools(tools, users)` —— `CustomerAdminPort` 已含读写方法，注册处不再断言。

## 9. content

```go
func NewService(db *gorm.DB, invalidator contentcontract.DependencyInvalidator,
    store i18n.ContentStore) *Service
// 构建期两份注册表：各一份，正常构造接口（内容是唯一创建方）
func NewCollectionRegistry(svc contentcontract.ContentService) (core.CollectionRegistry, error)
func NewEntitySourceRegistry(svc contentcontract.ContentService) (core.EntitySourceRegistry, error)

func SetupContentRoutes(api *mw.RouteGroup, svc contentcontract.ContentService,
    collections core.CollectionSchemaProvider)
func SetupContentPublicRoutes(engine *gin.Engine, reader contentcontract.PublicSearchReader)
func SetupContentPages(adminPages *gin.RouterGroup, contents contentcontract.ContentService,
    projects projectcontract.ProjectService, templates contenttemplatecontract.ContentTemplateService,
    pageSvc pagecontract.PageService, instances presentationcontract.PresentationService,
    translations *i18n.ContentWriter)

// 译文页 Handle：译文写入器是构造型依赖，nil 表示只读不写。
func NewArticleTranslationHandle(contents contentcontract.ContentService,
    writer *i18n.ContentWriter) *articleTranslationHandle
```
启动层：
1. `invalidator` 传 `*publish.Fanout`（发布扇出，唯一实现方）；`store` 传 `i18n.NewDBContentStore(db)`；
   `svc := contentservice.NewService(db, fanout, store)`。
2. 注册表：`collections, _ := contentservice.NewCollectionRegistry(svc)`；`entities, _ := contentservice.NewEntitySourceRegistry(svc)`；
   然后 **product 侧** `producthttp.RegisterProductSources(entities, collections, products)`（顺序：内容先注册，商品后注册）。
   这两份是全仓各一份，启动层建好后分别交给 `SetupContentRoutes`（collections）与自动发布/构建期消费方（entities）。
3. 内容工具：`contentmcp.RegisterContentTools(tools, svc, idem)`（`idem` 是 ai 的 `NewToolIdempotencyStore(db)` 那一份，不新建）。
4. 访客检索：`contentservice.NewPublicSearchService(contentSearch, productSearch, publishedIndex)` 由启动层构造并交给
   `SetupContentPublicRoutes`（依赖 product 的 `SearchPort` 与 presentation 的 `PublishedEntityIndex`，都在启动层）。
5. `translations`：`i18n.NewContentWriter(db)` —— 内容模块不再用 `i18n.NewContentWriterDefault()`（那条仍走包级 DB，
  现由 page / product / navigation 三处继续调用，属其他域，本次未动）。

## 10. 其他域需跟着改的调用点（不在本域写权限内）

| 新签名 | 需要改的调用点（文件:行 → 新写法） |
|---|---|
| `masterdataservice.NewService(db, project)` | `public/test/product/feature/*.go`、`public/test/inventory/feature/*.go`、`public/test/cart/feature/*.go`、`public/test/order/feature/*.go`、`public/test/contenttemplate/feature/*.go`、`public/test/presentation/unit/*.go`、`public/test/rls/*.go`：`NewService(model.NewModel(db), projects)` → `NewService(db, projects)` |
| `contentservice.NewService(db, invalidator, store)` | `public/test/{page,presentation,product}/*`：`NewService(contentmodel.NewModel(db))` → `NewService(db, <fanout 或 nil>, <store 或 nil>)`；`SetDependencyInvalidator(fanout)` / `SetContentStore(store)` → 构造参数 |
| `userservice.NewService(db, mail, siteName)` | `public/test/{cart,order,user}/*`：三个 model 参数删除 |
| `pluginservice.NewService(db, authz)` | `public/test/{plugin,blueprint}/*`：`NewService(pluginmodel.NewModel(db))` → `NewService(db, nil)` |
| `commentservice.NewService(db, types, policy)` | `public/test/comment/feature/*` |
| `aiservice.NewService/NewSessionService/NewAccessTokenService/NewToolCallRecorder/NewToolIdempotencyStore` | `public/test/ai/feature/*`、`public/test/ai/**` |
| `aihttp.RouteAuthorizer(index *mw.PermIndex)` | `public/test/ai/feature/dual_entry_authorization_test.go`：`RouteAuthorizer(&idx)` |
| `contentcontract.ContentService` 去掉 `SetDependencyInvalidator` | `internal/module/product/service/product_service.go` 的 `seoUnscopedContentStub`、`public/test/presentation/unit/*`、`public/test/page/unit/*` 等：改为构造时传入 |

### 10.1 精确到行的待改调用（其余域，2026-11-16 扫描）

计数口径（grep -nE 逐条数，不含定义行）：masterdata 26 处 / 23 文件、content 8 处 / 7 文件、plugin 1 处、
user 构造 2 处、`SetupContentPublicRoutes` 旧三参 1 处、`SetupUserRoutes(caps)` 2 处、product 自己的
`SetDependencyInvalidator` 4 处、`SetContentStore` 5 处 —— 合计 40 处。

`masterdataservice.NewService(model.NewModel(db), projects)` → `NewService(db, projects)`：
- `public/test/product/feature/product_crud_test.go:52`
- `public/test/product/feature/product_variant_save_test.go:66`
- `public/test/product/feature/product_outbox_dependency_test.go:97`
- `public/test/product/feature/product_variant_scope_test.go:58`
- `public/test/product/feature/product_cross_project_delete_guard_test.go:251,310`
- `public/test/product/feature/product_pricing_test.go:57`
- `public/test/product/feature/product_sku_code_test.go:47`
- `public/test/product/feature/product_brand_page_paging_test.go:37`
- `public/test/product/feature/product_bulk_sql_budget_test.go:89`
- `public/test/product/feature/product_variant_delete_guard_test.go:56`
- `public/test/product/feature/product_detail_publish_test.go:73`
- `public/test/product/feature/product_attribute_test.go:77`
- `public/test/product/feature/product_translation_test.go:85`
- `public/test/product/feature/product_warehouse_sku_pick_test.go:64`
- `public/test/product/feature/product_tag_page_query_budget_test.go:90`
- `public/test/product/feature/product_publish_record_scan_test.go:33`
- `public/test/rls/rls_variant_snapshot_scope_test.go:20,43,67`
- `public/test/presentation/unit/presentation_seo_test.go:272`
- `public/test/contenttemplate/feature/content_template_admin_pages_test.go:50`
- `public/test/contenttemplate/feature/content_template_error_leak_test.go:66`
- `public/test/inventory/feature/inventory_warehouse_test.go:94`
- `public/test/order/feature/order_flow_test.go:100`
- `public/test/cart/feature/cart_fixture_test.go:108`

`contentservice.NewService(contentmodel.NewModel(db))` → `NewService(db, nil, nil)`（需要失效扇出时传 `fanout`，需要译文存储时传 `i18n.NewDBContentStore(db)`）：
- `public/test/page/unit/page_auto_publish_test.go:20`（同文件 :25 还有 `SetDependencyInvalidator(fanout)` → 改构造参数）
- `public/test/product/feature/product_collection_test.go:23`
- `public/test/product/feature/product_outbox_dependency_test.go:104`（:125/:139 还有 `SetDependencyInvalidator`）
- `public/test/product/feature/product_search_fragments_test.go:44`
- `public/test/presentation/unit/presentation_service_test.go:89`
- `public/test/presentation/unit/presentation_ddl_alignment_test.go:143`（`f.content.SetDependencyInvalidator(fanout)`）
- `public/test/presentation/feature/menu_input_fence_test.go:68,124`
- `public/test/presentation/feature/navigation_write_ports_test.go:72`

`contenthttp.SetupContentPublicRoutes(reg, engine, reader)` → `SetupContentPublicRoutes(engine, reader)`：
- `public/test/product/feature/product_search_fragments_test.go:48`

`userservice.NewService(三个 model, mail, site)` → `NewService(db, mail, site)`：
- `public/test/order/feature/order_flow_test.go:111`
- `public/test/cart/feature/cart_fixture_test.go:121`

`userhttp.SetupUserRoutes(caps)` → 显式三步：`SetupVisitorSessionStore()` → `users := userservice.NewService(db, mail, site)` → `SetVisitorLoginProbe(users)` → `SetupUserRoutes(router, api, users)`：
- `public/test/order/feature/order_public_data_test.go:46`
- `public/test/cart/feature/cart_public_data_test.go:51`

`pluginservice.NewService(pluginmodel.NewModel(db))` → `NewService(db, nil)`：
- `public/test/blueprint/unit/showcase_blueprints_test.go:221`

`productservice.Service.SetDependencyInvalidator` / `SetContentStore`（product 自己的 setter，不在本域）：
- 调用点 `public/test/product/feature/product_outbox_dependency_test.go:98,125,138,139`、`product_detail_publish_test.go:74`、
  `product_translation_test.go:86`、`public/test/presentation/unit/presentation_seo_test.go:273`
- `internal/module/product/service/product_service.go:107` 仍有 `SetDependencyInvalidator`：属 product 模块，本次未动，
  由 product 属主按同一判据改成构造参数。


## 11. 移交启动层的清单（逐条）

模块内已不存在任何「注册 / 登记 / 全局设置」动作。下面每一项都写清「原来在哪、现在谁做、新签名」。

### 11.1 MCP 工具注册

| 模块 | 新入口（模块导出，启动层调用） | 注册内容 |
|---|---|---|
| ai | `aimcp.Register(reg *mcp.Registry, known func(name string) bool) error` | `guide`、`ui_render` |
| analytics | `analyticsmcp.RegisterTrafficTools(reg *mcp.Registry, reader analyticscontract.TrafficReader) error` | 流量汇总 |
| comment | `commentmcp.RegisterCommentTools(reg *mcp.Registry, svc commentcontract.CommentService) error` | 评论查询 + 审核 |
| membership | `membershipmcp.RegisterMembershipTools(reg *mcp.Registry, svc membershipcontract.MembershipService) error` | 等级/会员查询 + 写 |
| user | `usermcp.RegisterCustomerTools(reg *mcp.Registry, svc usercontract.CustomerAdminPort) error` | 客户查询 + 写 |
| content | `contentmcp.RegisterContentTools(reg *mcp.Registry, svc contentcontract.ContentService, store mcp.IdempotencyStore) error` | 内容 find/get/create/update/delete（`Tools(svc, svc, store)`，不做接口断言） |
| masterdata / plugin | 无工具 | — |

`tools.Freeze()` 只在启动层、全部注册完成后调用一次（原来在 `runAssembly` 里，位置不变）。

### 11.2 后台任务

| 模块 | 新签名 | 任务名 |
|---|---|---|
| analytics | `analyticsservice.BackgroundTasks(svc *Service) []lifecycle.BackgroundTask` | `analytics.retention`、`analytics.rollup` |
| membership | `membershipservice.BackgroundTasks(svc *Service) []lifecycle.BackgroundTask` | `membership.recalc` |
| plugin | `pluginservice.BackgroundTasks(svc *Service) []lifecycle.BackgroundTask` | `plugin.patrol` |
| ai / masterdata / comment / user / content | 无 | — |

启动层 `tasks = append(tasks, xxx.BackgroundTasks(svc)...)`，最后交给 `lifecycle.StartBackground(tasks)`；
stop 语义不变（逆序停止，每个任务自己返回 stop）。

### 11.3 readyz

本域八个模块**没有任何** `readyz.Backlog` 实现（改前也没有）：`/readyz` 的待收敛回执只汇总
page 与 presentation 两处（`pagehttp.RegisterPageBacklog` / `presentationhttp.RegisterPresentationBacklog`）。
所以本域无需向 `readyz.Registry` 登记任何东西。

### 11.4 fanout（发布依赖失效）

- content 的失效口是构造参数：`NewService(db, invalidator contentcontract.DependencyInvalidator, store)`，
  启动层传 `*publish.Fanout`（唯一实现方）。
- `*publish.Fanout` 自身由启动层建立，`RequireSources(publish.SourceTypePage, publish.SourceTypePresentation)`
  也在启动层收尾调用（原来在 `runAssembly` 里，位置不变）。

### 11.5 包级副作用

| 原位置 | 现在谁做 | 新签名 |
|---|---|---|
| `SetupUserRoutes` 内部初始化访客 Cookie 存储 | 启动层，且必须早于任何访客路由 | `userhttp.SetupVisitorSessionStore() error` |
| `SetupUserRoutes` 内部设置 AccessGuard 登录探针 | 启动层，构造 service 后 | `userhttp.SetVisitorLoginProbe(svc usercontract.UserService)` |
| analytics 路由内部读 `analytics.pepper` 并 Warn | 启动层算盐 + 打印；文案仍归 service 包 | `analyticsservice.ResolveAnonSalt(independent, sessionSecret string) (salt string, independentSalt bool)`、`analyticsservice.SaltWarnings(configured, salt string, independent bool) []string` |
| ai 路由内部读 `app.secret` | 启动层读配置快照 `cfg.App.Secret`（`config.Current()`），作 `NewService` 第 2 参 | `aiservice.NewService(db, cipherSecret string, calls CallLogWriter)` |
| ai 路由内部填充权限索引槽 | 启动层收尾读库策略 | `aihttp.PermIndexFromPolicy() *mw.PermIndex` |

### 11.6 跨模块 setter → 构造参数

| 旧 setter | 新构造参数 |
|---|---|
| `analytics.Service.SetProjects` | `NewService(db, projects, pepper)` 第 2 参 |
| `comment.Service.SetEntityPolicy` | `NewService(db, entityTypes, policy)` 第 3 参（nil = 一律进审核） |
| `membership.Service.SetPurchaseSource` | `NewService(db, projects, purchases)` 第 3 参 |
| `plugin.Service.SetAdminAuthz` | `NewService(db, adminAuthz)` 第 2 参 |
| `content.Service.SetDependencyInvalidator` / `SetContentStore` | `NewService(db, invalidator, store)` |
| `user.Service.SetCustomer*` / 客户页的六个 Setter | `NewCustomerPageHandle(users, orders, projects, CustomerPagePorts{...})` |
| `ai.Service.SetCipherSecret` | `NewService(db, cipherSecret, calls)` |
| `ai.Service.SetCallLogWriter` | `NewService` 第 3 参 |
| `ai.SessionService.SetChatPort / SetToolProvider / SetCallLogReader / SetToolCallLogWriter / SetToolCallLogReader` | `NewSessionService(db, chat, tools, callLog, toolCalls, toolLog)` |
| `ai.AccessTokenService.SetScopeValidator` | `NewAccessTokenService(db, scopeOK)` 第 2 参 |
| `aihttp.McpEndpoint.SetAccountAuthorizer / SetConfigReader` | `NewMcpEndpoint(tokens, registry, recorder, authorize, config)` 五个构造参数 |
| `contenthttp.Handle.SetCollectionSchemas` | `NewHandle(svc contentcontract.ContentService, collections core.CollectionSchemaProvider)` 第 2 参 |
| `contenthttp.articlePageHandle.SetArticleLinkLocator` | 删除：`NewArticlePageHandle` 内部对 `instances` 做 `presentationcontract.PublishedEntityLocator` 断言并自行填好；未实现就没有内链路径建议 |
| `aihttp.TokenHandle` 的配置注入 | `NewTokenHandle(svc, cfg)` |

保留的两个测试缝：`aiservice.Service.SetHTTPClient`、`comment.Service.SetTimeSource`。

### 11.7 幂等 store（全仓唯一一份）

`func aiservice.NewToolIdempotencyStore(db *gorm.DB) *ToolIdempotencyStore`。启动层建一次，
把同一个值传给 `contentmcp.RegisterContentTools` 与 product 的写工具注册；任何模块都不得自建第二份。

## 12. 未动的业务事实

- Casbin：权限仍只由数据库 `sys_casbin_rule` 决定，路由注册不写权限码；页面鉴权仍用 `mw.PageAuthz(obj)`。
- 发布链：`*publish.Fanout` 仍是内容变更失效的唯一实现，只是改为构造参数。
- 取消/停止：后台任务仍返回 stop，`lifecycle.StartBackground` 逆序停止的语义不变；会员日结 `recalcStop` 幂等语义保留。
