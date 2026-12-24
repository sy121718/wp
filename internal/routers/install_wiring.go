package routers

import (
	"context"
	"time"

	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	artifactservice "go_wp/internal/module/artifact/service"
	blockcontract "go_wp/internal/module/block/contract"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blockservice "go_wp/internal/module/block/service"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	correctionhttp "go_wp/internal/module/correction/inbound/http"
	fxhttp "go_wp/internal/module/fx/inbound/http"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	imbothttp "go_wp/internal/module/imbot/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	l10nhttp "go_wp/internal/module/l10n/inbound/http"
	l10ntasks "go_wp/internal/module/l10n/inbound/tasks"
	l10nservice "go_wp/internal/module/l10n/service"
	livechathttp "go_wp/internal/module/livechat/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	mediaservice "go_wp/internal/module/media/service"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	overviewhttp "go_wp/internal/module/overview/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	seoservice "go_wp/internal/module/seo/service"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/captcha"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/realtime"
)

// moduleWiring 仅在 installModules 期间临时持有各模块句柄与共享适配器，装配完成后即丢弃。
type moduleWiring struct {
	platform *platform.Platform
	debug    bool
	secret   string
	appName  string

	assignables assignment.Directory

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
	l10n          *l10nservice.Service
	l10nCenter    *l10nhttp.Module
	hub           *realtime.Hub

	products    *producthttp.ProductModule
	inventories *inventoryhttp.InventoryModule
	membership  *membershiphttp.MembershipModule
	orders      *orderhttp.OrderModule
	payments    *paymenthttp.PaymentModule
	fx          *fxhttp.FxModule
	overviews   *overviewhttp.OverviewModule
	corrections *correctionhttp.CorrectionModule
	purchases   *purchasehttp.PurchaseModule
	carts       *carthttp.CartModule

	comments  *commenthttp.CommentModule
	analytics *analyticshttp.AnalyticsModule
	seo       *seohttp.SeoModule
	ai        *aihttp.AIModule
	imbot     *imbothttp.ImbotModule
	livechat  *livechathttp.LivechatModule
	workbench *workbenchhttp.WorkbenchModule
}

func (a *assembly) newBasePlatform() *platform.Platform {
	return &platform.Platform{
		DB: a.db, Router: a.router, Features: a.features,
		API: a.authorizedAPI, BaseAPI: a.api,
		Backlog: a.backlog, Fanout: a.fanout,
	}
}

func (a *assembly) attachAdminGroups(w *moduleWiring) {
	admins := w.admin.Service
	p := w.platform
	auditMW := adminhttp.AuditMiddleware(admins)
	if a.authorizedAPI != nil {
		a.authorizedAPI.Use(auditMW)
	}
	p.AdminPages = a.router.Group("/admin",
		mw.SessionAuthMiddleware(), builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(),
		adminctx.Navigation(admins), auditMW).Page()
	p.WorkbenchPages = a.router.Group("",
		mw.SessionAuthMiddleware(), builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(),
		adminctx.Navigation(admins), auditMW)
}

