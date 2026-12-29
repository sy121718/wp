package routers

import (
	"context"
	"fmt"

	adminhttp "go_wp/internal/module/admin/http"
	artifacthttp "go_wp/internal/module/artifact/http"
	blueprinthttp "go_wp/internal/module/blueprint/http"
	buildhttp "go_wp/internal/module/build/http"
	knowledgehttp "go_wp/internal/module/knowledge/http"
	mailhttp "go_wp/internal/module/mail/http"
	mediahttp "go_wp/internal/module/media/http"
	projecthttp "go_wp/internal/module/project/http"
	publicationhttp "go_wp/internal/module/publication/http"
	skillhttp "go_wp/internal/module/skill/http"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	"go_wp/internal/module/sysconfig/outbound/runstat"
	userhttp "go_wp/internal/module/user/http"
	webhookhttp "go_wp/internal/module/webhook/http"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func (a *assembly) installFoundation(w *moduleWiring) error {
	login, err := adminLoginProtection()
	if err != nil {
		return fmt.Errorf("读取 admin 登录保护配置: %w", err)
	}
	w.admin = adminhttp.NewAdminModule(adminhttp.AdminDeps{Login: login, Platform: w.platform, DevMode: w.debug})
	if err := w.admin.Service.ValidateLoginProtection(a.bgCtx); err != nil {
		return fmt.Errorf("校验 admin 登录保护: %w", err)
	}
	a.attachAdminGroups(w)
	w.assignables = w.admin.Service
	if err := a.installSecurityModule(w); err != nil {
		return fmt.Errorf("装配 security 模块: %w", err)
	}

	w.projects = projecthttp.NewProjectModule(projecthttp.ProjectDeps{Platform: w.platform})
	a.reloadFeatures = w.projects.Service.ReloadFeatures
	if err := a.reloadFeatures(context.Background()); err != nil {
		return fmt.Errorf("装载 project 功能配置: %w", err)
	}
	w.admin.Service.Link(w.projects.Service.ActiveFeatures)
	a.hostRegistry = w.projects.HostRegistry
	a.siteSvc = w.projects.Sites

	w.knowledge = knowledgehttp.NewKnowledgeModule(knowledgehttp.KnowledgeDeps{
		Platform: w.platform, Projects: w.projects.Service,
	})
	w.skill = skillhttp.NewSkillModule(skillhttp.SkillDeps{
		Platform: w.platform, Knowledge: w.knowledge.Service, Projects: w.projects.Service,
	})
	w.artifacts = artifacthttp.NewArtifactModule(artifacthttp.ArtifactDeps{Platform: w.platform})
	w.publications = publicationhttp.NewPublicationModule(publicationhttp.PublicationDeps{Platform: w.platform, Sites: w.projects.Sites, Projects: w.projects.Service})
	w.media = mediahttp.NewMediaModule(mediahttp.MediaDeps{Platform: w.platform})
	w.blueprints = blueprinthttp.NewBlueprintModule(blueprinthttp.BlueprintDeps{Platform: w.platform})
	w.builds = buildhttp.NewBuildModule(buildhttp.BuildDeps{Platform: w.platform})
	w.mail = mailhttp.NewMailModule(mailhttp.MailDeps{Platform: w.platform, Secret: w.secret, Assignables: w.assignables})
	w.webhooks = webhookhttp.NewWebhookModule(webhookhttp.WebhookDeps{Platform: w.platform, Secret: w.secret})

	w.users = userhttp.NewUserModule(userhttp.UserDeps{
		Challenge: a.visitorChallenge,
		Features:  w.projects.Service,
		Platform:  w.platform, Mail: w.mail.Service, SiteName: w.appName,
		PublicMiddleware: []web.Middleware{a.hostScopeMiddleware()},
	})
	w.sysconfig = sysconfighttp.NewSysConfigModule(sysconfighttp.SysConfigDeps{
		Platform: w.platform,
		Secret:   w.secret,
		// 诊断页的指标来源：DB 池与队列积压由组合根提供；进程内 LocalCache 与
		// task.Runner 目前没有全局共享实例，未接线时页面显示 not_enabled。
		Diagnostics: runstat.New(runstat.Deps{
			DB:         database.GetDB,
			QueueStats: queue.Stats,
			// 模板渲染统计来自平台装配的页面渲染器（buildPlatform 里那个 Set 上
			// 注册的 AfterRender 钩子），这里只做只读搬运。
			TemplateStats:  templateRenderStats,
			FlightRecorder: a.runtimeOpts.FlightRecorder,
			FeatureStatus:  a.features.Status,
			ScheduleStatus: a.runtimeOpts.ScheduleStatus,
		}),
		CaptureTrace: a.runtimeOpts.CaptureTrace,
		OnChanged: func() {
			i18n.Invalidate()
			if w.sysconfig != nil && w.sysconfig.Service != nil {
				w.sysconfig.Service.InvalidateCountries()
				w.sysconfig.Service.InvalidateAppearance()
				w.sysconfig.Service.InvalidateCDN()
				a.refreshCDNRuntime(context.Background(), w.sysconfig.Service)
			}
			if w.pageSvc == nil {
				return
			}
			if err := w.pageSvc.MarkStaleForI18n(context.Background()); err != nil {
				logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
			}
		},
	})
	pageview.SetConsoleAppearanceProvider(func() pageview.ConsoleAppearance {
		if w.sysconfig == nil || w.sysconfig.Service == nil {
			return pageview.ConsoleAppearance{}
		}
		a := w.sysconfig.Service.GetAppearance(context.Background())
		return pageview.ConsoleAppearance{
			ThemeMode:     a.ThemeMode,
			Palette:       a.ThemePalette,
			CustomPrimary: a.CustomPrimary,
			LoginPreset:   a.LoginPreset,
			LoginStyle:    a.LoginStyle,
			BrandDomain:   a.BrandDomain,
		}
	})
	return nil
}

// templateRenderStats 把页面渲染器的只读渲染统计交给诊断页。
//
// 渲染统计的写入点只有平台装配的那一个 Set（AfterRender 钩子）；
// 这里不采集、不派生，只做类型搬运。
func templateRenderStats() runstat.TemplateRenderStats {
	s := text.PageRenderStats()
	return runstat.TemplateRenderStats{
		Total:             s.Total,
		Slow:              s.Slow,
		SlowThreshold:     s.SlowThreshold,
		LastErrorTemplate: s.LastErrorTemplate,
		LastErrorText:     s.LastErrorText,
	}
}
