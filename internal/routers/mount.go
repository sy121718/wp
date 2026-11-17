package routers

import (
	"context"

	"github.com/gin-gonic/gin"

	"go_wp/config"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aimcp "go_wp/internal/module/ai/inbound/mcp"
	aiservice "go_wp/internal/module/ai/service"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	analyticsmcp "go_wp/internal/module/analytics/inbound/mcp"
	analyticsservice "go_wp/internal/module/analytics/service"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	artifactservice "go_wp/internal/module/artifact/service"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blockservice "go_wp/internal/module/block/service"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	blueprintservice "go_wp/internal/module/blueprint/service"
	buildhttp "go_wp/internal/module/build/inbound/http"
	buildservice "go_wp/internal/module/build/service"
	carthttp "go_wp/internal/module/cart/inbound/http"
	"go_wp/internal/module/cart/outbound/mockpaypal"
	cartservice "go_wp/internal/module/cart/service"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	commentmcp "go_wp/internal/module/comment/inbound/mcp"
	commentservice "go_wp/internal/module/comment/service"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentmcp "go_wp/internal/module/content/inbound/mcp"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/mediaatt"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	inventoryservice "go_wp/internal/module/inventory/service"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	mailservice "go_wp/internal/module/mail/service"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	masterdataservice "go_wp/internal/module/masterdata/service"
	mediahttp "go_wp/internal/module/media/inbound/http"
	mediaservice "go_wp/internal/module/media/service"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navsource "go_wp/internal/module/navigation/outbound/source"
	navigationservice "go_wp/internal/module/navigation/service"
	orderhttp "go_wp/internal/module/order/inbound/http"
	"go_wp/internal/module/order/outbound/currencydict"
	pagecontract "go_wp/internal/module/page/contract"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pluginhttp "go_wp/internal/module/plugin/inbound/http"
	pluginservice "go_wp/internal/module/plugin/service"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	producttemplates "go_wp/internal/module/product/outbound/contenttemplate"
	productdetail "go_wp/internal/module/product/outbound/detailtemplate"
	productinventory "go_wp/internal/module/product/outbound/inventory"
	productpublish "go_wp/internal/module/product/outbound/publishrecord"
	productservice "go_wp/internal/module/product/service"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	publicationservice "go_wp/internal/module/publication/service"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchaseservice "go_wp/internal/module/purchase/service"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	userhttp "go_wp/internal/module/user/inbound/http"
	usermcp "go_wp/internal/module/user/inbound/mcp"
	userservice "go_wp/internal/module/user/service"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	webhookservice "go_wp/internal/module/webhook/service"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/pipeline"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"strings"
)

