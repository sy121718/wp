package mailhttp

import (
	"context"

	"go_wp/config"
	mailcontract "go_wp/internal/module/mail/contract"
	mailmcp "go_wp/internal/module/mail/inbound/mcp"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/lifecycle"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[mailcontract.MailService](mailcontract.CapMailService, SetupMailRoutes)
	// 发信与追踪是同一个服务的两个面，追踪能力复用邮件实例，不重复构造。
	wiring.Alias[mailcontract.TrackingService](mailcontract.CapTrackingService, mailcontract.CapMailService)
}

// SetupMailRoutes 是邮件模块唯一入口：取依赖、构造服务、挂后台 API / 页面组与访客
// 追踪路由、注册营销工具、登记保留期与自动化两个后台循环。
//
// 发信密钥（app.secret）在这里自己读配置，不经过装配层。
func SetupMailRoutes(caps *wiring.Caps) mailcontract.MailService {
	db := wiring.DB(caps)
	secret := ""
	if v, err := config.GetViper(); err == nil && v != nil {
		secret = v.GetString("app.secret")
	}

	svc := mailservice.NewService(mailmodel.NewMailModel(db))
	svc.SetCipherSecret(secret)

	mailservice.RegisterMailTaskHandler(db, secret)

	mailservice.RegisterMailTrackTaskHandler(db)

	mailservice.RegisterMailAutomationTaskHandler(db, secret)

	handle := NewHandle(svc)
	g := wiring.AuthorizedAPI(caps).Group("/mail")
	g.GET("/account/list", handle.AccountList)
	g.POST("/account/save", handle.AccountSave)
	g.POST("/account/delete", handle.AccountDelete)
	g.POST("/account/default", handle.AccountSetDefault)
	g.POST("/account/test", handle.AccountTestSend)
	g.GET("/template/list", handle.TemplateList)
	g.POST("/template/save", handle.TemplateSave)
	g.POST("/template/delete", handle.TemplateDelete)
	g.GET("/contact/list", handle.ContactList)
	g.POST("/contact/import", handle.ContactImport)
	g.POST("/contact/status", handle.ContactStatus)

	g.POST("/contact/save", pageview.HTMLFragment, handle.ContactSave)
	g.POST("/contact/delete", pageview.HTMLFragment, handle.ContactDelete)
	g.POST("/contact/tag", pageview.HTMLFragment, handle.ContactTag)

	g.GET("/campaign/list", handle.CampaignList)
	g.GET("/campaign/get", handle.CampaignGet)
	g.POST("/campaign/save", handle.CampaignSave)
	g.POST("/campaign/delete", handle.CampaignDelete)
	g.POST("/campaign/start", handle.CampaignStart)

	g.GET("/automation/list", handle.AutomationList)
	g.GET("/automation/get", handle.AutomationGet)
	g.POST("/automation/save", handle.AutomationSave)
	g.POST("/automation/status", handle.AutomationStatus)

	g.POST("/automation/layout", handle.AutomationLayout)
	g.POST("/automation/delete", handle.AutomationDelete)
	g.POST("/automation/start", handle.AutomationStartRun)
	g.GET("/automation/run/list", handle.AutomationRunList)
	g.GET("/automation/run/detail", handle.AutomationRunDetail)

	g.POST("/automation/tick", handle.AutomationTick)

	setupMailPageRoutes(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc)

	caps.AddTasks(mailBackgroundTasks(svc)...)

	// 追踪路由是访客面：打开 / 点击 / 退订都靠令牌，不需要登录。
	SetupTrackingRoutes(wiring.Router(caps), svc)

	var mailSvc mailcontract.MailService = svc
	if mailTools, err := mailmcp.QueryTools(mailSvc); err != nil {
		panic("营销工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(mailTools...); err != nil {
		panic("营销工具注册失败：" + err.Error())
	}

	contactWriter, ok := mailSvc.(mailcontract.ContactWriter)
	if !ok {
		panic("营销模块未实现写工具所需的 ContactWriter，装配缺陷")
	}
	if contactWriteTools, err := mailmcp.ContactWriteTools(contactWriter); err != nil {
		panic("联系人写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(contactWriteTools...); err != nil {
		panic("联系人写工具注册失败：" + err.Error())
	}

	if setupTools, err := mailmcp.MailSetupTools(mailSvc); err != nil {
		panic("发信配置工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(setupTools...); err != nil {
		panic("发信配置工具注册失败：" + err.Error())
	}

	campaignWriter, ok := mailSvc.(mailcontract.CampaignWriter)
	if !ok {
		panic("营销模块未实现写工具所需的 CampaignWriter，装配缺陷")
	}
	if campaignWriteTools, err := mailmcp.CampaignWriteTools(campaignWriter); err != nil {
		panic("群发活动写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(campaignWriteTools...); err != nil {
		panic("群发活动写工具注册失败：" + err.Error())
	}

	templateWriter, ok := mailSvc.(mailmcp.TemplateWriter)
	if !ok {
		panic("营销模块未实现模板写工具所需的方法，装配缺陷")
	}
	if templateTools, err := mailmcp.TemplateTools(templateWriter, mailSvc); err != nil {
		panic("邮件模板工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(templateTools...); err != nil {
		panic("邮件模板工具注册失败：" + err.Error())
	}

	caps.Provide(mailcontract.CapMailService, mailSvc)
	return mailSvc
}

// mailBackgroundTasks 登记邮件模块的两个周期任务；启动与停止统一由装配层负责。
func mailBackgroundTasks(svc *mailservice.Service) []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{
		{Name: "mail.retention", Start: func(ctx context.Context) func() {
			return mailservice.StartMailRetentionScheduler(ctx, svc)
		}},
		{Name: "mail.automation", Start: func(ctx context.Context) func() {
			return mailservice.StartMailAutomationScheduler(ctx, svc)
		}},
	}
}
