# 显式构造地基（explicit construction foundation）

**权威内容**：`pkg/wiring` 退役后的构造与装配契约。模块路由文件、应用启动层、集成测试一律按本文件落码；与旧规则（`init` 注册 + 能力容器）冲突时以本文件为准。历史与逐模块进度看 git，不写进本文。

## 判据（五条，缺一条即视为没改完）

1. **构造**：`service.NewService(db *gorm.DB, ...配置/跨模块契约) *Service`。`db` 在最前，Model 在构造函数内部组合。`NewService(model)` 形态全部消失，装配层不再 import 任何模块的 `model` 包。
2. **路由**：`Setup<Mod>Routes(g *mw.RouteGroup, svc *<mod>service.Service)`。只 NewHandle + 注册端点；`g == nil || svc == nil` 直接返回；函数内不读 db、不读配置、不返回能力、不启动任务。
3. **页面**：`Setup<Mod>Pages(adminPages *gin.RouterGroup, ...业务依赖)`。后台页与工作台页组由启动层建好传入；**页面函数不再收 `*mw.Registry`**（该类型只为旧签名保留，新代码不传）。
4. **后台任务**：`BackgroundTasks(svc *<mod>service.Service) []lifecycle.BackgroundTask`，模块只描述循环，启动与停止由启动层统一 `lifecycle.StartBackground`。
5. **包级副作用与跨模块 setter 不藏在构造函数/路由里**：模块交出可被显式调用的纯函数（工具清单、任务切片、注册函数、边函数），启动层按 §3 的顺序逐条调用。

## 各模块对外签名

### project
```go
// service
func NewService(db *gorm.DB) *Service
// inbound/http
func SetupProjectRoutes(g *mw.RouteGroup, svc *projectservice.Service)      // /api/project/* 与 /api/theme/*
func SetupProjectPages(adminPages, workbenchPages *gin.RouterGroup,
    svc projectcontract.ProjectService, pages pagecontract.PageService,
    blocks blockcontract.BlockService, dict sysconfigcontract.DictReader)
func BackgroundTasks(svc *projectservice.Service) []lifecycle.BackgroundTask // project.default-themes
```

### publication
```go
func NewService(db *gorm.DB) *Service                                        // service
func SetupPublicationRoutes(g *mw.RouteGroup, svc *pubservice.Service)       // /api/publication/*
```

### artifact
```go
func NewService(db *gorm.DB) *Service
func SetupArtifactRoutes(g *mw.RouteGroup, svc *artifactservice.Service)     // /api/artifact/detail
```

### media
```go
func NewService(db *gorm.DB) *Service                                        // 内部组合三个 Model
func SetupMediaRoutes(g *mw.RouteGroup, svc *mediaservice.Service)
func SetupMediaPages(adminPages *gin.RouterGroup)                            // GET /admin/media
func BackgroundTasks(svc *mediaservice.Service) []lifecycle.BackgroundTask   // media.reconcile
// 启动层另需显式调用（包级副作用）：
mediaservice.RegisterVariantTaskHandler(db)                                  // 变体队列处理器
```

### blueprint
```go
func NewService(db *gorm.DB) *Service
func SetupBlueprintRoutes(g *mw.RouteGroup, svc *blueprintservice.Service)
```

### mail
```go
// service：签名密钥随构造交出，不再由路由读配置再 SetCipherSecret
func NewService(db *gorm.DB, cipherSecret string) *Service
// inbound/http
func SetupMailRoutes(g *mw.RouteGroup, svc *mailservice.Service)             // /api/mail/**
func SetupMailPages(adminPages *gin.RouterGroup, svc mailcontract.MailService) // /admin/mail/**
func SetupTrackingRoutes(router *gin.Engine, svc mailcontract.TrackingService) // 访客面 /_t/o|/_t/c|/_t/u
func BackgroundTasks(svc *mailservice.Service) []lifecycle.BackgroundTask     // mail.retention / mail.automation
func RegisterMCP(reg *mcp.Registry, svc mailcontract.MailService) error       // 五组营销工具注册到平台注册表
// 启动层另需显式调用（包级副作用）：
mailservice.RegisterMailTaskHandler(db, secret)
mailservice.RegisterMailTrackTaskHandler(db)
mailservice.RegisterMailAutomationTaskHandler(db, secret)
```