// mountModules 按依赖顺序构造实例，循环端口在启动任务之前接齐。
func (a *assembly) mountModules() {
	db := a.db
	cfg, err := config.GetViper()
	if err != nil {
		panic(err)
	}
	secret := cfg.GetString("app.secret")
	adminMod := adminhttp.NewAdminModule(adminhttp.AdminConfig{DB: db})
	admins := adminMod.Service
	projects := projectservice.NewService(db)
	artifacts := artifactservice.NewService(db)
	publications := publicationservice.NewService(db)
	media := mediaservice.NewService(db)
	blueprints := blueprintservice.NewService(db)
	builds := buildservice.NewService(db)
	mail := mailservice.NewService(db, secret)
	webhooks := webhookservice.NewService(db, secret)
	plugins := pluginservice.NewService(db, admins)
	masterdata := masterdataservice.NewService(db, projects)
	store := i18n.NewDBContentStore(db)
	content := contentservice.NewService(db, a.fanout, store)
	collections, err := contentservice.NewCollectionRegistry(content)
	if err != nil {
		panic(err)
	}
	entities, err := contentservice.NewEntitySourceRegistry(content)
	if err != nil {
		panic(err)
	}
	templates := contenttemplateservice.NewService(db, projects, entities)
	blockMod := blockhttp.NewBlockModule(blockhttp.BlockConfig{DB: db, Projects: projects})
	blocks := blockMod.Service
	navigation := navigationservice.NewService(db, projects)
	productMod := producthttp.NewProductModule(producthttp.ProductConfig{
		DB: db, Projects: projects, MasterData: masterdata, ContentStore: store,
	})
	products := productMod.Service

	inventoryMod := inventoryhttp.NewInventoryModule(inventoryhttp.InventoryConfig{
		DB: db, Projects: projects, CipherSecret: secret, Attachments: mediaatt.New(media),
	})
	inventories := inventoryMod.Service

	inventoryMod.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})
	productMod.Link(productservice.ProductLinkDeps{
		Inventory: inventories, InventoryService: inventories, Availability: inventories,
	})
	membershipMod := membershiphttp.NewMembershipModule(membershiphttp.MembershipConfig{DB: db, Projects: projects})
	members := membershipMod.Service
	users := userservice.NewService(db, mail, cfg.GetString("app.name"))
	var pages pagecontract.PageService
	settings := sysconfigservice.NewService(db, func() {
		i18n.Invalidate()
		if err := pages.MarkStaleForI18n(context.Background()); err != nil {
			logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
		}
	})
	stock := orderstock.New(inventories)
	orderMod := orderhttp.NewOrderModule(orderhttp.OrderConfig{
		DB:              db,
		Product:         products,
		Stock:           stock,
		StockRows:       stock,
		Guest:           users,
		Webhooks:        webhooks,
		Projects:        projects,
		Warehouses:      orderstock.NewWarehouseResolver(inventories),
		WarehouseSource: orderstock.NewWarehouseSource(inventories),
		StockProbe:      orderstock.NewShipProbe(inventories, products),
		Currencies:      currencydict.New(settings),
		Membership:      members,
		LinkMembership:  membershipMod.LinkPurchaseSource(),
	})
	orders := orderMod.Service
	purchases := purchaseservice.NewService(db, projects, purchasestock.New(inventories, inventories, inventories), products, masterdata)
	countries := checkoutcountries.New(settings)
	pageMod := pagehttp.NewPageModule(pagehttp.PageModuleConfig{
		DB:                db,
		Artifacts:         artifacts,
		Publications:      publications,
		Projects:          projects,
		Blocks:            blocks,
		Plugins:           plugins,
		Collections:       collections,
		Navigation:        navigation,
		Media:             media,
		Blueprints:        blueprints,
		BuildQueue:        builds,
		Products:          products,
		StructureTemplate: ctports.NewStructureTemplate(templates),
		CheckoutCountries: countries.Countries,
	})
	pageSvc := pageMod.Service
	pages = pageSvc

	presentationMod := presentationhttp.NewPresentationModule(presentationhttp.PresentationModuleConfig{
		DB:                db,
		Templates:         templates,
		Entities:          entities,
		Projects:          projects,
		Blocks:            blocks,
		Publications:      publications,
		Page:              pageSvc,
		LinkPage:          pageMod.LinkPage(),
		BuildQueue:        builds,
		MediaProbe:        media.ProbeImageVariants,
		CheckoutCountries: countries.Countries,
		Collections:       collections,
		ContentStore:      store,
		Products:          products,
		Navigation:        navigation,
		Plugins:           plugins,
	})
	instances := presentationMod.Service
	media.SetStaleMarkers(pageSvc, instances)
	navigation.SetMenuStaleDispatcher(pipeline.NewMenuStaleAdapter(a.fanout))
	navigation.SetSourceResolver(navsource.New(pageSvc, content, instances, blocks))
	blockMod.Link(blockservice.BlockLinkDeps{
		StalePropagator: pageSvc.PropagateBlockStale,
		ReferenceSources: &blockservice.BlockReferenceSources{
			Pages:         pageSvc,
			Templates:     templates,
			Presentations: instances,
			Projects:      projects,
		},
	})
	templates.SetInvalidator(ctports.NewDependencyInvalidator(a.fanout))
	productMod.Link(productservice.ProductLinkDeps{
		PurchaseChecker:        orders,
		DependencyInvalidator:  a.fanout,
		WarehouseOptions:       productinventory.New(inventories),
		EntityTemplate:         producttemplates.New(templates),
		DetailTemplate:         productdetail.New(templates, instances, instances),
		PublishAttempt:         productpublish.NewWithAttempts(instances),
		TranslationStore:       i18n.NewContentWriter(db),
		TranslationInstances:   instances,
		I18nStaleMarker:        pageSvc,
		ArchiveInstanceEnsurer: instances,
		PublishedEntityLocator: instances,
	})
	cookieSecret, callbackSecret := carthttp.ResolveSecrets()
	carts := cartservice.NewService(orders, products, products, mockpaypal.New(callbackSecret), cookieSecret, members, projects)
	productMod.RegisterSources(entities, collections)
	templates.SetImpactSources(pageSvc, instances)
	projects.SetStructureTemplateOptionsPort(ctports.NewStructureTemplateOptions(templates))
	projects.SetTemplateExistencePort(templates)
	projects.SetLocaleRetirePort(pageSvc)
	comments := commentservice.NewService(db, commentservice.EntityTypes(), products)
	analytics := analyticsservice.NewService(db, projects, secret)
	calls := aiservice.NewCallLogPort(db)
	ai := aiservice.NewService(db, secret, calls)
	perms := aihttp.PermIndexFromPolicy()
	toolCalls := aiservice.NewToolCallLogPort(db)
	sessions := aiservice.NewSessionService(db, ai, aihttp.NewToolProvider(a.toolReg, aihttp.RouteAuthorizer(perms)), calls, toolCalls, toolCalls)
	permDirectory := adminhttp.NewPermDirectory(admins)
	tokens := aiservice.NewAccessTokenService(db, aihttp.NewScopeValidator(permDirectory, perms))
	recorder := aiservice.NewToolCallRecorder(toolCalls)
	workbench := workbenchservice.New(pageSvc, projects, blocks, templates, products)
	workbench.SetNavigationPicker(navigation)
	workbench.SetPlugins(plugins)
	adminPages := a.router.Group("/admin",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	workbenchPages := a.router.Group("",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	api := a.authorizedAPI
	adminMod.Setup(a.router, mw.NewRouteGroupIn(a.registry, a.api), adminPages,
		strings.EqualFold(cfg.GetString("server.mode"), "debug"),
		adminhttp.AdminPageDeps{Pages: pageSvc, Dict: settings})
	sysconfighttp.RegisterI18nValueLoader(settings)
	sysconfighttp.SetupSysConfigRoutes(api, settings)
	sysconfighttp.SetupSysConfigPages(adminPages, sysconfighttp.NewAdminHandle(settings))
	artifacthttp.SetupArtifactRoutes(api, artifacts)
	publicationhttp.SetupPublicationRoutes(api, publications)
	blueprinthttp.SetupBlueprintRoutes(api, blueprints)
	buildhttp.SetupBuildRoutes(api, builds)
	contenttemplatehttp.SetupContentTemplateRoutes(api, templates)
	pluginhttp.SetupPluginRoutes(api, adminPages, plugins)
	masterdatahttp.SetupMasterDataRoutes(api, adminPages, masterdata, projects)
	membershipMod.Setup(api, adminPages)
	if err := userhttp.SetupVisitorSessionStore(); err != nil {
		panic(err)
	}
	userhttp.SetupUserRoutes(a.router, api, users)
	userhttp.SetVisitorLoginProbe(users)
	orderMod.Setup(orderhttp.OrderSetupDeps{
		API:        api,
		Registry:   a.registry,
		Router:     a.router,
		AdminPages: adminPages,
		Projects:   projects,
		Products:   products,
		Warehouses: orderstock.NewWarehouseSource(inventories),
		Dict:       settings,
		StockAlerts: func(ctx context.Context, projectID string) (int, error) {
			res, err := inventories.StockAlert(ctx, projectID)
			if err != nil {
				return 0, err
			}
			return int(res.Alert), nil
		},
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	carthttp.SetupCartRoutes(a.router, a.registry, carts, users)
	carthttp.SetupCartCallbackRoute(a.router, carts)
	contenthttp.SetupContentRoutes(api, content, collections)
	contenthttp.SetupContentPages(adminPages, content, projects, templates, pageSvc, instances, i18n.NewContentWriter(db))
	contenthttp.SetupContentPublicRoutes(a.router, contentservice.NewPublicSearchService(content, products, instances))
	commenthttp.SetupCommentRoutes(api, adminPages, comments, projects)
	analyticshttp.SetupAnalyticsRoutes(a.router, api, adminPages, analytics, projects)
	aihttp.SetupAIRoutes(api, adminPages, a.router, ai, sessions, tokens, a.toolReg, settings, permDirectory, perms, recorder)
	workbenchHandle := workbenchhttp.New(workbench, pageSvc, projects, collections, instances, blueprints)
	workbenchHandle.SetNavigationPicker(navigation)
	workbenchHandle.SetInstanceOverrideDeps(instances)
	workbenchHandle.SetOverviewPorts(orders, analytics, pageSvc, settings)
	workbenchhttp.SetupWorkbenchRoutes(workbenchPages, workbenchHandle)
	userhttp.SetupCustomerPages(adminPages, users, orders, projects, members, orders, orders, orders, orders, members, members)
	projecthttp.SetupProjectRoutes(api, projects)
	projecthttp.SetupProjectPages(adminPages, workbenchPages, projects, pageSvc, blocks, settings)
	mediahttp.SetupMediaRoutes(api, media)
	mediahttp.SetupMediaPages(adminPages)
	mailhttp.SetupMailRoutes(api, mail)
	mailhttp.SetupTrackingRoutes(a.router, mail)
	mailhttp.SetupMailPages(adminPages, mail)
	webhookhttp.SetupWebhookRoutes(api, webhooks)
	inventoryMod.Setup(inventoryhttp.InventorySetupDeps{
		API: api, Registry: a.registry, AdminPages: adminPages,
		Projects: projects, Products: products,
	})
	purchasehttp.SetupPurchaseRoutes(api, purchases)
	purchasehttp.SetupPurchasePages(a.registry, adminPages, purchases, purchasestock.New(inventories, inventories, inventories), projects, purchasestock.NewCatalog(products, inventories))
	productMod.Setup(producthttp.ProductSetupDeps{
		API: api, Router: a.router, Registry: a.registry, AdminPages: adminPages,
		Projects: projects, Templates: templates, Presentations: instances,
		Pages: pageSvc, Content: content,
	})
	contenttemplatehttp.SetupContentTemplatePages(a.registry, adminPages, templates, projects, products, content)
	blockMod.Setup(api, a.registry, adminPages, pageSvc)
	navigation.SetWritePorts(navigationservice.NewWriteDepsFromServices(pageSvc, instances, builds))
	navigationWriter, err := navigation.NewTranslationWriterFor(navigationservice.TranslationWriterWiring{Pages: pageSvc, Instances: instances, Queue: builds, Content: i18n.NewContentWriter(db)})
	if err != nil {
		panic(err)
	}
	navigationhttp.SetupNavigationRoutes(api, navigation, navigationWriter)
	navigationhttp.SetupNavigationPages(a.registry, adminPages, navigation, projects, blocks)
	pageMod.Setup(pagehttp.PageSetupDeps{
		API:            api,
		AdminPages:     adminPages,
		WorkbenchPages: workbenchPages,
		Backlog:        a.backlog,
		Fanout:         a.fanout,
	})
	presentationMod.Setup(presentationhttp.PresentationSetupDeps{
		API:     api,
		Backlog: a.backlog,
		Fanout:  a.fanout,
	})
	if err := buildhttp.RegisterExecutors(builds, pageSvc, instances); err != nil {
		panic(err)
	}
	idem := aiservice.NewToolIdempotencyStore(db)
	if err := aimcp.Register(a.toolReg, func(name string) bool { _, ok := a.toolReg.Lookup(name); return ok }); err != nil {
		panic(err)
	}
	if err := analyticsmcp.RegisterTrafficTools(a.toolReg, analytics); err != nil {
		panic(err)
	}
	if err := commentmcp.RegisterCommentTools(a.toolReg, comments); err != nil {
		panic(err)
	}
	if err := membershipMod.RegisterTools(a.toolReg); err != nil {
		panic(err)
	}
	if err := usermcp.RegisterCustomerTools(a.toolReg, users); err != nil {
		panic(err)
	}
	if err := contentmcp.RegisterContentTools(a.toolReg, content, idem); err != nil {
		panic(err)
	}
	productMod.RegisterTools(a.toolReg, idem)
	inventoryMod.RegisterTools(a.toolReg, idem)
	orderMod.RegisterTools(a.toolReg, idem)
	blockMod.RegisterTools(a.toolReg, idem)
	navigationhttp.RegisterNavigationTools(a.toolReg, navigation)
	if err := pageMod.RegisterTools(a.toolReg); err != nil {
		panic(err)
	}
	mailTools, err := mailhttp.MCPTools(mail)
	if err != nil {
		panic(err)
	}
	if err := a.toolReg.RegisterAll(mailTools...); err != nil {
		panic(err)
	}
	mediaservice.RegisterVariantTaskHandler(db)
	webhookservice.RegisterWebhookTaskHandler(db, secret)
	mailservice.RegisterMailTaskHandler(db, secret)
	mailservice.RegisterMailTrackTaskHandler(db)
	mailservice.RegisterMailAutomationTaskHandler(db, secret)
	a.tasks = append(a.tasks, analyticsservice.BackgroundTasks(analytics)...)
	a.tasks = append(a.tasks, membershipMod.Tasks()...)
	a.tasks = append(a.tasks, pluginservice.BackgroundTasks(plugins)...)
	a.tasks = append(a.tasks, adminMod.Tasks()...)
	a.tasks = append(a.tasks, buildhttp.BackgroundTasks(builds)...)
	a.tasks = append(a.tasks, mailhttp.BackgroundTasks(mail)...)
	a.tasks = append(a.tasks, webhookhttp.BackgroundTasks(webhooks)...)
	a.tasks = append(a.tasks, mediahttp.BackgroundTasks(media)...)
	a.tasks = append(a.tasks, pageMod.Tasks()...)
	a.tasks = append(a.tasks, presentationMod.Tasks()...)

}
