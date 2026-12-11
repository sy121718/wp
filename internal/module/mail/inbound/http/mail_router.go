package mailhttp

import (
	"fmt"
	"net/http"
	"time"

	mailcontract "go_wp/internal/module/mail/contract"
	mailmcp "go_wp/internal/module/mail/inbound/mcp"
	mailtasks "go_wp/internal/module/mail/inbound/tasks"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// setupMailRoutes 挂邮件后台 API，只由 Setup 调用：发信密钥是构造参数，
// 任务处理器、页面组、追踪路由与 MCP 工具都由启动层各自调用。
func setupMailRoutes(g *web.Router, svc *mailservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc, nil, nil)

	mail := g.Group("/mail")
	mail.JSON().GET("/segment/list", handle.SegmentList)
	mail.JSON().POST("/segment/save", handle.SegmentSaveAPI)
	mail.JSON().POST("/segment/preview", handle.SegmentPreviewAPI)
	mail.JSON().POST("/segment/delete", handle.SegmentDeleteAPI)
	mail.JSON().GET("/list/list", handle.ListListAPI)
	mail.JSON().POST("/list/save", handle.ListSaveAPI)
	mail.JSON().POST("/list/delete", handle.ListDeleteAPI)
	mail.JSON().GET("/dashboard", handle.DashboardAPI)
	mail.JSON().GET("/account/health", handle.AccountHealthAPI)
	mail.JSON().GET("/account/domain-auth", handle.DomainAuthAPI)

	mail.JSON().GET("/contact/export", handle.ContactExport)
	mail.JSON().POST("/contact/erase", handle.ContactErase)
	mail.JSON().GET("/account/list", handle.AccountList)
	mail.JSON().POST("/account/save", handle.AccountSave)
	mail.JSON().POST("/account/delete", handle.AccountDelete)
	mail.JSON().POST("/account/default", handle.AccountSetDefault)
	mail.JSON().POST("/account/test", handle.AccountTestSend)
	mail.JSON().GET("/template/list", handle.TemplateList)
	mail.JSON().GET("/template/presets", handle.TemplatePresetsAPI)
	mail.JSON().GET("/template/versions", handle.TemplateVersionsAPI)
	mail.JSON().POST("/template/rollback", handle.TemplateRollbackAPI)
	mail.JSON().GET("/template/variables", handle.VariableCatalogAPI)
	mail.JSON().POST("/template/save", handle.TemplateSave)
	mail.JSON().POST("/template/delete", handle.TemplateDelete)
	mail.JSON().GET("/contact/list", handle.ContactList)
	mail.JSON().POST("/contact/import", handle.ContactImport)
	mail.JSON().POST("/contact/status", handle.ContactStatus)

	mail.Fragment().POST("/contact/save", handle.ContactSave)
	mail.Fragment().POST("/contact/delete", handle.ContactDelete)
	mail.Fragment().POST("/contact/tag", handle.ContactTag)

	mail.JSON().GET("/campaign/list", handle.CampaignList)
	mail.JSON().GET("/campaign/get", handle.CampaignGet)
	mail.JSON().POST("/campaign/save", handle.CampaignSave)
	mail.JSON().POST("/campaign/delete", handle.CampaignDelete)
	mail.JSON().POST("/campaign/start", handle.CampaignStart)

	mail.JSON().GET("/automation/list", handle.AutomationList)
	mail.JSON().GET("/automation/get", handle.AutomationGet)
	mail.JSON().POST("/automation/save", handle.AutomationSave)
	mail.JSON().POST("/automation/status", handle.AutomationStatus)

	mail.JSON().POST("/automation/layout", handle.AutomationLayout)
	mail.JSON().POST("/automation/delete", handle.AutomationDelete)
	mail.JSON().POST("/automation/start", handle.AutomationStartRun)
	mail.JSON().GET("/automation/run/list", handle.AutomationRunList)
	mail.JSON().GET("/automation/run/detail", handle.AutomationRunDetail)

	mail.JSON().POST("/automation/tick", handle.AutomationTick)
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
	setupMailPagesWithDeps(p.AdminPages, m.Service, m.assignables, assignment.NewStore(p.DB))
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
	router.JSON().GET("/_t/o/:token", h.Open)
	router.JSON().GET("/_t/c/:token", h.Click)
	router.JSON().GET("/_t/u/:token", h.Unsubscribe)
	// RFC 8058 One-Click 退订：访客业务端点，token 验签即鉴权，不写权限表。
	router.JSON().POST("/_t/u/:token", h.UnsubscribeOneClick)
}

// setupMailWebhookRoutes 挂投递商入站回调：访客业务端点，验签 + 请求体上限，
// 不走登录/CSRF/Casbin，也不写权限表。
func setupMailWebhookRoutes(router *web.Router, svc mailcontract.ProviderEventService) {
	if router == nil || svc == nil {
		return
	}
	h := NewWebhookHandle(svc)
	router.JSON().POST("/webhooks/mail/:accountToken", h.Receive)
}

