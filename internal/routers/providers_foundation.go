package routers

import (
	"context"
	"fmt"

	adminhttp "go_wp/internal/module/admin/http"
	businessentityhttp "go_wp/internal/module/businessentity/http"
	businessentityservice "go_wp/internal/module/businessentity/service"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	"go_wp/internal/module/sysconfig/outbound/runstat"
	userhttp "go_wp/internal/module/user/http"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// provideAdmin 只补需要读取环境的登录策略，其他依赖由生成器注入。
func (w *moduleWiring) provideAdmin() (adminhttp.AdminDeps, error) {
	login, err := adminLoginProtection()
	if err != nil {
		return adminhttp.AdminDeps{}, fmt.Errorf("读取 admin 登录保护配置: %w", err)
	}
	return adminhttp.AdminDeps{Login: login}, nil
}

func (w *moduleWiring) readyAdmin() error {
	if err := w.admin.Service.ValidateLoginProtection(w.a.bgCtx); err != nil {
		return fmt.Errorf("校验 admin 登录保护: %w", err)
	}
	w.a.attachAdminGroups(w)
	if w.platform.AdminPages == nil {
		return fmt.Errorf("装配 admin 模块后缺少后台路由组 Platform.AdminPages")
	}
	w.assignables = w.admin.Service
	return nil
}

func (w *moduleWiring) readyProject() error {
	a := w.a
	a.reloadFeatures = w.projects.Service.ReloadFeatures
	if err := a.reloadFeatures(context.Background()); err != nil {
		return fmt.Errorf("装载 project 功能配置: %w", err)
	}
	w.admin.Service.Link(w.projects.Service.ActiveFeatures)
	a.hostRegistry = w.projects.HostRegistry
	a.siteSvc = w.projects.Sites
	return w.initTranslation()
}

func (w *moduleWiring) provideUser() userhttp.UserDeps {
	return userhttp.UserDeps{
		Challenge:        w.a.visitorChallenge,
		PublicMiddleware: []web.Middleware{w.a.hostScopeMiddleware()},
	}
}

func (w *moduleWiring) readyUser() error {
	host, identity := w.a.hostScopeMiddleware(), userhttp.VisitorIdentityMiddleware(w.users.Service)
	w.visitorIdentity = []web.Middleware{host, identity}
	w.visitorWrites = []web.Middleware{host, identity, userhttp.VisitorCSRFMiddleware()}
	return nil
}

func (w *moduleWiring) provideSysconfig() sysconfighttp.SysConfigDeps {
	a := w.a
	return sysconfighttp.SysConfigDeps{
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
	}
}

func (w *moduleWiring) readySysconfig() error {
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

func (w *moduleWiring) provideBusinessentity() businessentityhttp.Deps {
	return businessentityhttp.Deps{Projects: businessentityservice.ProjectPorts{ExistsPort: w.projects.Service, Sites: w.projects.Sites}}
}
