package routers

import (
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blockservice "go_wp/internal/module/block/service"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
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
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/captcha"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
)

// moduleWiring 仅在 installModules 期间临时持有各模块句柄与共享适配器，装配完成后即丢弃。
type moduleWiring struct {
	debug   bool
	secret  string
	appName string

	assignables   assignment.Directory
	purchaseStock purchasecontract.StockPort

	admin        *adminhttp.AdminModule
	projects     *projecthttp.ProjectModule
	knowledge    *knowledgehttp.KnowledgeModule
	skill        *skillhttp.SkillModule
	artifacts    *artifacthttp.ArtifactModule
	publications *publicationhttp.PublicationModule
	media        *mediahttp.MediaModule
	blueprints   *blueprinthttp.BlueprintModule
	builds       *buildhttp.BuildModule
	mail         *mailhttp.MailModule
	webhooks     *webhookhttp.WebhookModule
	users        *userhttp.UserModule
	sysconfig    *sysconfighttp.SysConfigModule

	masterdata    *masterdatahttp.MasterDataModule
	content       *contenthttp.ContentModule
	templates     *contenttemplatehttp.ContentTemplateModule
	blocks        *blockhttp.BlockModule
	navigation    *navigationhttp.NavigationModule
	page          *pagehttp.PageModule
	pageSvc       *pageservice.Service
	i18n          *i18nhttp.Module
	presentations *presentationhttp.PresentationModule

	products    *producthttp.ProductModule
	inventories *inventoryhttp.InventoryModule
	membership  *membershiphttp.MembershipModule
	orders      *orderhttp.OrderModule
	purchases   *purchasehttp.PurchaseModule
	carts       *carthttp.CartModule

	comments  *commenthttp.CommentModule
	analytics *analyticshttp.AnalyticsModule
	seo       *seohttp.SeoModule
	ai        *aihttp.AIModule
	workbench *workbenchhttp.WorkbenchModule
}

