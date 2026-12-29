package routers

import (
	"go_wp/config"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	adminhttp "go_wp/internal/module/admin/http"
	aihttp "go_wp/internal/module/ai/http"
	analyticshttp "go_wp/internal/module/analytics/http"
	artifacthttp "go_wp/internal/module/artifact/http"
	blockhttp "go_wp/internal/module/block/http"
	blueprinthttp "go_wp/internal/module/blueprint/http"
	buildhttp "go_wp/internal/module/build/http"
	contenthttp "go_wp/internal/module/content/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/http"
	correctionhttp "go_wp/internal/module/correction/http"
	fxhttp "go_wp/internal/module/fx/http"
	imbothttp "go_wp/internal/module/imbot/http"
	inventoryhttp "go_wp/internal/module/inventory/http"
	knowledgehttp "go_wp/internal/module/knowledge/http"
	l10nservice "go_wp/internal/module/l10n/service"
	livechathttp "go_wp/internal/module/livechat/http"
	mailhttp "go_wp/internal/module/mail/http"
	mediahttp "go_wp/internal/module/media/http"
	membershiphttp "go_wp/internal/module/membership/http"
	navigationhttp "go_wp/internal/module/navigation/http"
	orderhttp "go_wp/internal/module/order/http"
	pagehttp "go_wp/internal/module/page/http"
	pageservice "go_wp/internal/module/page/service"
	paymenthttp "go_wp/internal/module/payment/http"
	presentationhttp "go_wp/internal/module/presentation/http"
	producthttp "go_wp/internal/module/product/http"
	projecthttp "go_wp/internal/module/project/http"
	publicationhttp "go_wp/internal/module/publication/http"
	purchasehttp "go_wp/internal/module/purchase/http"
	securityhttp "go_wp/internal/module/security/http"
	seohttp "go_wp/internal/module/seo/http"
	skillhttp "go_wp/internal/module/skill/http"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	userhttp "go_wp/internal/module/user/http"
	workbenchhttp "go_wp/internal/module/workbench/http"
	"go_wp/pkg/assignment"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
)

// moduleWiring 供本次装配的适配器和初始化逻辑复用实例。普通模块仅需登记 Manifest。
// after 表示来源在哪个模块的 ready 方法执行后可用。
type moduleWiring struct {
	a               *assembly
	snap            *config.Config
	platform        *platform.Platform
	visitorWrites   []web.Middleware `after:"user"`
	visitorIdentity []web.Middleware `after:"user"`
	debug           bool
	secret          string
	appName         string
	assignables     assignment.Directory `after:"admin"`
	pageSvc         *pageservice.Service `after:"page"`
	l10n            *l10nservice.Service `after:"project"`
	hub             *realtime.Hub        `after:"project"`

	admin        *adminhttp.AdminModule
	security     *securityhttp.Module
	projects     *projecthttp.ProjectModule
	knowledge    *knowledgehttp.KnowledgeModule
	skill        *skillhttp.SkillModule
	artifacts    *artifacthttp.ArtifactModule
	publications *publicationhttp.PublicationModule
	media        *mediahttp.MediaModule
	blueprints   *blueprinthttp.BlueprintModule
	builds       *buildhttp.BuildModule
	mail         *mailhttp.MailModule

	users     *userhttp.UserModule
	sysconfig *sysconfighttp.SysConfigModule

	content    *contenthttp.ContentModule
	templates  *contenttemplatehttp.ContentTemplateModule
	blocks     *blockhttp.BlockModule
	navigation *navigationhttp.NavigationModule

	products    *producthttp.ProductModule
	inventories *inventoryhttp.InventoryModule
	membership  *membershiphttp.MembershipModule
	corrections *correctionhttp.CorrectionModule
	fx          *fxhttp.FxModule

	orders    *orderhttp.OrderModule
	purchases *purchasehttp.PurchaseModule
	payments  *paymenthttp.PaymentModule

	page *pagehttp.PageModule

	presentations *presentationhttp.PresentationModule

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
	auditMW := adminhttp.AuditMiddleware(admins.RecordAudit)
	if a.authorizedAPI != nil {
		a.authorizedAPI.Use(adminctx.Navigation(admins), auditMW)
	}
	p.AdminPages = a.router.Group("/admin",
		mw.SessionAuthMiddleware(), builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(),
		adminctx.Navigation(admins), auditMW).Page()
	p.WorkbenchPages = a.router.Group("",
		mw.SessionAuthMiddleware(), builtin.ActorContextMiddleware(), builtin.CSRFMiddleware(),
		adminctx.Navigation(admins), auditMW)
}
