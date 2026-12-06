package mailhttp

import (
	"fmt"
	"time"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	mailcontract "go_wp/internal/module/mail/contract"
	mailmcp "go_wp/internal/module/mail/inbound/mcp"
	mailtasks "go_wp/internal/module/mail/inbound/tasks"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// setupMailRoutes 挂邮件后台 API，只由 Setup 调用：发信密钥是构造参数，
// 任务处理器、页面组、追踪路由与 MCP 工具都由启动层各自调用。
func setupMailRoutes(g *mw.RouteGroup, svc *mailservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	mail := g.Group("/mail")
	mail.GET("/segment/list", handle.SegmentList)
	mail.POST("/segment/save", handle.SegmentSaveAPI)
	mail.POST("/segment/preview", handle.SegmentPreviewAPI)
	mail.POST("/segment/delete", handle.SegmentDeleteAPI)
	mail.GET("/list/list", handle.ListListAPI)
	mail.POST("/list/save", handle.ListSaveAPI)
	mail.POST("/list/delete", handle.ListDeleteAPI)
	mail.GET("/dashboard", handle.DashboardAPI)
	mail.GET("/account/health", handle.AccountHealthAPI)
	mail.GET("/account/domain-auth", handle.DomainAuthAPI)

	mail.GET("/contact/export", handle.ContactExport)
	mail.POST("/contact/erase", handle.ContactErase)
	mail.GET("/account/list", handle.AccountList)
	mail.POST("/account/save", handle.AccountSave)
	mail.POST("/account/delete", handle.AccountDelete)
	mail.POST("/account/default", handle.AccountSetDefault)
	mail.POST("/account/test", handle.AccountTestSend)
	mail.GET("/template/list", handle.TemplateList)
	mail.GET("/template/presets", handle.TemplatePresetsAPI)
	mail.GET("/template/versions", handle.TemplateVersionsAPI)
	mail.POST("/template/rollback", handle.TemplateRollbackAPI)
	mail.GET("/template/variables", handle.VariableCatalogAPI)
	mail.POST("/template/save", handle.TemplateSave)
	mail.POST("/template/delete", handle.TemplateDelete)
	mail.GET("/contact/list", handle.ContactList)
	mail.POST("/contact/import", handle.ContactImport)
	mail.POST("/contact/status", handle.ContactStatus)

	mail.POST("/contact/save", pageview.HTMLFragment, handle.ContactSave)
	mail.POST("/contact/delete", pageview.HTMLFragment, handle.ContactDelete)
	mail.POST("/contact/tag", pageview.HTMLFragment, handle.ContactTag)

	mail.GET("/campaign/list", handle.CampaignList)
	mail.GET("/campaign/get", handle.CampaignGet)
	mail.POST("/campaign/save", handle.CampaignSave)
	mail.POST("/campaign/delete", handle.CampaignDelete)
	mail.POST("/campaign/start", handle.CampaignStart)

	mail.GET("/automation/list", handle.AutomationList)
	mail.GET("/automation/get", handle.AutomationGet)
	mail.POST("/automation/save", handle.AutomationSave)
	mail.POST("/automation/status", handle.AutomationStatus)

	mail.POST("/automation/layout", handle.AutomationLayout)
	mail.POST("/automation/delete", handle.AutomationDelete)
	mail.POST("/automation/start", handle.AutomationStartRun)
	mail.GET("/automation/run/list", handle.AutomationRunList)
	mail.GET("/automation/run/detail", handle.AutomationRunDetail)

	mail.POST("/automation/tick", handle.AutomationTick)
}

// MCPTools 把五组邮件 AI 工具合成一份清单，由应用启动层注册进 MCP 注册表。
func MCPTools(svc mailcontract.MailService) ([]mcp.Tool, error) {
	if svc == nil {
		return nil, nil
	}
	var out []mcp.Tool

	queryTools, err := mailmcp.QueryTools(svc)
	if err != nil {
		return nil, fmt.Errorf("营销工具装配失败：%w", err)
	}
	out = append(out, queryTools...)

	contactWriter, ok := svc.(mailcontract.ContactWriter)
	if !ok {
		return nil, fmt.Errorf("营销模块未实现写工具所需的 ContactWriter")
	}
	contactWriteTools, err := mailmcp.ContactWriteTools(contactWriter)
	if err != nil {
		return nil, fmt.Errorf("联系人写工具装配失败：%w", err)
	}
	out = append(out, contactWriteTools...)

	setupTools, err := mailmcp.MailSetupTools(svc)
	if err != nil {
		return nil, fmt.Errorf("发信配置工具装配失败：%w", err)
	}
	out = append(out, setupTools...)

	campaignWriter, ok := svc.(mailcontract.CampaignWriter)
	if !ok {
		return nil, fmt.Errorf("营销模块未实现写工具所需的 CampaignWriter")
	}
	campaignWriteTools, err := mailmcp.CampaignWriteTools(campaignWriter)
	if err != nil {
		return nil, fmt.Errorf("群发活动写工具装配失败：%w", err)
	}
	out = append(out, campaignWriteTools...)

	templateWriter, ok := svc.(mailmcp.TemplateWriter)
	if !ok {
		return nil, fmt.Errorf("营销模块未实现模板写工具所需的方法")
	}
	templateTools, err := mailmcp.TemplateTools(templateWriter, svc)
	if err != nil {
		return nil, fmt.Errorf("邮件模板工具装配失败：%w", err)
	}
	out = append(out, templateTools...)

	return out, nil
}

// MailDeps 是 mail 模块构造与挂载所需的依赖。
type MailDeps struct {
	Platform    *platform.Platform
	Secret      string
	Assignables assignment.Directory
}

// MailModule 是 mail 模块的装配结果。
type MailModule struct {
	Service *mailservice.Service

	platform    *platform.Platform
	secret      string
	tasks       []lifecycle.BackgroundTask
	assignables assignment.Directory
}

// NewMailModule 构造 mail 服务。
func NewMailModule(d MailDeps) *MailModule {
	svc := mailservice.NewService(d.Platform.DB, d.Secret)
	return &MailModule{
		Service:     svc,
		platform:    d.Platform,
		secret:      d.Secret,
		tasks:       mailtasks.Tasks(svc),
		assignables: d.Assignables,
	}
}

// Setup 是 mail 模块唯一出口：API、追踪路由与后台页面在这里一次挂完。
func (m *MailModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupMailRoutes(p.API, m.Service)
	setupMailTrackingRoutes(p.Router, m.Service)
	setupMailWebhookRoutes(p.Router, m.Service)
	setupMailPreferenceRoutes(p.Router, m.Service)
	setupMailPagesWithDeps(p.AdminPages, m.Service, m.assignables, p.DB)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("mail 工具注册失败: " + err.Error())
		}
	}
}