func (a *assembly) buildPlatformHandles(w *moduleWiring) *platform.Platform {
	admins := w.admin.Service
	adminPages := a.router.Group("/admin",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	workbenchPages := a.router.Group("",
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	return &platform.Platform{
		DB: a.db, Router: a.router, API: a.authorizedAPI, BaseAPI: a.api,
		Registry: a.registry, AdminPages: adminPages, WorkbenchPages: workbenchPages,
		Backlog: a.backlog, Fanout: a.fanout, Tools: a.toolReg, Idem: w.ai.Idem,
	}
}

func (a *assembly) linkModules(w *moduleWiring) {
	projects := w.projects.Service
	products := w.products.Service
	inventories := w.inventories.Service
	orders := w.orders.Service
	templates := w.templates.Service
	blocks := w.blocks.Service
	navigation := w.navigation.Service
	instances := w.presentations.Service
	pageSvc := w.pageSvc

	w.inventories.Link(inventoryservice.InventoryLinkDeps{
		VariantWarehouseStocks: products,
	})
	w.media.Link(mediaservice.MediaLinkDeps{
		Page: pageSvc, Presentation: instances,
	})
	w.blocks.Link(blockservice.BlockLinkDeps{
		StalePropagator: pageSvc.PropagateBlockStale,
		ReferenceSources: &blockservice.BlockReferenceSources{
			Pages:         pageSvc,
			Templates:     templates,
			Presentations: instances,
			Projects:      projects,
		},
	})
	w.products.Link(producthttp.ProductDeps{
		Inventory:             inventories,
		PurchaseChecker:       orders,
		DependencyInvalidator: a.fanout,
		Templates:             templates,
		Presentations:         instances,
		Pages:                 pageSvc,
		Content:               w.content.Service,
		Assignables:           w.assignables,
	})
	w.products.RegisterSources(w.content.Entities, w.content.Collections)
	w.templates.Link(contenttemplateservice.ContentTemplateLinkDeps{
		Invalidator: ctports.NewDependencyInvalidator(a.fanout),
		Pages:       pageSvc,
		Instances:   instances,
	})
	w.projects.Link(projectservice.ProjectLinkDeps{
		StructureTemplates: ctports.NewStructureTemplateOptions(templates),
		TemplateExistence:  templates,
		LocaleRetire:       pageSvc,
	})
	w.workbench.Link(workbenchservice.WorkbenchLinkDeps{
		Navigation: navigation,
	})
	if err := w.navigation.Link(navigationhttp.NavigationWiringDeps{
		Fanout: a.fanout, Pages: pageSvc, Instances: instances,
		Blocks: blocks, Contents: w.content.Service, Builds: w.builds.Service,
	}); err != nil {
		panic(err)
	}
}

func (a *assembly) setupModules(w *moduleWiring, p *platform.Platform) {
	projects := w.projects.Service
	products := w.products.Service
	inventories := w.inventories.Service
	orders := w.orders.Service
	members := w.membership.Service
	users := w.users.Service
	settings := w.sysconfig.Service
	templates := w.templates.Service
	blocks := w.blocks.Service
	instances := w.presentations.Service
	pageSvc := w.pageSvc

	// AI 工具先登记：其注册器按已有名称跳过，必须让自带工具先占住名字。
	w.knowledge.SetAI(w.ai.Service)
	w.seo.Service.SetSkillRunner(w.skill.Service)
	w.ai.Setup(p)
	w.admin.Setup(p, w.debug)
	w.sysconfig.Setup(p)
	w.artifacts.Setup(p)
	w.publications.Setup(p)
	w.blueprints.Setup(p)
	w.builds.Setup(p)
	w.masterdata.Setup(p)
	w.membership.Setup(p)
	w.orders.Setup(p)
	w.carts.Setup(carthttp.CartSetupDeps{
		Platform: p,
		PublicMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(users),
			userhttp.VisitorCSRFMiddleware(),
		},
	})
	w.content.Setup(contenthttp.ContentSetupDeps{
		Platform: p,
		Projects: projects, Templates: templates, Pages: pageSvc,
		Instances: instances, SearchProducts: products, PublishedEntities: instances,
	})
	w.comments.Setup(p, projects)
	w.analytics.Setup(p, projects)
	w.seo.Setup(p)
	w.knowledge.Setup(p)
	w.skill.Setup(p)
	w.workbench.Setup(workbenchhttp.WorkbenchSetupDeps{
		Platform: p, Orders: orders, Analytics: w.analytics.Service,
		PageKinds: pageSvc, Currencies: settings,
	})
	if err := w.users.Setup(userhttp.UserSetupDeps{
		Platform: p,
		Orders:   orders, Growth: orders, Segments: orders,
		Rfm: orders, Cohort: orders,
		Projects: projects, Membership: members,
		MembershipAdmin: members, MembershipTiers: members,
	}); err != nil {
		panic(err)
	}
	w.projects.Setup(projecthttp.ProjectSetupDeps{
		Platform: p, Pages: pageSvc, Blocks: blocks, Dict: settings,
	})
	w.media.Setup(p)
	w.mail.SetAssignables(w.assignables)
	w.mail.Setup(p)
	w.webhooks.Setup(p)
	w.inventories.Setup(inventoryhttp.InventorySetupDeps{
		Platform: p, Projects: projects, Products: products,
	})
	w.purchases.Setup(purchasehttp.PurchaseSetupDeps{
		Platform:    p,
		Stock:       w.purchaseStock,
		Projects:    projects,
		Catalog:     purchasestock.NewCatalog(products, inventories),
		Assignables: w.assignables,
	})
	w.products.Setup(p)
	w.templates.Setup(contenttemplatehttp.ContentTemplateSetupDeps{
		Platform: p,
		Projects: projects, Products: products, Contents: w.content.Service,
		Assignables: w.assignables,
	})
	w.blocks.Setup(p, pageSvc)
	w.navigation.Setup(p)
	w.page.Setup(p)
	w.presentations.Setup(p)
	w.i18n.Setup(p)

	// 登录页验证码刷新（admin/login.html 的 fetch('/api/captcha')）：公开 GET，无会话。
	// 鉴权语义是「能力本身」——响应只含 id 与图片、不含答案，压爆破成本的是 10 次/分钟限流。
	p.NewRouteGroup().GET("/captcha",
		builtin.RequestRateLimitMiddleware(10, time.Minute),
		captcha.HTTPServe)

	if err := w.builds.RegisterExecutors(pageSvc, instances); err != nil {
		panic(err)
	}
}

func (a *assembly) registerTasks(w *moduleWiring) {
	db := a.db
	w.media.RegisterTaskHandlers(db)
	w.webhooks.RegisterTaskHandlers(db)
	w.mail.RegisterTaskHandlers(db)
	a.tasks = append(a.tasks, w.projects.Tasks()...)
	a.tasks = append(a.tasks, w.analytics.Tasks()...)
	a.tasks = append(a.tasks, w.seo.Tasks()...)
	a.tasks = append(a.tasks, w.membership.Tasks()...)
	a.tasks = append(a.tasks, w.admin.Tasks()...)
	a.tasks = append(a.tasks, w.builds.Tasks()...)
	a.tasks = append(a.tasks, w.mail.Tasks()...)
	a.tasks = append(a.tasks, w.webhooks.Tasks()...)
	a.tasks = append(a.tasks, w.media.Tasks()...)
	a.tasks = append(a.tasks, w.page.Tasks()...)
	a.tasks = append(a.tasks, w.presentations.Tasks()...)
	a.tasks = append(a.tasks, w.orders.Tasks()...)
	// product.outbox 消费依赖失效事件，排在其它任务之后启动。
	a.tasks = append(a.tasks, w.products.Tasks()...)
}
