package mailhttp

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
	mailmcp "go_wp/internal/module/mail/inbound/mcp"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// SetupMailRoutes 挂邮件后台 API。服务由应用启动层构造后传入：发信密钥是构造
// 参数，任务处理器、页面组、追踪路由与 MCP 工具都由启动层各自调用。
func SetupMailRoutes(g *mw.RouteGroup, svc *mailservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	mail := g.Group("/mail")
	mail.GET("/account/list", handle.AccountList)
	mail.POST("/account/save", handle.AccountSave)
	mail.POST("/account/delete", handle.AccountDelete)
	mail.POST("/account/default", handle.AccountSetDefault)
	mail.POST("/account/test", handle.AccountTestSend)
	mail.GET("/template/list", handle.TemplateList)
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

// BackgroundTasks 交出邮件的保留期清理与自动化推进两个周期任务。
func BackgroundTasks(svc *mailservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "mail.retention", Start: func(ctx context.Context) func() {
			return mailservice.StartMailRetentionScheduler(ctx, svc)
		}},
		{Name: "mail.automation", Start: func(ctx context.Context) func() {
			return mailservice.StartMailAutomationScheduler(ctx, svc)
		}},
	}
}

// MailConfig 是 mail 模块构造自身所需的依赖。
type MailConfig struct {
	DB     *gorm.DB
	Secret string
}

// MailModule 是 mail 模块的装配结果。
type MailModule struct {
	Service *mailservice.Service

	secret string
	tasks  []lifecycle.BackgroundTask
}

// NewMailModule 构造 mail 服务。
func NewMailModule(c MailConfig) *MailModule {
	svc := mailservice.NewService(c.DB, c.Secret)
	return &MailModule{
		Service: svc,
		secret:  c.Secret,
		tasks:   BackgroundTasks(svc),
	}
}

// Setup 挂载 mail 的 API、追踪路由与后台页面。
func (m *MailModule) Setup(p *platform.Platform) {
	SetupMailRoutes(p.API, m.Service)
	SetupTrackingRoutes(p.Router, m.Service)
	SetupMailPages(p.AdminPages, m.Service)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("mail 工具注册失败: " + err.Error())
		}
	}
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
	mailservice.RegisterMailTrackTaskHandler(db)
	mailservice.RegisterMailAutomationTaskHandler(db, m.secret)
}

// Tasks 交出 mail 的后台循环。
func (m *MailModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