### webhook
```go
func NewService(db *gorm.DB, cipherSecret string) *Service
func SetupWebhookRoutes(g *mw.RouteGroup, svc *webhookservice.Service)
func BackgroundTasks(svc *webhookservice.Service) []lifecycle.BackgroundTask // webhook.replay
// 启动层另需显式调用：
webhookservice.RegisterWebhookTaskHandler(db, secret)
```

### sysconfig
```go
func NewService(db *gorm.DB, onChanged func()) *Service   // onChanged 由启动层给出，见 §3
func SetupSysConfigRoutes(g *mw.RouteGroup, svc *sysconfigservice.Service)
func SetupSysConfigPages(adminPages *gin.RouterGroup, h *AdminHandle)
func RegisterI18nValueLoader(svc *sysconfigservice.Service)   // 启动层构造服务后调用一次：i18n 运行期读数取自系统配置
```

### admin
```go
func NewService(db *gorm.DB) *Service                       // service；已满足 db 优先
// inbound/http
func SetupAdminRoutes(g *mw.RouteGroup, svc *adminservice.Service)  // /api/admin|role|permission|menu|dept|datarule|i18n
func SetupAdminPages(adminPages *gin.RouterGroup,
    admins admincontract.AdminService, roles admincontract.RoleService,
    perms admincontract.PermService, menus admincontract.MenuService,
    depts admincontract.DeptService, rules admincontract.RuleService,
    pages pagecontract.PageService, dict sysconfigcontract.DictReader)
func SetupAdminShellPages(router *gin.Engine)                       // /admin/login
func SetupAdminDevLogin(router *gin.Engine, svc *adminservice.Service) // debug 模式的 /admin/dev-login（复用启动层服务，路由层不造实例）
func NewPermDirectory(svc admincontract.AuthzContextService) aicontract.PermDirectory
func BootstrapDataRule(svc *adminservice.Service, db *gorm.DB)      // datarule 域/provider/GORM 插件
func WireDataRuleDeptResolver(svc *adminservice.Service)            // builtin.SetDataRuleDeptResolver
func BackgroundTasks(svc *adminservice.Service) []lifecycle.BackgroundTask // admin.side_effect / admin.data_rule_snapshot
```
说明：`SetupAdminPages` 保留六组窄接口参数而不是一个复合接口——页面装配按职责取窄接口，`public/test/admin` 的逐角色假实现依赖这一点；运行期传同一个 `*adminservice.Service` 六次。

### build
```go
func NewService(db *gorm.DB) *Service                                // service
func SetupBuildRoutes(g *mw.RouteGroup, svc *buildservice.Service)   // /api/build/*
func BackgroundTasks(svc *buildservice.Service) []lifecycle.BackgroundTask // build.workers（2 个 worker）
// 跨模块 setter：page / presentation 都反过来依赖构建队列，只能在两者构造后显式接
func RegisterExecutors(svc *buildservice.Service,
    pages pagecontract.PageService,
    instances presentationcontract.PresentationService) error   // page / presentation / menu_stale 三个执行体
```

## 启动层接线顺序（routers）

业务依赖边（`A → B` 读作「A 的构造/装配需要 B 已存在」）：

```text
admin                    → 无（只依赖 db）
sysconfig                → page（仅 onChanged 回调，延迟绑定）
build                    → page、presentation（RegisterExecutors，构造后）
admin 页面               → sysconfig(DictReader)、page
mail / webhook           → config(app.secret)
其余模块                 → 只有 db
```

