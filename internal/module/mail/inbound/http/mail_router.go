package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"net/http"
	"time"

	mailcontract "go_wp/internal/module/mail/contract"
	mailtasks "go_wp/internal/module/mail/inbound/tasks"
	mailrender "go_wp/internal/module/mail/render"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/lifecycle"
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

	mail := g.Group("/mail").Scene(mailErrScene)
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

	mail.JSON().GET("/contact/export", web.PrivateNoStore, handle.ContactExport)
	mail.JSON().POST("/contact/erase", handle.ContactErase)
	mail.JSON().GET("/account/list", handle.AccountList)
	mail.JSON().POST("/account/save", handle.AccountSave).OnSuccess(mailenums.MsgSaveSuccess)
	mail.JSON().POST("/account/delete", handle.AccountDelete).OnSuccess(mailenums.MsgDeleteSuccess)
	mail.JSON().POST("/account/default", handle.AccountSetDefault).OnSuccess(mailenums.MsgSaveSuccess)
	mail.JSON().POST("/account/test", handle.AccountTestSend).OnSuccess(mailenums.MsgTestSent)
	mail.JSON().GET("/template/list", handle.TemplateList)
	mail.JSON().GET("/template/presets", handle.TemplatePresetsAPI)
	mail.JSON().GET("/template/versions", handle.TemplateVersionsAPI)
	mail.JSON().POST("/template/rollback", handle.TemplateRollbackAPI)
	mail.JSON().GET("/template/variables", handle.VariableCatalogAPI)
	mail.JSON().POST("/template/save", handle.TemplateSave).OnSuccess(mailenums.MsgSaveSuccess)
	mail.JSON().POST("/template/delete", handle.TemplateDelete).OnSuccess(mailenums.MsgDeleteSuccess)
	mail.JSON().GET("/contact/list", handle.ContactList)
	mail.JSON().POST("/contact/import", handle.ContactImport).OnSuccess(mailenums.MsgImportSuccess)
	mail.JSON().POST("/contact/status", handle.ContactStatus).OnSuccess(mailenums.MsgSaveSuccess)

	mail.POST("/contact/save", handle.ContactSave)
	mail.POST("/contact/delete", handle.ContactDelete)
	mail.POST("/contact/tag", handle.ContactTag)

	mail.JSON().GET("/campaign/list", handle.CampaignList)
	mail.JSON().GET("/campaign/get", handle.CampaignGet)
	mail.JSON().POST("/campaign/save", handle.CampaignSave).OnSuccess(mailenums.MsgSaveSuccess)
	mail.JSON().POST("/campaign/delete", handle.CampaignDelete).OnSuccess(mailenums.MsgDeleteSuccess)
	mail.JSON().POST("/campaign/start", handle.CampaignStart).OnSuccess(mailenums.MsgCampaignStarted)

	mail.JSON().GET("/automation/list", handle.AutomationList)
	mail.JSON().GET("/automation/get", handle.AutomationGet)
	mail.JSON().POST("/automation/save", handle.AutomationSave)
	mail.JSON().POST("/automation/status", handle.AutomationStatus).OnSuccess(mailenums.MsgSaveSuccess)

	mail.JSON().POST("/automation/layout", handle.AutomationLayout).OnSuccess(mailenums.MsgSaveSuccess)
	mail.JSON().POST("/automation/delete", handle.AutomationDelete).OnSuccess(mailenums.MsgDeleteSuccess)
	mail.JSON().POST("/automation/start", handle.AutomationStartRun).OnSuccess(mailenums.MsgAutomationStarted)
	mail.JSON().GET("/automation/run/list", handle.AutomationRunList)
	mail.JSON().GET("/automation/run/detail", handle.AutomationRunDetail)

	mail.JSON().POST("/automation/tick", handle.AutomationTick)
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
	svc := mailservice.NewService(d.Platform.DB, d.Secret, mailrender.Renderer{})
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
	setupMailOpenAPI(p.OpenAPI, m.Service)
	setupMailTrackingRoutes(p.Router, m.Service)
	setupMailWebhookRoutes(p.Router, m.Service)
	setupMailPreferenceRoutes(p.Router, m.Service)
	setupMailPagesWithDeps(p.AdminPages, m.Service, m.assignables, assignment.NewStore(p.DB))
}

