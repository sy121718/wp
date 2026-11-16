package mailhttp

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/config"
	mailcontract "go_wp/internal/module/mail/contract"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupMailRoutes 装配邮件路由；返回的后台任务由装配层统一启动与停止。
func SetupMailRoutes(rg *mw.RouteGroup, db *gorm.DB, pages *gin.RouterGroup) (mailcontract.MailService, []lifecycle.BackgroundTask) {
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
	g := rg.Group("/mail")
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

	setupMailPageRoutes(rg.Registry(), pages, svc)

	return svc, mailBackgroundTasks(svc)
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