```go
// 平台句柄
api := router.Group("/api")
authorized := mw.NewRouteGroup(api.Group("", builtin.SessionAuthMiddleware(),
    builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(), builtin.CasbinMiddleware()))

// 1) admin 先立：后台页组与权限上下文都由它派生
adminSvc := adminservice.NewService(db)
adminhttp.BootstrapDataRule(adminSvc, db)
adminhttp.SetupAdminRoutes(authorized, adminSvc)
adminhttp.WireDataRuleDeptResolver(adminSvc)
permDirectory := adminhttp.NewPermDirectory(adminSvc) // → ai 入口
adminPages := router.Group("/admin", view.HTMLPage, builtin.SessionAuthMiddleware(),
    builtin.CSRFMiddleware(), adminctx.PermContextMiddleware(adminSvc))
workbenchPages := router.Group("", view.HTMLPage, builtin.SessionAuthMiddleware(),
    builtin.CSRFMiddleware(), adminctx.PermContextMiddleware(adminSvc))
adminhttp.SetupAdminShellPages(router)
adminhttp.SetupAdminDevLogin(router, adminSvc) // debug 模式下才挂
tasks = append(tasks, adminhttp.BackgroundTasks(adminSvc)...)

// 2) sysconfig 先于 page：onChanged 里延迟取 page，避免构造期成环
var pages pagecontract.PageService
sysSvc := sysconfigservice.NewService(db, func() {
    i18n.Invalidate()
    if pages == nil {
        return
    }
    if err := pages.MarkStaleForI18n(context.Background()); err != nil {
        logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
    }
})
sysconfighttp.SetupSysConfigRoutes(authorized, sysSvc)
sysconfighttp.SetupSysConfigPages(adminPages, sysconfighttp.NewAdminHandle(sysSvc))

// 3) page / presentation 构造后回填，再完成依赖它们的边
pages = pagehttp.NewService(db /*, sysSvc 作为 DictReader */)
buildSvc := buildservice.NewService(db)
if err := buildhttp.RegisterExecutors(buildSvc, pages, presentations); err != nil {
    panic(err)
}

// 4) 其余模块：构造 → 挂端点 → 挂页面 → 收集任务
projectSvc := projectservice.NewService(db)
projecthttp.SetupProjectRoutes(authorized, projectSvc)
projecthttp.SetupProjectPages(adminPages, workbenchPages, projectSvc, pages, blocks, sysSvc)
tasks = append(tasks, projecthttp.BackgroundTasks(projectSvc)...)
// publication / artifact / media / blueprint / mail / webhook 同形

// 5) 全局副作用（全部显式，一次调用）
mediaservice.RegisterVariantTaskHandler(db)
webhookservice.RegisterWebhookTaskHandler(db, secret)
mailservice.RegisterMailTaskHandler(db, secret)
mailservice.RegisterMailTrackTaskHandler(db)
mailservice.RegisterMailAutomationTaskHandler(db, secret)
sysconfighttp.RegisterI18nValueLoader(sysSvc)
if err := mailhttp.RegisterMCP(toolReg, mailSvc); err != nil {
    panic(err)
}
toolReg.Freeze()

// 6) 后台任务统一启动（收集完再启动）
backgroundStop := lifecycle.StartBackground(ctx, tasks...)
```

## 启动层必须显式承接的副作用（逐条）

| 副作用 | 谁提供 | 现状 |
|---|---|---|
| 变体队列处理器 | `mediaservice.RegisterVariantTaskHandler(db)` | 路由已移除，待启动层调用 |
| webhook 投递重试处理器 | `webhookservice.RegisterWebhookTaskHandler(db, secret)` | 同上 |
| 邮件三组队列处理器 | `mailservice.RegisterMailTaskHandler / RegisterMailTrackTaskHandler / RegisterMailAutomationTaskHandler` | 同上（本批改完） |
| i18n 运行值加载器 | `sysconfighttp.RegisterI18nValueLoader(svc)`（内部 `i18n.SetValueLoader`） | 本批已导出 |
| datarule 域/provider/GORM 插件 | `adminhttp.BootstrapDataRule(svc, db)` | 本批导出 |
| 数据权限部门解析器 | `adminhttp.WireDataRuleDeptResolver(svc)` | 本批导出 |
| 构建执行体 | `buildhttp.RegisterExecutors(svc, pages, instances)` | 本批导出 |
| MCP 工具 | `mailhttp.MCPTools(svc)` 返回五组合并清单，启动层 `toolReg.RegisterAll`（project/media 的 `inbound/mcp` 目前无注册点，保持不注册） | 本批已导出 |
| 结构模板候选注入（project 反向端口） | 启动层在 contenttemplate 构造后调用 `projectSvc.SetStructureTemplateOptionsPort(...)` | 路由无注入点，需启动层接 |
| 语言退休端口（project 反向端口） | 启动层在 page 构造后调用 `projectSvc.SetLocaleRetirePort(...)` | 同上 |
| readyz / publish fanout | 这 10 个模块都不注册，仍归平台 | 无需改动 |