// setupMailPreferenceRoutes 挂访客偏好中心与 double opt-in 确认：token 验签即鉴权。
func setupMailPreferenceRoutes(router *web.Router, svc mailcontract.PreferenceService) {
	if router == nil || svc == nil {
		return
	}
	h := NewPreferenceHandle(svc)
	// 访客端点统一挂限流与请求体上限（无需登录；token 验签即鉴权）。
	guard := []web.Middleware{
		mw.RequestRateLimitMiddleware(60, time.Minute),
		mw.RequestBodyLimitMiddleware(64<<10, 64<<10),
	}
	router.JSON().GET("/_t/p/:token", web.Chain(guard, h.Page)...)
	router.JSON().POST("/_t/p/:token", web.Chain(guard, h.Save)...)
	router.JSON().POST("/_t/p", web.Chain(guard, h.Save)...)
	router.JSON().GET("/_t/v/:token", web.Chain(guard, h.Confirm)...)
	// 公共订阅表单：访客面，限流 + 请求体上限；验证码由部署层站点中间件在接到本路由前统一校验。
	router.JSON().POST("/api/site/mail/subscribe", web.Chain(guard, h.Subscribe)...)
}

// setupMailPages 装配邮件后台页面与 HTML 写入口；它只由 Setup 调用。
func setupMailPages(pages *web.Router, svc mailcontract.MailService) {
	setupMailPagesWithDeps(pages, svc, nil, nil)
}