// setupMailTrackingRoutes 挂邮件追踪路由；它只由 Setup 调用。
func setupMailTrackingRoutes(router *web.Router, svc mailcontract.TrackingService) {
	if router == nil || svc == nil {
		return
	}
	h := NewTrackingHandle(svc)
	limit := mw.RequestRateLimitMiddleware(120, time.Minute)
	router.Stream().GET("/_t/o/:token", web.StrictNoStore, limit, h.Open)
	router.Fragment().GET("/_t/c/:token", limit, h.Click)
	router.Fragment().GET("/_t/u/:token", web.NoStore, limit, h.Unsubscribe)
	// RFC 8058 One-Click 退订：访客业务端点，token 验签即鉴权，不写权限表。
	router.Fragment().POST("/_t/u/:token", web.NoStore, limit, h.UnsubscribeOneClick)
}

// setupMailWebhookRoutes 挂投递商入站回调：访客业务端点，验签 + 限流 + 请求体上限，
// 不走登录/CSRF/Casbin，也不写权限表。
func setupMailWebhookRoutes(router *web.Router, svc mailcontract.ProviderEventService) {
	if router == nil || svc == nil {
		return
	}
	h := NewWebhookHandle(svc)
	router.JSON().POST("/webhooks/mail/:accountToken", mw.RequestRateLimitMiddleware(120, time.Minute), h.Receive)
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
	router.Page().GET("/_t/p/:token", web.Chain(append([]web.Middleware{web.NoStore}, guard...), h.Page)...)
	router.Fragment().POST("/_t/p/:token", web.Chain(append([]web.Middleware{web.NoStore}, guard...), h.Save)...)
	router.Fragment().POST("/_t/p", web.Chain(append([]web.Middleware{web.NoStore}, guard...), h.Save)...)
	router.Fragment().GET("/_t/v/:token", web.Chain(append([]web.Middleware{web.NoStore}, guard...), h.Confirm)...)
	// 公共订阅表单：访客面，限流 + 请求体上限；订阅服务校验一次性验证码。
	router.Scene(mailErrScene).JSON().POST("/api/site/mail/subscribe", web.Chain(guard, h.Subscribe)...)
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
	pages = pages.Scene(mailErrScene)
	mailPage := NewHandle(svc, store, assignables)

	pages.GET("/mail",
		mw.PageAuthz("/api/mail/account/list"),
		mailPage.MailPage).Name("admin.mail.index")
	pages.GET("/mail/accounts/new",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountNewPage).Name("admin.mail.accountsNew")
	editPages := pages.Group("", web.NoStore)
	editPages.GET("/mail/accounts/edit",
		mw.PageAuthzAs("/api/mail/account/save", "POST"),
		mailPage.MailAccountEditPage).Name("admin.mail.accountsEdit")
	pages.POST("/mail/account/save", mw.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountSave).Name("admin.mail.accountSave")
	pages.POST("/mail/account/delete", mw.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountDelete).Name("admin.mail.accountDelete")
	pages.POST("/mail/account/default", mw.CasbinMiddlewareForPath("/api/mail/account/default"), mailPage.MailAccountDefault).Name("admin.mail.accountDefault")
	pages.POST("/mail/account/resume", mw.CasbinMiddlewareForPath("/api/mail/account/save"), mailPage.MailAccountResume).Name("admin.mail.accountResume")
	pages.POST("/mail/account/test", mw.CasbinMiddlewareForPath("/api/mail/account/test"), mailPage.MailAccountTest).Name("admin.mail.accountTest")

	pages.GET("/mail/templates",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplatesPage).Name("admin.mail.templates")

	pages.GET("/mail/templates/editor",
		mw.PageAuthz("/api/mail/template/list"),
		mailPage.MailTemplateEditor).Name("admin.mail.templatesEditor")
	pages.POST("/mail/template/save", mw.CasbinMiddlewareForPath("/api/mail/template/save"), mailPage.MailTemplateSave).Name("admin.mail.templateSave")
	pages.POST("/mail/template/delete", mw.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplateDelete).Name("admin.mail.templateDelete")

	pages.POST("/mail/accounts/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/account/delete"), mailPage.MailAccountsBulkDelete).Name("admin.mail.accountsBulkDelete")
	pages.POST("/mail/templates/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/template/delete"), mailPage.MailTemplatesBulkDelete).Name("admin.mail.templatesBulkDelete")

	pages.GET("/mail/contacts",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailContactsPage).Name("admin.mail.contacts")

	pages.GET("/mail/contacts/new", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactNewPage).Name("admin.mail.contactsNew")
	pages.GET("/mail/contacts/edit", mw.PageAuthzAs("/api/mail/contact/save", "POST"), mailPage.MailContactEditPage).Name("admin.mail.contactsEdit")
	pages.GET("/mail/contacts/import", mw.PageAuthzAs("/api/mail/contact/import", "POST"), mailPage.MailContactImportPage).Name("admin.mail.contactsImport")

	pages.POST("/mail/contact/import", mw.CasbinMiddlewareForPath("/api/mail/contact/import"), mailPage.MailContactImport).Name("admin.mail.contactImport")
	pages.POST("/mail/contact/status", mw.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactStatus).Name("admin.mail.contactStatus")
	pages.POST("/mail/contacts/bulk-status", mw.CasbinMiddlewareForPath("/api/mail/contact/status"), mailPage.MailContactsBulkStatus).Name("admin.mail.contactsBulkStatus")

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
		mw.CasbinMiddlewareForPathAs("/admin/mail-campaigns/assign", "POST"),
		mailPage.MailCampaignAssignForm).Fragment().Name("admin.mail.mailCampaignsAssignForm")
	pages.POST("/mail-campaigns/assign",
		mw.CasbinMiddlewareForPath("/admin/mail-campaigns/assign"),
		mailPage.MailCampaignAssignSave).Name("admin.mail.mailCampaignsAssign")
	pages.POST("/mail/campaign/save", mw.CasbinMiddlewareForPath("/api/mail/campaign/save"), mailPage.MailCampaignSave).Name("admin.mail.campaignSave")
	pages.POST("/mail/campaign/start", mw.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignStart).Name("admin.mail.campaignStart")
	pages.POST("/mail/campaign/cancel-schedule", mw.CasbinMiddlewareForPath("/api/mail/campaign/start"), mailPage.MailCampaignCancelSchedule).Name("admin.mail.campaignCancelSchedule")
	pages.POST("/mail/campaign/delete", mw.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignDelete).Name("admin.mail.campaignDelete")
	pages.POST("/mail/campaigns/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/campaign/delete"), mailPage.MailCampaignsBulkDelete).Name("admin.mail.campaignsBulkDelete")

	pages.GET("/mail/campaign",
		mw.PageAuthz("/api/mail/campaign/list"),
		mailPage.MailCampaignPage).Name("admin.mail.campaign")

	// 历史入口 /admin/mail/marketing 跳到联系人页：鉴权对象跟目标页一致（联系人列表），
	// 不能只靠组级会话/CSRF 就留下一条未登记的页面入口。
	pages.Page().GET("/mail/marketing",
		mw.PageAuthz("/api/mail/contact/list"),
		mailPage.MailMarketingRedirect).Name("admin.mail.marketing")

	pages.GET("/mail/segments",
		mw.PageAuthz("/api/mail/segment/list"),
		mailPage.MailSegmentsPage).Name("admin.mail.segments")
	pages.GET("/mail/campaign/plan-form",
		mw.PageAuthzAs("/api/mail/campaign/start", http.MethodPost),
		mailPage.MailCampaignPlanDrawer).Fragment().Name("admin.mail.campaignPlanForm")
	pages.POST("/mail/segment/save", mw.CasbinMiddlewareForPath("/api/mail/segment/save"), mailPage.MailSegmentSave).Name("admin.mail.segmentSave")
	pages.POST("/mail/segment/preview", mw.CasbinMiddlewareForPath("/api/mail/segment/preview"), mailPage.MailSegmentPreview).Fragment().Name("admin.mail.segmentPreview")
	pages.GET("/mail/segments/new", mw.PageAuthzAs("/api/mail/segment/save", http.MethodPost), mailPage.MailSegmentNewDrawer).Fragment().Name("admin.mail.segmentsNew")
	editPages.GET("/mail/segments/form", mw.PageAuthzAs("/api/mail/segment/save", http.MethodPost), mailPage.MailSegmentEditDrawer).Fragment().Name("admin.mail.segmentsForm")
	pages.POST("/mail/segment/delete", mw.CasbinMiddlewareForPath("/api/mail/segment/delete"), mailPage.MailSegmentDelete).Name("admin.mail.segmentDelete")
	pages.POST("/mail/segments/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/segment/delete"), mailPage.MailSegmentsBulkDelete).Name("admin.mail.segmentsBulkDelete")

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
	pages.POST("/mail/automation/status", mw.CasbinMiddlewareForPath("/api/mail/automation/status"), mailPage.MailAutomationStatus).Name("admin.mail.automationStatus")
	pages.POST("/mail/automation/delete", mw.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationDelete).Name("admin.mail.automationDelete")
	pages.POST("/mail/automations/bulk-delete", mw.CasbinMiddlewareForPath("/api/mail/automation/delete"), mailPage.MailAutomationsBulkDelete).Name("admin.mail.automationsBulkDelete")
	pages.POST("/mail/automation/tick", mw.CasbinMiddlewareForPath("/api/mail/automation/tick"), mailPage.MailAutomationTick).Name("admin.mail.automationTick")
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

