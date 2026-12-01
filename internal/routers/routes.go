package routers

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/config"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	"go_wp/internal/module/admin/outbound/aipermdirectory"
	"go_wp/internal/module/admin/outbound/assignables"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blockservice "go_wp/internal/module/block/service"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	commentservice "go_wp/internal/module/comment/service"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/mediaatt"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	inventoryservice "go_wp/internal/module/inventory/service"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	mediaservice "go_wp/internal/module/media/service"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	"go_wp/internal/module/order/outbound/currencydict"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/captcha"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/view"
)

func SetupRoutes(router *gin.Engine, ready func() error) {
	SetupRoutesWithContext(context.Background(), router, ready)
}

// SetupRoutesWithContext 装配路由，并让后台循环挂在这个 ctx 上。
//
// 进程收尾时调用方先 cancel 再 Shutdown：循环在取消后立刻停止领取新任务，
// 不会出现「库已经关了，worker 还在领任务」。
// 不传 ctx 的 SetupRoutes 保留给测试与历史调用点，它等价于一个永不过期的 ctx。
func SetupRoutesWithContext(ctx context.Context, router *gin.Engine, ready func() error) {
	SetupRoutesWithRegistry(ctx, router, ready)
}

// SetupRoutesWithRegistry 与 SetupRoutesWithContext 相同，但把本次装配的登记索引交回调用方。
//
// 审计/契约工具要读「这一实例真正登记的绑定」，不能读包级默认实例：
// 默认实例只服务于没有装配索引的模块单测。
func SetupRoutesWithRegistry(ctx context.Context, router *gin.Engine, ready func() error) *mw.Registry {
	a := newAssembly(ctx, router)
	runAssembly(a, ready)
	if a == nil {
		return nil
	}
	return a.registry
}