## 本批落地清单（module 侧，代码已改完）

十个模块的生产代码与模块内测试均已按上文签名改完；`internal/module/{project,publication,artifact,media,blueprint,mail,webhook,sysconfig,admin,build}` 内 `pkg/wiring` 引用为零、`init()` 注册为零。启动层需要接的每一项：

| 模块 | 启动层必须调用 |
|---|---|
| artifact | `SetupArtifactRoutes(authorized, artifactservice.NewService(db))` |
| blueprint | `SetupBlueprintRoutes(authorized, blueprintservice.NewService(db))` |
| publication | `SetupPublicationRoutes(authorized, pubservice.NewService(db))` |
| media | `SetupMediaRoutes`、`SetupMediaPages(adminPages)`、`BackgroundTasks`、`mediaservice.RegisterVariantTaskHandler(db)` |
| project | `SetupProjectRoutes`、`SetupProjectPages(adminPages, workbenchPages, svc, pages, blocks, dict)`、`BackgroundTasks` |
| admin | `BootstrapDataRule`、`SetupAdminRoutes`、`WireDataRuleDeptResolver`、`SetupAdminPages(adminPages, svc×6, pages, dict)`、`SetupAdminShellPages(router)`、debug 时 `SetupAdminDevLogin(router, adminSvc)`、`BackgroundTasks`、`NewPermDirectory` |
| sysconfig | `SetupSysConfigRoutes`、`SetupSysConfigPages(adminPages, NewAdminHandle(svc))`、`RegisterI18nValueLoader` |
| build | `SetupBuildRoutes`、`RegisterExecutors(svc, pages, instances)`、`BackgroundTasks` |
| mail | `SetupMailRoutes`、`SetupMailPages(adminPages, svc)`、`SetupTrackingRoutes(router, svc)`、`BackgroundTasks`、`MCPTools(svc)` 取得清单后由启动层 `toolReg.RegisterAll(...)`、三个 `Register*TaskHandler` |
| webhook | `SetupWebhookRoutes`、`BackgroundTasks`、`RegisterWebhookTaskHandler(db, secret)` |

接线注意：
- 路由首参是**已挂鉴权链**的 `*mw.RouteGroup`；模块内部只再叠 `SessionAuth` 等业务前段，不重复 Casbin。
- `adminPages` / `workbenchPages` 由启动层建（`view.HTMLPage` + `SessionAuth` + `CSRF` + `adminctx.PermContextMiddleware(adminSvc)`）；模块不建组、不注册具名句柄。
- mail / webhook 的 `app.secret` 由启动层读配置后作为构造参数；`SetCipherSecret` 只保留给运行期/测试替换。
- admin 的 dev-login 复用已构造的 `adminSvc`，路由层不新建服务实例。
- 模块内测试同样按新签名调用；admin 的路由注册测试用 `adminservice.NewService((*gorm.DB)(nil))`（只验路由，不碰库）。

## 受影响的调用点（public/test 归集成方）

以下调用点随签名变化需同步（模块内测试由本批改）：

- `buildservice.NewService(buildmodel.NewModel(db))` → `buildservice.NewService(db)`：
  `public/test/build/feature/build_menu_stale_test.go:36`、`build_queue_test.go:27`、
  `public/test/navigation/feature/navigation_write_ports_fixture_test.go:62`、`public/test/navigation/unit/navigation_service_test.go:62`、
  `public/test/page/unit/helper_test.go:107`、`public/test/page/unit/page_overflow_rebuild_test.go:38`、
  `public/test/presentation/feature/menu_input_fence_test.go:85,140`、`public/test/presentation/feature/navigation_write_ports_test.go:108`、
  `public/test/presentation/unit/navigation_translation_ports_test.go:37`、`public/test/presentation/unit/navigation_translation_stale_test.go:138`、
  `public/test/presentation/unit/presentation_service_test.go:113`、`public/test/rls/rls_navigation_scope_test.go:56`
