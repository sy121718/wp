package mailhttp

import (
	mailcontract "go_wp/internal/module/mail/contract"
	mailmcp "go_wp/internal/module/mail/inbound/mcp"
	"go_wp/pkg/wiring"
)

// Assemble 是邮件模块的装配入口：构造服务、挂后台 API / 页面组与访客追踪路由、
// 注册营销工具，交出邮件与追踪两份能力，并登记保留期与自动化两个后台循环。
//
// 发信密钥（app.secret）由 SetupMailRoutes 自己读配置，不经过装配层。
func Assemble(caps *wiring.Caps) {
	svc, tasks := SetupMailRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps), wiring.AdminPages(caps))
	caps.Provide(mailcontract.CapMailService, svc)
	caps.Provide(mailcontract.CapTrackingService, svc)
	caps.AddTasks(tasks...)

	// 追踪路由是访客面：打开 / 点击 / 退订都靠令牌，不需要登录。
	SetupTrackingRoutes(wiring.Router(caps), svc)

	if mailTools, err := mailmcp.QueryTools(svc); err != nil {
		panic("营销工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(mailTools...); err != nil {
		panic("营销工具注册失败：" + err.Error())
	}

	contactWriter, ok := svc.(mailcontract.ContactWriter)
	if !ok {
		panic("营销模块未实现写工具所需的 ContactWriter，装配缺陷")
	}
	if contactWriteTools, err := mailmcp.ContactWriteTools(contactWriter); err != nil {
		panic("联系人写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(contactWriteTools...); err != nil {
		panic("联系人写工具注册失败：" + err.Error())
	}

	if setupTools, err := mailmcp.MailSetupTools(svc); err != nil {
		panic("发信配置工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(setupTools...); err != nil {
		panic("发信配置工具注册失败：" + err.Error())
	}

	campaignWriter, ok := svc.(mailcontract.CampaignWriter)
	if !ok {
		panic("营销模块未实现写工具所需的 CampaignWriter，装配缺陷")
	}
	if campaignWriteTools, err := mailmcp.CampaignWriteTools(campaignWriter); err != nil {
		panic("群发活动写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(campaignWriteTools...); err != nil {
		panic("群发活动写工具注册失败：" + err.Error())
	}

	templateWriter, ok := svc.(mailmcp.TemplateWriter)
	if !ok {
		panic("营销模块未实现模板写工具所需的方法，装配缺陷")
	}
	if templateTools, err := mailmcp.TemplateTools(templateWriter, svc); err != nil {
		panic("邮件模板工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(templateTools...); err != nil {
		panic("邮件模板工具注册失败：" + err.Error())
	}
}