// installModules 是应用装配里唯一的业务模块清单。
//
// 构造顺序只由依赖决定；模块自己的路由、页面、任务仍归模块入口。
func (a *assembly) installModules() {
	db := a.db
	cfg, err := config.GetViper()
	if err != nil {
		panic(err)
	}
	debug := strings.EqualFold(cfg.GetString("server.mode"), "debug")
	secret := cfg.GetString("app.secret")
	appName := cfg.GetString("app.name")

	adminMod := adminhttp.NewAdminModule(adminhttp.AdminConfig{DB: db})
	admins := adminMod.Service

	projectsMod := projecthttp.NewProjectModule(projecthttp.ProjectConfig{DB: db})
	projects := projectsMod.Service

	knowledgeMod := knowledgehttp.NewKnowledgeModule(knowledgehttp.KnowledgeConfig{DB: db, Projects: projects})
	knowledge := knowledgeMod.Service

	skillMod := skillhttp.NewSkillModule(skillhttp.SkillConfig{DB: db, Knowledge: knowledge, Projects: projects})

	artifactsMod := artifacthttp.NewArtifactModule(artifacthttp.ArtifactConfig{DB: db})
	artifacts := artifactsMod.Service

	publicationsMod := publicationhttp.NewPublicationModule(publicationhttp.PublicationConfig{DB: db})
	publications := publicationsMod.Service

	mediaMod := mediahttp.NewMediaModule(mediahttp.MediaConfig{DB: db})
	media := mediaMod.Service

	blueprintsMod := blueprinthttp.NewBlueprintModule(blueprinthttp.BlueprintConfig{DB: db})
	blueprints := blueprintsMod.Service

	buildsMod := buildhttp.NewBuildModule(buildhttp.BuildConfig{DB: db})
	builds := buildsMod.Service

	mailMod := mailhttp.NewMailModule(mailhttp.MailConfig{DB: db, Secret: secret})
	mail := mailMod.Service

	webhooksMod := webhookhttp.NewWebhookModule(webhookhttp.WebhookConfig{DB: db, Secret: secret})
	webhooks := webhooksMod.Service

	masterdataMod := masterdatahttp.NewMasterDataModule(masterdatahttp.MasterDataConfig{DB: db, Projects: projects})
	masterdata := masterdataMod.Service

	contentMod, err := contenthttp.NewContentModule(contenthttp.ContentConfig{
		DB: db, Invalidator: a.fanout,
	})
	if err != nil {
		panic(err)
	}
	collections := contentMod.Collections
	entities := contentMod.Entities

	templatesMod := contenttemplatehttp.NewContentTemplateModule(contenttemplatehttp.ContentTemplateConfig{
		DB: db, Projects: projects, Entities: entities,
	})
	templates := templatesMod.Service

	blocksMod := blockhttp.NewBlockModule(blockhttp.BlockConfig{DB: db, Projects: projects})
	blocks := blocksMod.Service

	navigationMod := navigationhttp.NewNavigationModule(navigationhttp.NavigationConfig{DB: db, Projects: projects})
	navigation := navigationMod.Service

	productsMod := producthttp.NewProductModule(producthttp.ProductConfig{
		DB: db, Projects: projects, MasterData: masterdata,
	})
	products := productsMod.Service

	inventoriesMod := inventoryhttp.NewInventoryModule(inventoryhttp.InventoryConfig{
		DB: db, Projects: projects, CipherSecret: secret, Attachments: mediaatt.New(media),
	})
	inventories := inventoriesMod.Service

	membershipMod := membershiphttp.NewMembershipModule(membershiphttp.MembershipConfig{DB: db, Projects: projects})
	members := membershipMod.Service

	usersMod := userhttp.NewUserModule(userhttp.UserConfig{
		DB: db, Mail: mail, SiteName: appName,
	})
	users := usersMod.Service

	var pageSvc *pageservice.Service
	sysconfigMod := sysconfighttp.NewSysConfigModule(sysconfighttp.SysConfigConfig{
		DB: db,
		OnChanged: func() {
			i18n.Invalidate()
			if pageSvc == nil {
				return
			}
			if err := pageSvc.MarkStaleForI18n(context.Background()); err != nil {
				logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
			}
		},
	})
	settings := sysconfigMod.Service

	stock := orderstock.New(inventories)
	ordersMod := orderhttp.NewOrderModule(orderhttp.OrderConfig{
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
	orders := ordersMod.Service

	purchasesMod := purchasehttp.NewPurchaseModule(purchasehttp.PurchaseConfig{
		DB:          db,
		Projects:    projects,
		Stock:       purchasestock.New(inventories, inventories, inventories),
		VariantCost: products,
		MasterData:  masterdata,
	})

	countries := checkoutcountries.New(settings)
	pageMod := pagehttp.NewPageModule(pagehttp.PageModuleConfig{
		DB:                db,
		Artifacts:         artifacts,
		Publications:      publications,
		Projects:          projects,
		Blocks:            blocks,
		Collections:       collections,
		Navigation:        navigation,
		Media:             media,
		Blueprints:        blueprints,
		BuildQueue:        builds,
		Products:          products,
		StructureTemplate: ctports.NewStructureTemplate(templates),
		CheckoutCountries: countries.Countries,
	})
	pageSvc = pageMod.Service
	publications.SetPagePathKinds(pageSvc)

	i18nMod := i18nhttp.NewModule(i18nhttp.Deps{Pages: pageSvc, Dict: settings})

	presentationsMod := presentationhttp.NewPresentationModule(presentationhttp.PresentationModuleConfig{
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
		Products:          products,
		Navigation:        navigation,
	})
	instances := presentationsMod.Service

	cartsMod := carthttp.NewCartModule(carthttp.CartConfig{
		Orders: orders, Product: products, Availability: products,
		Membership: members, ShippingPolicy: projects,
	})
	commentsMod := commenthttp.NewCommentModule(commenthttp.CommentConfig{
		DB: db, EntityTypes: commentservice.EntityTypes(), Policy: products,
	})
	analyticsMod := analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsConfig{
		DB: db, Projects: projects, Pepper: secret,
	})
	seoMod := seohttp.NewSeoModule(seohttp.SeoConfig{DB: db, CipherSecret: secret, Projects: projects})
	aiMod := aihttp.NewAIModule(aihttp.AIConfig{
		DB: db, Secret: secret, Tools: a.toolReg, Settings: settings,
		PermDirectory: aipermdirectory.New(admins),
	})
	workbenchMod := workbenchhttp.NewWorkbenchModule(workbenchhttp.WorkbenchConfig{
		Pages: pageSvc, Projects: projects, Blocks: blocks, Templates: templates,
		Products: products, Collections: collections, Instances: instances, Blueprints: blueprints,
		Articles: contentMod.Service,
	})

	adminPages := a.router.Group("/admin",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	workbenchPages := a.router.Group("",
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	p := &platform.Platform{
		DB: db, Router: a.router, API: a.authorizedAPI, BaseAPI: a.api,
		Registry: a.registry, AdminPages: adminPages, WorkbenchPages: workbenchPages,
		Backlog: a.backlog, Fanout: a.fanout, Tools: a.toolReg, Idem: aiMod.Idem,
	}

	inventoriesMod.Link(inventoryservice.InventoryLinkDeps{
		VariantWarehouseStocks: products,
	})
	mediaMod.Link(mediaservice.MediaLinkDeps{
		Page: pageSvc, Presentation: instances,
	})
	blocksMod.Link(blockservice.BlockLinkDeps{
		StalePropagator: pageSvc.PropagateBlockStale,
		ReferenceSources: &blockservice.BlockReferenceSources{
			Pages:         pageSvc,
			Templates:     templates,
			Presentations: instances,
			Projects:      projects,
		},
	})
	productsMod.Link(producthttp.ProductLinkDeps{
		Inventory:             inventories,
		PurchaseChecker:       orders,
		DependencyInvalidator: a.fanout,
		Templates:             templates,
		Presentations:         instances,
		PublishedPages:        pageSvc,
	})
	productsMod.RegisterSources(contentMod.Entities, contentMod.Collections)
	templatesMod.Link(contenttemplateservice.ContentTemplateLinkDeps{
		Invalidator: ctports.NewDependencyInvalidator(a.fanout),
		Pages:       pageSvc,
		Instances:   instances,
	})
	projectsMod.Link(projectservice.ProjectLinkDeps{
		StructureTemplates: ctports.NewStructureTemplateOptions(templates),
		TemplateExistence:  templates,
		LocaleRetire:       pageSvc,
	})
	workbenchMod.Link(workbenchservice.WorkbenchLinkDeps{
		Navigation: navigation,
	})
	if err := navigationMod.Link(navigationhttp.NavigationLinkDeps{
		Fanout: a.fanout, Pages: pageSvc, Instances: instances,
		Blocks: blocks, Contents: contentMod.Service, Builds: builds,
	}); err != nil {
		panic(err)
	}

	// AI 工具先登记：其注册器按已有名称跳过，必须让自带工具先占住名字。
	knowledgeMod.SetAI(aiMod.Service)
	seoMod.Service.SetSkillRunner(skillMod.Service)
	aiMod.Setup(p)
	adminMod.Setup(p, debug)
	sysconfigMod.Setup(p)
	artifactsMod.Setup(p)
	publicationsMod.Setup(p)
	blueprintsMod.Setup(p)
	buildsMod.Setup(p)
	masterdataMod.Setup(p)
	membershipMod.Setup(p)
	ordersMod.Setup(orderhttp.OrderSetupDeps{
		Platform:    p,
		Projects:    projects,
		Products:    products,
		Warehouses:  orderstock.NewWarehouseSource(inventories),
		Dict:        settings,
		Assignables: assignables.New(adminMod.Service),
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
	cartsMod.Setup(carthttp.CartSetupDeps{
		Platform: p,
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	contentMod.Setup(contenthttp.ContentSetupDeps{
		Platform: p,
		Projects: projects, Templates: templates, Pages: pageSvc,
		Instances: instances, SearchProducts: products, PublishedEntities: instances,
	})
	commentsMod.Setup(p, projects)
	analyticsMod.Setup(p, projects)
	seoMod.Setup(p)
	knowledgeMod.Setup(p)
	skillMod.Setup(p)
	workbenchMod.Setup(workbenchhttp.WorkbenchSetupDeps{
		Platform: p, Orders: orders, Analytics: analyticsMod.Service,
		PageKinds: pageSvc, Currencies: settings,
	})
	if err := usersMod.Setup(userhttp.UserSetupDeps{
		Platform: p,
		Orders:   orders, Growth: orders, Segments: orders,
		Rfm: orders, Cohort: orders,
		Projects: projects, Membership: members,
		MembershipAdmin: members, MembershipTiers: members,
	}); err != nil {
		panic(err)
	}
	projectsMod.Setup(projecthttp.ProjectSetupDeps{
		Platform: p, Pages: pageSvc, Blocks: blocks, Dict: settings,
	})
	mediaMod.Setup(p)
	mailMod.SetAssignables(assignables.New(adminMod.Service))
	mailMod.Setup(p)
	webhooksMod.Setup(p)
	inventoriesMod.Setup(inventoryhttp.InventorySetupDeps{
		Platform: p, Projects: projects, Products: products,
	})
	purchasesMod.Setup(purchasehttp.PurchaseSetupDeps{
		Platform:    p,
		Stock:       purchasestock.New(inventories, inventories, inventories),
		Projects:    projects,
		Catalog:     purchasestock.NewCatalog(products, inventories),
		Assignables: assignables.New(adminMod.Service),
	})
	productsMod.Setup(producthttp.ProductSetupDeps{
		Platform: p,
		Projects: projects, Templates: templates, Presentations: instances,
		Pages: pageSvc, Content: contentMod.Service,
		Assignables: assignables.New(adminMod.Service),
	})
	templatesMod.Setup(contenttemplatehttp.ContentTemplateSetupDeps{
		Platform: p,
		Projects: projects, Products: products, Contents: contentMod.Service,
		Assignables: assignables.New(adminMod.Service),
	})
	blocksMod.Setup(p, pageSvc)
	navigationMod.Setup(navigationhttp.NavigationSetupDeps{Platform: p, Blocks: blocks})
	pageMod.Setup(pagehttp.PageSetupDeps{Platform: p})
	// 站点表单提交（core.form 收件）挂访客面：访客身份 + CSRF 与 analytics 同源的
	// pepper 由组合根显式给出，中间件与 orders 的 PublicMiddleware 同模式。
	presentationsMod.Setup(presentationhttp.PresentationSetupDeps{
		Platform:       p,
		SiteMiddleware: []gin.HandlerFunc{userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware()},
		SiteFormPepper: secret,
	})
	i18nMod.Setup(p)

	// 登录页验证码刷新（admin/login.html 的 fetch('/api/captcha')）：公开 GET，无会话。
	// 鉴权语义是「能力本身」——响应只含 id 与图片、不含答案，压爆破成本的是 10 次/分钟限流。
	// 原先的 internal/module/common/captcha 是零挂载死模块（刷新链路生产 404），此处在
	// 组合根直接接 pkg/captcha.HTTPServe，单文件模块已删除。
	p.NewRouteGroup().GET("/captcha",
		builtin.RequestRateLimitMiddleware(10, time.Minute),
		captcha.HTTPServe)

	if err := buildsMod.RegisterExecutors(pageSvc, instances); err != nil {
		panic(err)
	}

	mediaMod.RegisterTaskHandlers(db)
	webhooksMod.RegisterTaskHandlers(db)
	mailMod.RegisterTaskHandlers(db)
	a.tasks = append(a.tasks, analyticsMod.Tasks()...)
	a.tasks = append(a.tasks, seoMod.Tasks()...)
	a.tasks = append(a.tasks, membershipMod.Tasks()...)
	a.tasks = append(a.tasks, adminMod.Tasks()...)
	a.tasks = append(a.tasks, buildsMod.Tasks()...)
	a.tasks = append(a.tasks, mailMod.Tasks()...)
	a.tasks = append(a.tasks, webhooksMod.Tasks()...)
	a.tasks = append(a.tasks, mediaMod.Tasks()...)
	a.tasks = append(a.tasks, pageMod.Tasks()...)
	a.tasks = append(a.tasks, presentationsMod.Tasks()...)
	a.tasks = append(a.tasks, ordersMod.Tasks()...)
	// product.outbox 消费依赖失效事件，排在其它任务之后启动。
	a.tasks = append(a.tasks, productsMod.Tasks()...)
}

func setupStaticFace(router *gin.Engine) {
	root := publish.ActiveRoot()

	router.POST(accessUnlockPath, builtin.RequestRateLimitMiddleware(10, time.Minute),
		builtin.AccessUnlockHandler())

	router.Group(siteFacePath, siteFaceChain(siteFacePath)...).StaticFS("/", builtin.NoDirListFS(root))

	chain := append(siteFaceChain(siteFaceRootPath), siteFileServeMiddleware(root), notFoundHandler())
	router.NoRoute(chain...)
}

const accessUnlockPath = builtin.AccessUnlockPath

func siteFaceChain(prefix string) []gin.HandlerFunc {
	return []gin.HandlerFunc{
		builtin.SiteRedirectMiddleware(prefix),
		builtin.AccessGuardMiddleware(prefix),
		builtin.SiteCacheMiddleware(),
		builtin.PrecompressedAssetMiddleware(prefix),
		builtin.StaticGzipMiddleware(),
		siteDirIndexServeMiddleware(prefix),
	}
}

func activeEntryFile(root, rel string) (string, bool) {
	entry, ok := publish.ResolveActiveEntry(root, rel)
	if !ok {
		return "", false
	}
	file := filepath.ToSlash(filepath.Join(filepath.FromSlash(entry), "index.html"))
	return file, true
}

func siteFileServeMiddleware(root string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		rel, ok := cleanSiteRel(c.Request.URL.Path)
		if !ok {
			c.Next()
			return
		}

		if file, hit := activeEntryFile(root, rel); hit {
			serveArtifactFile(c, filepath.Join(root, filepath.FromSlash(file)))
			return
		}

		target := filepath.Join(root, filepath.FromSlash(rel))
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			serveArtifactFile(c, target)
			return
		}
		c.Next()
	}
}

func cleanSiteRel(reqPath string) (string, bool) {
	return publish.CleanSiteRel(reqPath)
}

func serveArtifactFile(c *gin.Context, path string) {
	f, err := os.Open(path)
	if err != nil {
		c.Next()
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.Next()
		return
	}

	c.Header("Content-Type", publish.AssetContentType(path))
	http.ServeContent(c.Writer, c.Request, filepath.Base(path), st.ModTime(), f)
	c.Abort()
}

func siteDirIndexServeMiddleware(prefix string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		reqPath := c.Request.URL.Path
		if !strings.HasSuffix(reqPath, "/") {
			c.Next()
			return
		}
		rel, inFace := builtin.SiteFaceRel(prefix, reqPath)
		if !inFace {
			c.Next()
			return
		}
		rel = strings.Trim(rel, "/")
		if rel != "" {

			clean, ok := publish.CleanSiteRel(rel)
			if !ok {
				c.Next()
				return
			}
			rel = clean
		}
		file, ok := activeEntryFile(publish.ActiveRoot(), rel)
		if !ok {
			c.Next()
			return
		}
		body, err := os.ReadFile(filepath.Join(publish.ActiveRoot(), filepath.FromSlash(file)))
		if err != nil {
			c.Next()
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", body)
		c.Abort()
	}
}

const siteFacePath = "/site"

const siteFaceRootPath = ""

func notFoundHandler() gin.HandlerFunc {
	return func(c *gin.Context) {

		if isControlPlanePath(c.Request.URL.Path) {
			view.FailStatus(c, 404, "router", facing.New(enums.ErrNotFound))
			return
		}
		if serveSiteNotFoundPage(c, siteFaceRootPath) {
			return
		}
		view.FailStatus(c, 404, "router", facing.New(enums.ErrNotFound))
	}
}

var controlPlanePrefixes = []string{
	"/api/", "/api", "/admin/", "/admin", "/workbench/", "/workbench",
	"/storage/", "/storage", "/static/", "/static",
	"/livez", "/readyz", "/analytics/", "/payment/",
}

func isControlPlanePath(p string) bool {
	for _, prefix := range controlPlanePrefixes {
		if p == prefix || strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func serveSiteNotFoundPage(c *gin.Context, prefix string) bool {
	if _, inFace := builtin.SiteFaceRel(prefix, c.Request.URL.Path); !inFace {
		return false
	}
	body, ok := publish.ReadNotFoundPage(publish.ActiveRoot())
	if !ok {
		return false
	}
	c.Data(http.StatusNotFound, "text/html; charset=utf-8", body)
	return true
}