- `mailservice.NewService(mailmodel.NewMailModel(db))` → `mailservice.NewService(db, secret)`：
  `public/test/mail/feature/mail_page_test.go:35,118`、`public/test/mail/i18npage/mail_pagination_i18n_en_test.go:86`、
  `public/test/mail/feature/contact_import_test.go:33`、`contact_import_batching_test.go:60`、
  `public/test/feature/mail_split_routes_casbin_test.go:870`（此处原来就另调 `SetCipherSecret`，方法保留）
- `adminhttp.SetupAdminPages(mw.NewRegistry(), pages, …)` → 去掉首个 `reg` 参数：
  `public/test/admin/feature/admin_i18n_stale_test.go:39,40`、`admin_i18n_browser_test.go:38`、
  `admin_i18n_page_render_test.go:55`、`admin_i18n_edit_drawer_test.go:36`、`public/test/feature/admin_pages_casbin_guard_test.go:149`
- `adminhttp.SetupAdminRoutes(support.NewCaps(db, engine, api))` → `adminhttp.SetupAdminRoutes(api, adminservice.NewService(db))`：
  `public/test/feature/api_auth_test.go:87`、`public/test/feature/mail_split_routes_casbin_test.go:134`、
  `public/test/feature/admin_pages_casbin_guard_test.go:132`、`public/test/navigation/feature/navigation_translation_authz_test.go:121`、
  `public/test/admin/feature/admin_i18n_json_write_test.go:59`、`public/test/publication/feature/seo_audit_json_test.go:110`
- `projecthttp.SetupProjectRoutes(caps)` → `projecthttp.SetupProjectRoutes(api, projectservice.NewService(db))`：
  `public/test/feature/api_auth_test.go:95`
- `projecthttp.SetupProjectPages(mw.NewRegistry(), nil, workbench, …)` → 去掉 `reg`：
  `public/test/workbench/feature/workbench_panel_guard_test.go:48`

按 `rg -F` 统计（含重复）：`projectservice.NewService` 120、`artifactservice.NewService` 27、`pubservice.NewService` 26、`buildservice.NewService` 13、`mediaservice.NewService` 6、`mailservice.NewService` 6、`sysconfigservice.NewService` 4、`webhookservice.NewService` 3、`blueprintservice.NewService` 3；`SetupAdminPages` 7、`SetupAdminRoutes` 6、`SetupProjectPages` 2、`SetupProjectRoutes/SetupPublicationRoutes/SetupMediaRoutes/SetupMailRoutes/SetupTrackingRoutes` 各 1。改法：`NewService(model)` → `NewService(db)`（mail 补 secret），页面函数去掉首个 `reg` 实参，路由函数把 `caps` 换成 `(api, svc)`。公共夹具（`public/test/support` 的 `NewCaps`）随 wiring 一起退役，集成方收尾统一删。

## 集成方收尾（启动层与门禁）

- `public/test/architecture/controller_shape_test.go` 两条台账随本次重构失效，必须删掉（双向台账把「登记了但已达标或不复存在」判失败）：第 123 行 `"internal/module/admin/inbound/http/admin_pages_router.go:SetupAdminPages"`（页面函数已达标）、第 131 行 `"internal/module/mail/inbound/http/mail_page_router.go:setupMailPageRoutes"`（已改名导出为 `SetupMailPages` 且达标）。
- `internal/routers` 仍按旧容器装配（`modules.go` 12 处 `wiring.`）：十个模块已不再向容器 `Provide` 任何能力，接线必须整体换成上面的显式顺序才可运行。
- `public/test/support` 的能力容器夹具随 `pkg/wiring` 一并退役，`NewCaps` 的调用点按上节直改为「engine + svc」。

## 禁止

- 新容器、全站 `Context`、`module.New` 装配层、兼容包装或双轨签名。
- 任何形式的 `init()` 注册、包级可变的“谁登记谁提供”表、字符串能力键。
- 路由函数里构造服务（`NewModel/NewService`）、读 `config`、注册 MCP 工具、启动循环。