func setupMailOpenAPI(api *web.Router, svc *mailservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &mailOpenAPIHandle{svc: svc}
	g := api.Group("/mail")
	g.GET("/campaigns", h.CampaignCatalog).OpenAPI(web.APIMeta{Domain: "mail", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/mail/campaign/list", Method: "GET"}}, Summary: "查询全局活动状态与投递数，每页 20 条，不含联系人", Query: maildto.CampaignCatalogQuery{}})
	g.GET("/options", h.CampaignOptions).OpenAPI(web.APIMeta{Domain: "mail", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/mail/account/list", Method: "GET"}, {Path: "/api/mail/template/list", Method: "GET"}, {Path: "/api/mail/segment/list", Method: "GET"}}, Summary: "查询全局可用营销账号、非系统模板和分群 ID，每类每页 20 条", Query: maildto.CampaignCatalogQuery{}})
	g.POST("/drafts", h.CampaignDraft).OpenAPI(web.APIMeta{Domain: "mail", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/mail/campaign/save", Method: "POST"}, {Path: "/api/mail/account/list", Method: "GET"}, {Path: "/api/mail/template/list", Method: "GET"}, {Path: "/api/mail/segment/list", Method: "GET"}}, Summary: "创建指定分群的全局邮件活动草稿，不排期、不发送", SupportsDryRun: true, RequiresIdem: true, Req: maildto.CampaignDraftReq{}})
	g.POST("/drafts/subject", h.ReviseCampaignDraft).OpenAPI(web.APIMeta{Domain: "mail", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/api/mail/campaign/list", Method: "GET"}, {Path: "/api/mail/campaign/save", Method: "POST"}}, Summary: "按原主题与活动 ID 修改邮件活动草稿主题，不排期、不发送", SupportsDryRun: true, RequiresIdem: true, Req: maildto.CampaignSubjectReq{}})
}
