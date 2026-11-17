package routers

import (
	"context"

	"gorm.io/gorm"

	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	commentservice "go_wp/internal/module/comment/service"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/module/inventory/outbound/mediaatt"
	"go_wp/internal/module/inventory/outbound/orderstock"
	"go_wp/internal/module/inventory/outbound/purchasestock"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	"go_wp/internal/module/order/outbound/currencydict"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pluginhttp "go_wp/internal/module/plugin/inbound/http"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
)

// construct 构造全部模块与平台句柄；此时不做跨模块回接，也不挂路由。
func (m *moduleSet) construct(a *assembly, db *gorm.DB, secret, appName string) {
	m.db = db
	m.admin = adminhttp.NewAdminModule(adminhttp.AdminConfig{DB: db})
	admins := m.admin.Service
	m.projects = projecthttp.NewProjectModule(projecthttp.ProjectConfig{DB: db})
	projects := m.projects.Service
	m.artifacts = artifacthttp.NewArtifactModule(artifacthttp.ArtifactConfig{DB: db})
	artifacts := m.artifacts.Service
	m.publications = publicationhttp.NewPublicationModule(publicationhttp.PublicationConfig{DB: db})
	publications := m.publications.Service
	m.media = mediahttp.NewMediaModule(mediahttp.MediaConfig{DB: db})
	media := m.media.Service
	m.blueprints = blueprinthttp.NewBlueprintModule(blueprinthttp.BlueprintConfig{DB: db})
	blueprints := m.blueprints.Service
	m.builds = buildhttp.NewBuildModule(buildhttp.BuildConfig{DB: db})
	builds := m.builds.Service
	m.mail = mailhttp.NewMailModule(mailhttp.MailConfig{DB: db, Secret: secret})
	mail := m.mail.Service
	m.webhooks = webhookhttp.NewWebhookModule(webhookhttp.WebhookConfig{DB: db, Secret: secret})
	webhooks := m.webhooks.Service
	m.plugins = pluginhttp.NewPluginModule(pluginhttp.PluginConfig{DB: db, Admin: admins})
	plugins := m.plugins.Service
	m.masterdata = masterdatahttp.NewMasterDataModule(masterdatahttp.MasterDataConfig{DB: db, Projects: projects})
	masterdata := m.masterdata.Service
	contentMod, err := contenthttp.NewContentModule(contenthttp.ContentConfig{
		DB: db, Invalidator: a.fanout,
	})
	if err != nil {
		panic(err)
	}
	m.content = contentMod
	collections := contentMod.Collections
	entities := contentMod.Entities
	m.templates = contenttemplatehttp.NewContentTemplateModule(contenttemplatehttp.ContentTemplateConfig{
		DB: db, Projects: projects, Entities: entities,
	})
	templates := m.templates.Service
	m.blocks = blockhttp.NewBlockModule(blockhttp.BlockConfig{DB: db, Projects: projects})
	blocks := m.blocks.Service
	m.navigation = navigationhttp.NewNavigationModule(navigationhttp.NavigationConfig{DB: db, Projects: projects})
	navigation := m.navigation.Service
	m.products = producthttp.NewProductModule(producthttp.ProductConfig{
		DB: db, Projects: projects, MasterData: masterdata,
	})
	products := m.products.Service
	m.inventories = inventoryhttp.NewInventoryModule(inventoryhttp.InventoryConfig{
		DB: db, Projects: projects, CipherSecret: secret, Attachments: mediaatt.New(media),
	})
	inventories := m.inventories.Service
	m.members = membershiphttp.NewMembershipModule(membershiphttp.MembershipConfig{DB: db, Projects: projects})
	members := m.members.Service
	m.users = userhttp.NewUserModule(userhttp.UserConfig{
		DB: db, Mail: mail, SiteName: appName,
	})
	users := m.users.Service
	m.sysconfig = sysconfighttp.NewSysConfigModule(sysconfighttp.SysConfigConfig{
		DB: db,
		OnChanged: func() {
			i18n.Invalidate()
			if err := m.pages.MarkStaleForI18n(context.Background()); err != nil {
				logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
			}
		},
	})
	settings := m.sysconfig.Service
	stock := orderstock.New(inventories)
	m.orders = orderhttp.NewOrderModule(orderhttp.OrderConfig{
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
		LinkMembership:  m.members.LinkPurchaseSource(),
	})
	orders := m.orders.Service
	m.purchases = purchasehttp.NewPurchaseModule(purchasehttp.PurchaseConfig{
		DB:          db,
		Projects:    projects,
		Stock:       purchasestock.New(inventories, inventories, inventories),
		VariantCost: products,
		MasterData:  masterdata,
	})
	countries := checkoutcountries.New(settings)
	m.pageMod = pagehttp.NewPageModule(pagehttp.PageModuleConfig{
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
	pageSvc := m.pageMod.Service
	m.pages = pageSvc
	m.presentations = presentationhttp.NewPresentationModule(presentationhttp.PresentationModuleConfig{
		DB:                db,
		Templates:         templates,
		Entities:          entities,
		Projects:          projects,
		Blocks:            blocks,
		Publications:      publications,
		Page:              pageSvc,
		LinkPage:          m.pageMod.LinkPage(),
		BuildQueue:        builds,
		MediaProbe:        media.ProbeImageVariants,
		CheckoutCountries: countries.Countries,
		Collections:       collections,
		Products:          products,
		Navigation:        navigation,
		Plugins:           plugins,
	})
	instances := m.presentations.Service
	m.carts = carthttp.NewCartModule(carthttp.CartConfig{
		Orders: orders, Product: products, Availability: products,
		Membership: members, ShippingPolicy: projects,
	})
	m.comments = commenthttp.NewCommentModule(commenthttp.CommentConfig{
		DB: db, EntityTypes: commentservice.EntityTypes(), Policy: products,
	})
	m.analytics = analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsConfig{
		DB: db, Projects: projects, Pepper: secret,
	})
	m.ai = aihttp.NewAIModule(aihttp.AIConfig{
		DB: db, Secret: secret, Tools: a.toolReg, Settings: settings,
		PermDirectory: adminhttp.NewPermDirectory(admins),
	})
	m.workbench = workbenchhttp.NewWorkbenchModule(workbenchhttp.WorkbenchConfig{
		Pages: pageSvc, Projects: projects, Blocks: blocks, Templates: templates,
		Products: products, Collections: collections, Instances: instances, Blueprints: blueprints,
	})
	adminPages := a.router.Group("/admin",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	workbenchPages := a.router.Group("",
		view.HTMLPage,
		builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),
		adminctx.PermContextMiddleware(admins))
	m.p = &platform.Platform{
		DB: db, Router: a.router, API: a.authorizedAPI, BaseAPI: a.api,
		Registry: a.registry, AdminPages: adminPages, WorkbenchPages: workbenchPages,
		Backlog: a.backlog, Fanout: a.fanout, Tools: a.toolReg, Idem: m.ai.Idem,
	}
}