func (a *assembly) linkModules(w *moduleWiring) error {
	projects := w.projects.Service
	products := w.products.Service
	inventories := w.inventories.Service
	orders := w.orders.Service
	templates := w.templates.Service
	blocks := w.blocks.Service
	navigation := w.navigation.Service
	instances := w.presentations.Service
	pageSvc := w.pageSvc

	w.inventories.Link(inventoryhttp.InventoryDeps{
		Products:               products,
		VariantWarehouseStocks: products,
	})
	w.media.Link(mediaservice.MediaLinkDeps{
		Page: pageSvc, Presentation: instances,
	})
	w.blocks.Link(blockhttp.BlockDeps{
		Pages:           pageSvc,
		StalePropagator: pageSvc.PropagateBlockStale,
		ReferenceSources: &blockservice.BlockReferenceSources{
			Projects: projects,
			Providers: []blockcontract.NamedUsageProvider{
				{Name: "page", Provider: pageSvc},
				{Name: "contenttemplate", Provider: templates},
				{Name: "presentation", Provider: instances},
			},
		},
	})
	var targetsAdapter publishTargetAdapter
	var targetSvc presentationcontract.PublishTargetService
	var articleTargets contenthttp.ArticlePublishTargetPort
	var productTargets producthttp.ProductPublishTargetPort
	if w.presentations != nil && w.presentations.Targets != nil {
		targetSvc = w.presentations.Targets
		targetsAdapter = publishTargetAdapter{svc: targetSvc}
		articleTargets = targetsAdapter
		productTargets = targetsAdapter
	}
	w.pageSvc.Link(pageservice.PageLinkDeps{
		ActionReferences: compositeActionTargetRefReader{
			readers: []source.ActionTargetReferenceReader{pageSvc, instances, blocks, templates},
		},
	})
	w.content.Link(contenthttp.ContentDeps{
		Templates: templates, Pages: pageSvc, Blocks: w.blocks.Service,
		Instances: instances, SearchEntities: products, PublishedEntities: instances,
		PublishedLocator: instances, Targets: articleTargets, TargetService: targetSvc,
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
		FX:                    w.fx.Service,
		PathViews:             w.analytics.Service,
		Targets:               productTargets,
		TargetService:         targetSvc,
	})
	w.products.RegisterSources(w.content.Entities, w.content.Collections)
	w.templates.Link(contenttemplatehttp.ContentTemplateDeps{
		Invalidator:     a.fanout,
		ImpactProviders: []contenttemplatecontract.ImpactProvider{pageSvc, instances},
		ReferencePort:   NewCompositeTemplateRefReader(pageSvc),
		Products:        products,
		Contents:        w.content.Service,
		Assignables:     w.assignables,
	})
	w.artifacts.Service.Link(artifactservice.ArtifactLinkDeps{
		ExternalContent:   PresentationExternalContentRefs(w.platform.DB),
		ExternalContentTx: PresentationExternalContentRefsTx(w.platform.DB),
	})
	w.projects.Link(projecthttp.ProjectDeps{
		StructureTemplates: templates,
		TemplateExistence:  templates,
		LocaleRetire:       pageSvc,
		Pages:              pageSvc,
		Presentations:      instances,
		Blocks:             blocks,
		Dict:               w.sysconfig.Service,
	})
	w.users.Link(userhttp.UserDeps{
		Orders: orders, Growth: orders, Segments: orders,
		Rfm: orders, Cohort: orders, Activity: orders,
		Membership:      w.membership.Service,
		MembershipAdmin: w.membership.Service,
		MembershipTiers: w.membership.Service,
	})
	// 商品/文章/导航编辑页的语种栏与槽位区读口（非主语言时锁定非本地化字段）。
	w.products.SetEditReader(w.l10n)
	w.content.SetEditReader(w.l10n)
	w.navigation.SetEditReader(w.l10n)
	w.workbench.Link(workbenchservice.WorkbenchLinkDeps{
		Navigation: navigation,
		L10n:       w.l10n,
	})
	if err := w.navigation.Link(navigationhttp.NavigationDeps{
		Pages: pageSvc, Instances: instances,
		Blocks: blocks, Contents: w.content.Service, Builds: w.builds.Service,
	}); err != nil {
		return err
	}
	return nil
}