func setupMailPagesWithDeps(pages *web.Router, svc mailcontract.MailService,
	assignables assignment.Directory, store *assignment.Store) {
	if pages == nil || svc == nil {
		return
	}
	mailPage := NewHandle(svc, store, assignables)

	pages.Page().GET("/mail",
		mw.PageAuthz("/api/mail/account/list"),
		mailPage.MailPage).Name("admin.mail.index")
	pages.Page().GET("/mail/accounts/new",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountNewPage).Name("admin.mail.accountsNew")
	pages.Page().GET("/mail/accounts/edit",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountEditPage).Name("admin.mail.accountsEdit")
	pages.Fragment().POST("/mail/account/save", mw.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountSave).Name("admin.mail.accountSave")
	pages.Fragment().POST("/mail/account/delete", mw.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountDelete).Name("admin.mail.accountDelete")
	pages.Fragment().POST("/mail/account/default", mw.CasbinMiddlewareForPath("/api/mail/account/default"), mailPage.MailAccountDefault).Name("admin.mail.accountDefault")
	pages.Fragment().POST("/mail/account/resume", mw.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountResume).Name("admin.mail.accountResume")
	pages.Fragment().POST("/mail/account/test", mw.CasbinMiddlewareForPath("/api/mail/account/test"), mailPage.MailAccountTest).Name("admin.mail.accountTest")

	pages.Page().GET("/mail/templates",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplatesPage).Name("admin.mail.templates")

	pages.Page().GET("/mail/templates/editor",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplateEditor).Name("admin.mail.templatesEditor")
	pages.Fragment().POST("/mail/template/save", mw.CasbinMiddlewareForPath("/api/mail/template/save"), mailPage.MailTemplateSave).Name("admin.mail.templateSave")
	pages.Fragment().POST("/mail/template/delete", mw.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplateDelete).Name("admin.mail.templateDelete")

	pages.Fragment().POST("/mail/accounts/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountsBulkDelete).Name("admin.mail.accountsBulkDelete")
	pages.Fragment().POST("/mail/templates/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplatesBulkDelete).Name("admin.mail.templatesBulkDelete")

	pages.Page().GET("/mail/contacts",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailContactsPage).Name("admin.mail.contacts")

	pages.Page().GET("/mail/contacts/new", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactNewPage).Name("admin.mail.contactsNew")
	pages.Page().GET("/mail/contacts/edit", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactEditPage).Name("admin.mail.contactsEdit")
	pages.Page().GET("/mail/contacts/import", mw.PageAuthzAs("/api/mail/contact/import", "POST"), mailPage.MailContactImportPage).Name("admin.mail.contactsImport")

	pages.Fragment().POST("/mail/contact/import", mw.CasbinMiddlewareForPath("/api/mail/contact/import"), mailPage.MailContactImport).Name("admin.mail.contactImport")
	pages.Fragment().POST("/mail/contact/status", mw.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactStatus).Name("admin.mail.contactStatus")
	pages.Fragment().POST("/mail/contacts/bulk-status", mw.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactsBulkStatus).Name("admin.mail.contactsBulkStatus")

	pages.Page().GET("/mail/campaigns",
		mw.PageAuthz("/api/mail/campaign/list"),
		mailPage.MailCampaignsPage).Name("admin.mail.campaigns")
	pages.Page().GET("/mail/campaigns/new",
		mw.PageAuthzAs("/api/mail/campaign/save", "POST"),
		mailPage.MailCampaignNewPage).Name("admin.mail.campaignsNew")
	pages.Page().GET("/my/mail-campaigns",
		mw.PageAuthz("/admin/my/mail-campaigns"),
		mailPage.MyMailCampaignsPage).Name("admin.mail.myMailCampaigns")
	pages.Page().GET("/mail-campaigns/assign-form",
		mw.CasbinMiddlewareForPathAs("/admin/mail-campaigns/assign", "POST"),
		mailPage.MailCampaignAssignForm).Name("admin.mail.mailCampaignsAssignForm")
	pages.Fragment().POST("/mail-campaigns/assign",
		mw.CasbinMiddlewareForPath("/admin/mail-campaigns/assign"),
		mailPage.MailCampaignAssignSave).Name("admin.mail.mailCampaignsAssign")
	pages.Fragment().POST("/mail/campaign/save", mw.CasbinMiddlewareForPath("/api/mail/campaign/save"), mailPage.MailCampaignSave).Name("admin.mail.campaignSave")
	pages.Fragment().POST("/mail/campaign/start", mw.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignStart).Name("admin.mail.campaignStart")
	pages.Fragment().POST("/mail/campaign/cancel-schedule", mw.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignCancelSchedule).Name("admin.mail.campaignCancelSchedule")
	pages.Fragment().POST("/mail/campaign/delete", mw.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignDelete).Name("admin.mail.campaignDelete")
	pages.Fragment().POST("/mail/campaigns/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignsBulkDelete).Name("admin.mail.campaignsBulkDelete")

	pages.Page().GET("/mail/campaign",
		mw.PageAuthz("/api/mail/campaign/list"),
		mailPage.MailCampaignPage).Name("admin.mail.campaign")

	// 历史入口 /admin/mail/marketing 跳到联系人页：鉴权对象跟目标页一致（联系人列表），
	// 不能只靠组级会话/CSRF 就留下一条未登记的页面入口。
	pages.Page().GET("/mail/marketing",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailMarketingRedirect).Name("admin.mail.marketing")

	pages.Page().GET("/mail/segments",
		mw.PageAuthz("/api/mail/segment/list"),
		mailPage.MailSegmentsPage).Name("admin.mail.segments")
	pages.Fragment().GET("/mail/campaign/plan-form",
		mw.PageAuthzAs("/api/mail/campaign/start", http.MethodPost),
		mailPage.MailCampaignPlanDrawer).Name("admin.mail.campaignPlanForm")
	pages.Fragment().POST("/mail/segment/save", mw.CasbinMiddlewareForPath("/api/mail/segment/save"), mailPage.MailSegmentSave).Name("admin.mail.segmentSave")
	pages.Fragment().POST("/mail/segment/preview", mw.CasbinMiddlewareForPath("/api/mail/segment/preview"), mailPage.MailSegmentPreview).Name("admin.mail.segmentPreview")
	pages.Fragment().GET("/mail/segments/new", mw.PageAuthzAs("/api/mail/segment/save", http.MethodPost), mailPage.MailSegmentNewDrawer).Name("admin.mail.segmentsNew")
	pages.Fragment().GET("/mail/segments/form", mw.PageAuthzAs("/api/mail/segment/save", http.MethodPost), mailPage.MailSegmentEditDrawer).Name("admin.mail.segmentsForm")
	pages.Fragment().POST("/mail/segment/delete", mw.CasbinMiddlewareForPath("/api/mail/segment/delete"), mailPage.MailSegmentDelete).Name("admin.mail.segmentDelete")
	pages.Fragment().POST("/mail/segments/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/segment/delete"), mailPage.MailSegmentsBulkDelete).Name("admin.mail.segmentsBulkDelete")

	pages.Page().GET("/mail/automation",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationPage).Name("admin.mail.automation")

	pages.Page().GET("/mail/automation/runs",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationRunsPage).Name("admin.mail.automationRuns")
	pages.Page().GET("/mail/automation/run",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationRunDetail).Name("admin.mail.automationRun")

	pages.Page().GET("/mail/automation/canvas",
		mw.PageAuthz("/api/mail/automation/list"),
		mailPage.MailAutomationCanvas).Name("admin.mail.automationCanvas")
	pages.Fragment().POST("/mail/automation/status", mw.CasbinMiddlewareForPath("/api/mail/automation/status"), mailPage.MailAutomationStatus).Name("admin.mail.automationStatus")
	pages.Fragment().POST("/mail/automation/delete", mw.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationDelete).Name("admin.mail.automationDelete")
	pages.Fragment().POST("/mail/automations/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationsBulkDelete).Name("admin.mail.automationsBulkDelete")
	pages.Fragment().POST("/mail/automation/tick", mw.CasbinMiddlewareForPath("/api/mail/automation/tick"), mailPage.MailAutomationTick).Name("admin.mail.automationTick")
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
func (m *MailModule) RegisterTaskHandlers() {
	m.Service.RegisterSendTaskHandlers()
	m.Service.RegisterTrackTaskHandler()
	m.Service.RegisterAutomationTaskHandler()
	m.Service.RegisterProviderEventHandler()
}

// Tasks 交出 mail 的后台循环。
func (m *MailModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