// setupMailTrackingRoutes 挂邮件追踪路由；它只由 Setup 调用。
func setupMailTrackingRoutes(router *web.Router, svc mailcontract.TrackingService) {
	if router == nil || svc == nil {
		return
	}
	h := NewTrackingHandle(svc)
	router.GET("/_t/o/:token", h.Open)
	router.GET("/_t/c/:token", h.Click)
	router.GET("/_t/u/:token", h.Unsubscribe)
	// RFC 8058 One-Click 退订：访客业务端点，token 验签即鉴权，不写权限表。
	router.POST("/_t/u/:token", h.UnsubscribeOneClick)
}

// setupMailWebhookRoutes 挂投递商入站回调：访客业务端点，验签 + 请求体上限，
// 不走登录/CSRF/Casbin，也不写权限表。
func setupMailWebhookRoutes(router *web.Router, svc mailcontract.ProviderEventService) {
	if router == nil || svc == nil {
		return
	}
	h := NewWebhookHandle(svc)
	router.POST("/webhooks/mail/:accountToken", h.Receive)
}

// setupMailPreferenceRoutes 挂访客偏好中心与 double opt-in 确认：token 验签即鉴权。
func setupMailPreferenceRoutes(router *web.Router, svc mailcontract.PreferenceService) {
	if router == nil || svc == nil {
		return
	}
	h := NewPreferenceHandle(svc)
	// 访客端点统一挂限流与请求体上限（无需登录；token 验签即鉴权）。
	guard := []web.Middleware{
		builtin.RequestRateLimitMiddleware(60, time.Minute),
		builtin.RequestBodyLimitMiddleware(64<<10, 64<<10),
	}
	router.GET("/_t/p/:token", web.Chain(guard, h.Page)...)
	router.POST("/_t/p/:token", web.Chain(guard, h.Save)...)
	router.POST("/_t/p", web.Chain(guard, h.Save)...)
	router.GET("/_t/v/:token", web.Chain(guard, h.Confirm)...)
	// 公共订阅表单：访客面，限流 + 请求体上限；验证码由部署层站点中间件在接到本路由前统一校验。
	router.POST("/api/site/mail/subscribe", web.Chain(guard, h.Subscribe)...)
}