func (a *assembly) setupModules(w *moduleWiring) error {
	// AI 工具先登记：其注册器按已有名称跳过，必须让自带工具先占住名字。
	w.knowledge.SetAI(w.ai.Service)
	w.seo.Service.Link(seoservice.SeoLinkDeps{SkillRunner: w.skill.Service})
	w.ai.Setup()
	w.imbot.Setup()
	w.livechat.Setup()
	w.admin.Setup()
	w.sysconfig.Setup()
	w.fx.Setup()
	w.overviews.Setup()
	w.corrections.Setup()
	w.artifacts.Setup()
	w.publications.Setup()
	w.blueprints.Setup()
	w.builds.Setup()
	w.masterdata.Setup()
	w.membership.Setup()
	w.orders.Setup()
	w.payments.Setup()
	w.carts.Setup()
	w.content.Setup()
	w.comments.Setup()
	w.analytics.Setup()
	w.seo.Setup()
	w.knowledge.Setup()
	w.skill.Setup()
	w.workbench.Setup()
	if err := w.users.Setup(); err != nil {
		return err
	}
	w.projects.Setup()
	w.media.Setup()
	w.mail.Setup()
	w.webhooks.Setup()
	w.inventories.Setup()
	w.purchases.Setup()
	w.products.Setup()
	w.templates.Setup()
	w.blocks.Setup()
	w.navigation.Setup()
	w.page.Setup()
	w.presentations.Setup()
	w.i18n.Setup()
	w.l10nCenter.Setup()

	// 登录页验证码刷新（admin/login.html 的 fetch('/api/captcha')）：公开 GET，无会话。
	// 鉴权语义是「能力本身」——响应只含 id 与图片、不含答案，压爆破成本的是 10 次/分钟限流。
	registerCaptchaRoute(w.platform)

	if err := w.builds.RegisterExecutors(w.pageSvc, w.presentations.Service); err != nil {
		return err
	}
	return nil
}

func registerCaptchaRoute(p *platform.Platform) {
	p.NewRouteGroup().JSON().GET("/captcha",
		mw.RequestRateLimitMiddleware(10, time.Minute),
		captcha.HTTPServe)
}

func (a *assembly) registerTasks(w *moduleWiring) {

	w.media.RegisterTaskHandlers()
	w.webhooks.RegisterTaskHandlers()
	w.mail.RegisterTaskHandlers()
	w.knowledge.RegisterTaskHandlers()
	a.tasks = append(a.tasks, w.projects.Tasks()...)
	a.tasks = append(a.tasks, w.analytics.Tasks()...)
	a.tasks = append(a.tasks, w.ai.Tasks()...)
	a.tasks = append(a.tasks, w.seo.Tasks()...)
	a.tasks = append(a.tasks, w.membership.Tasks()...)
	a.tasks = append(a.tasks, w.admin.Tasks()...)
	a.tasks = append(a.tasks, w.builds.Tasks()...)
	a.tasks = append(a.tasks, w.mail.Tasks()...)
	a.tasks = append(a.tasks, w.webhooks.Tasks()...)
	a.tasks = append(a.tasks, w.media.Tasks()...)
	a.tasks = append(a.tasks, w.page.Tasks()...)
	a.tasks = append(a.tasks, w.presentations.Tasks()...)
	a.tasks = append(a.tasks, w.inventories.Tasks()...)
	a.tasks = append(a.tasks, w.orders.Tasks()...)
	a.tasks = append(a.tasks, w.carts.Tasks()...)
	a.tasks = append(a.tasks, w.fx.Tasks()...)
	// product.outbox 消费依赖失效事件，排在其它任务之后启动。
	a.tasks = append(a.tasks, w.products.Tasks()...)
	// AI 预译在业务任务之后启动：作业只写草稿，不阻塞发布与失效。
	a.tasks = append(a.tasks, l10ntasks.Tasks(w.l10n)...)
	a.tasks = append(a.tasks, w.imbot.Tasks()...)
	a.tasks = append(a.tasks, w.livechat.Tasks()...)
}

type publishTargetAdapter struct {
	svc presentationcontract.PublishTargetService
}

func (a publishTargetAdapter) ListTargetSiteIDs(ctx context.Context, projectID, entityType, entityID string) ([]string, error) {
	return a.svc.ListTargetSiteIDsByEntity(ctx, projectID, entityType, entityID)
}

func (a publishTargetAdapter) ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error) {
	return a.svc.ReplaceTargets(ctx, projectID, entityType, entityID, siteIDs)
}

type compositeActionTargetRefReader struct {
	readers []source.ActionTargetReferenceReader
}

func (c compositeActionTargetRefReader) ListActionTargetReferences(ctx context.Context, projectID, targetKind, targetID string) ([]source.ActionTargetReference, error) {
	var out []source.ActionTargetReference
	for _, r := range c.readers {
		if r == nil {
			continue
		}
		items, err := r.ListActionTargetReferences(ctx, projectID, targetKind, targetID)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}