// setupMailPages 装配邮件后台页面与 HTML 写入口；它只由 Setup 调用。
func setupMailPages(pages *web.Router, svc mailcontract.MailService) {
	setupMailPagesWithDeps(pages, svc, nil, nil)
}

func setupMailPagesWithDeps(pages *web.Router, svc mailcontract.MailService,
	assignables assignment.Directory, db *gorm.DB) {
	if pages == nil || svc == nil {
		return
	}
	mailPage := NewMailPageHandle(svc)
	if db != nil {
		mailPage.assignments = assignment.NewStore(db)
	}
	mailPage.assignables = assignables

	pages.GET("/mail",
		mw.PageAuthz("/api/mail/account/list"),
		mailPage.MailPage).Name("admin.mail.index")
	pages.GET("/mail/accounts/new",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountNewPage).Name("admin.mail.accountsNew")
	pages.GET("/mail/accounts/edit",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountEditPage).Name("admin.mail.accountsEdit")
	pages.POST("/mail/account/save", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountSave).Name("admin.mail.accountSave")
	pages.POST("/mail/account/delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountDelete).Name("admin.mail.accountDelete")
	pages.POST("/mail/account/default", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/default"), mailPage.MailAccountDefault).Name("admin.mail.accountDefault")
	pages.POST("/mail/account/resume", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountResume).Name("admin.mail.accountResume")
	pages.POST("/mail/account/test", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/test"), mailPage.MailAccountTest).Name("admin.mail.accountTest")

	pages.GET("/mail/templates",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplatesPage).Name("admin.mail.templates")

	pages.GET("/mail/templates/editor",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplateEditor).Name("admin.mail.templatesEditor")
	pages.POST("/mail/template/save", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/template/save"), mailPage.MailTemplateSave).Name("admin.mail.templateSave")
	pages.POST("/mail/template/delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplateDelete).Name("admin.mail.templateDelete")

	pages.POST("/mail/accounts/bulk-delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountsBulkDelete).Name("admin.mail.accountsBulkDelete")
	pages.POST("/mail/templates/bulk-delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplatesBulkDelete).Name("admin.mail.templatesBulkDelete")

	pages.GET("/mail/contacts",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailContactsPage).Name("admin.mail.contacts")

	pages.GET("/mail/contacts/new", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactNewPage).Name("admin.mail.contactsNew")
	pages.GET("/mail/contacts/edit", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactEditPage).Name("admin.mail.contactsEdit")
	pages.GET("/mail/contacts/import", mw.PageAuthzAs("/api/mail/contact/import", "POST"), mailPage.MailContactImportPage).Name("admin.mail.contactsImport")

	pages.POST("/mail/contact/import", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/contact/import"), mailPage.MailContactImport).Name("admin.mail.contactImport")
	pages.POST("/mail/contact/status", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactStatus).Name("admin.mail.contactStatus")
	pages.POST("/mail/contacts/bulk-status", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactsBulkStatus).Name("admin.mail.contactsBulkStatus")

	pages.GET("/mail/campaigns",
		mw.PageAuthz("/api/mail/campaign/list"),
		mailPage.MailCampaignsPage).Name("admin.mail.campaigns")
	pages.GET("/mail/campaigns/new",
		mw.PageAuthzAs("/api/mail/campaign/save", "POST"),
		mailPage.MailCampaignNewPage).Name("admin.mail.campaignsNew")
	pages.GET("/my/mail-campaigns",
		mw.PageAuthz("/admin/my/mail-campaigns"),
		mailPage.MyMailCampaignsPage).Name("admin.mail.myMailCampaigns")
	pages.GET("/mail-campaigns/assign-form",
		builtin.CasbinMiddlewareForPathAs("/admin/mail-campaigns/assign", "POST"),
		mailPage.MailCampaignAssignForm).Name("admin.mail.mailCampaignsAssignForm")
	pages.POST("/mail-campaigns/assign",
		builtin.CasbinMiddlewareForPath("/admin/mail-campaigns/assign"),
		pageview.HTMLFragment, mailPage.MailCampaignAssignSave).Name("admin.mail.mailCampaignsAssign")
	pages.POST("/mail/campaign/save", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/campaign/save"), mailPage.MailCampaignSave).Name("admin.mail.campaignSave")
	pages.POST("/mail/campaign/start", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignStart).Name("admin.mail.campaignStart")
	pages.POST("/mail/campaign/cancel-schedule", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignCancelSchedule).Name("admin.mail.campaignCancelSchedule")
	pages.POST("/mail/campaign/delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignDelete).Name("admin.mail.campaignDelete")
	pages.POST("/mail/campaigns/bulk-delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignsBulkDelete).Name("admin.mail.campaignsBulkDelete")

	pages.GET("/mail/campaign",
		mw.PageAuthz("/api/mail/campaign/list"),
		mailPage.MailCampaignPage).Name("admin.mail.campaign")

	// 历史入口 /admin/mail/marketing 跳到联系人页：鉴权对象跟目标页一致（联系人列表），
	// 不能只靠组级会话/CSRF 就留下一条未登记的页面入口。
	pages.GET("/mail/marketing",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailMarketingRedirect).Name("admin.mail.marketing")

	pages.GET("/mail/segments",
		mw.PageAuthz("/api/mail/segment/list"),
		mailPage.MailSegmentsPage).Name("admin.mail.segments")
	pages.POST("/mail/segment/save", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/segment/save"), mailPage.MailSegmentSave).Name("admin.mail.segmentSave")
	pages.POST("/mail/segment/preview", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/segment/preview"), mailPage.MailSegmentPreview).Name("admin.mail.segmentPreview")
	pages.POST("/mail/segment/delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/segment/delete"), mailPage.MailSegmentDelete).Name("admin.mail.segmentDelete")

	pages.GET("/mail/automation",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationPage).Name("admin.mail.automation")

	pages.GET("/mail/automation/runs",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationRunsPage).Name("admin.mail.automationRuns")
	pages.GET("/mail/automation/run",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationRunDetail).Name("admin.mail.automationRun")

	pages.GET("/mail/automation/canvas",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationCanvas).Name("admin.mail.automationCanvas")
	pages.POST("/mail/automation/status", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/automation/status"), mailPage.MailAutomationStatus).Name("admin.mail.automationStatus")
	pages.POST("/mail/automation/delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationDelete).Name("admin.mail.automationDelete")
	pages.POST("/mail/automations/bulk-delete", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationsBulkDelete).Name("admin.mail.automationsBulkDelete")
	pages.POST("/mail/automation/tick", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/mail/automation/tick"), mailPage.MailAutomationTick).Name("admin.mail.automationTick")
}

// RegisterTools 把 mail 的 MCP 工具注册到应用工具表。
func (m *MailModule) RegisterTools(reg *mcp.Registry) error {
	tools, err := MCPTools(m.Service)
	if err != nil {
		return err
	}
	return reg.RegisterAll(tools...)
}

// RegisterTaskHandlers 登记邮件相关队列处理器。
func (m *MailModule) RegisterTaskHandlers(db *gorm.DB) {
	mailservice.RegisterMailTaskHandler(db, m.secret)
	mailservice.RegisterMailTrackTaskHandler(db, m.secret)
	mailservice.RegisterMailAutomationTaskHandler(db, m.secret)
	mailservice.RegisterMailProviderEventHandler(db)
}

// Tasks 交出 mail 的后台循环。
func (m *MailModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
