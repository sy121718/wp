package routers

import (
	"context"
	"time"

	aicontract "go_wp/internal/module/ai/contract"
	aihttp "go_wp/internal/module/ai/inbound/http"
	l10ntranslator "go_wp/internal/module/ai/outbound/l10ntranslator"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	commentcontract "go_wp/internal/module/comment/contract"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	imbothttp "go_wp/internal/module/imbot/inbound/http"
	livechathttp "go_wp/internal/module/livechat/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	seohttp "go_wp/internal/module/seo/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/internal/routers/aiworkspace"
	"go_wp/pkg/web"
)

type workbenchDirectory struct {
	publications pubcontract.PageCommitReader
	registry     projectcontract.ActiveSiteDirectory
	projects     projectcontract.ProjectLister
	sites        projectcontract.SiteReader
}

func (a *workbenchDirectory) ActiveSiteNames(ids []string) []aicontract.WorkbenchSite {
	if a == nil || a.registry == nil || a.sites == nil {
		return nil
	}
	rows := a.registry.ActiveSiteNames(ids)
	out := make([]aicontract.WorkbenchSite, 0, len(rows))
	for _, row := range rows {
		out = append(out, aicontract.WorkbenchSite(row))
	}
	return out
}

func (a *workbenchDirectory) ListProjects(ctx context.Context) ([]aicontract.WorkbenchProject, error) {
	if a == nil || a.projects == nil {
		return nil, nil
	}
	rows, err := a.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]aicontract.WorkbenchProject, 0, len(rows))
	for _, r := range rows {
		out = append(out, aicontract.WorkbenchProject{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

func (a *workbenchDirectory) ListSites(ctx context.Context, projectID string) ([]aicontract.WorkbenchSite, error) {
	if a == nil || a.sites == nil {
		return nil, nil
	}
	rows, err := a.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]aicontract.WorkbenchSite, 0, len(rows))
	for _, row := range rows {
		out = append(out, aicontract.WorkbenchSite{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name})
	}
	return out, nil
}

func (a *workbenchDirectory) GetSite(ctx context.Context, projectID, siteID string) (*aicontract.WorkbenchSite, error) {
	if a == nil || a.sites == nil {
		return nil, nil
	}
	row, err := a.sites.GetSite(ctx, projectID, siteID)
	if err != nil || row == nil {
		return nil, err
	}
	return &aicontract.WorkbenchSite{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name}, nil
}

func (a *assembly) installInsight(w *moduleWiring) {
	products := w.products.Service
	settings := w.sysconfig.Service

	w.comments = commenthttp.NewCommentModule(commenthttp.CommentDeps{
		Platform: w.platform,
		EntityTypes: []commentcontract.EntityType{
			contenthttp.CommentEntityType(),
			producthttp.CommentEntityType(),
		},
		Policy:               commentcontract.NewCompositePolicy(products, w.content.Service),
		ReviewHook:           products,
		Authors:              w.users.Service,
		PublicReadMiddleware: []web.Middleware{a.hostScopeMiddleware()},
		PublicMiddleware: []web.Middleware{
			a.hostScopeMiddleware(),
			userhttp.VisitorIdentityMiddleware(w.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
		Projects: w.projects.Service,
		Pepper:   w.secret,
	})
	analyticsMod := analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsDeps{
		Sites:            w.projects.Sites,
		Platform:         w.platform,
		Pepper:           w.secret,
		Projects:         w.projects.Service,
		PublicMiddleware: []web.Middleware{collectHostScopeMiddleware(a.hostRegistry)},
	})
	w.analytics = analyticsMod
	seoMod := seohttp.NewSeoModule(seohttp.SeoDeps{
		Platform: w.platform, CipherSecret: w.secret, Analytics: analyticsMod.Service,
		Projects: w.projects.Service,
		Sites:    w.projects.Sites,
	})
	w.seo = seoMod
	directory := &workbenchDirectory{registry: w.projects.HostRegistry, projects: w.projects.Service, sites: w.projects.Sites, publications: w.publications.Service}
	aiContext := aiworkspace.New(w.knowledge.Service, w.skill.Service, directory)
	w.ai = aihttp.NewAIModule(aihttp.AIDeps{
		Navigation: w.admin.Service, CanAccess: routeAuthorizer(a.router, false),
		Platform: w.platform, Secret: w.secret, Settings: settings,
		PermDirectory: w.admin.Service,
		Admins:        w.admin.Service,
		AdminStates:   w.admin.Service,
		WorkbenchCtx:  aiContext, PageEvents: directory, DraftPreview: w.pageSvc,
	})
	w.imbot = imbothttp.NewImbotModule(imbothttp.ImbotDeps{
		Platform:      w.platform,
		Secret:        w.secret,
		Projects:      w.projects.Service,
		AI:            w.ai.Service,
		Assistant:     w.ai.Assistant,
		Admins:        w.admin.Service,
		AdminStates:   w.admin.Service,
		Traffic:       analyticsMod.Service,
		Orders:        w.orders.Service,
		Inventory:     w.inventories.Service,
		PermDirectory: w.admin.Service,
	})
	w.livechat = livechathttp.NewLivechatModule(livechathttp.LivechatDeps{
		Platform:         w.platform,
		Secret:           w.secret,
		Projects:         w.projects.Service,
		ModuleSettings:   w.projects.Service,
		AI:               w.ai.Service,
		Knowledge:        w.knowledge.Service,
		Admins:           w.admin.Service,
		RoleMembers:      w.admin.Service,
		PermDirectory:    w.admin.Service,
		IMBridge:         w.imbot.Service,
		Hub:              w.hub,
		PublicMiddleware: []web.Middleware{a.hostScopeMiddleware(), userhttp.VisitorCSRFMiddleware()},
	})
	// 将 IM 机器人未命中管理员命令前的入站消息先交由在线客服匹配访客会话与坐席上下线指令。
	w.imbot.Service.SetSecondaryInboundHandler(w.livechat.Service.HandleIMInbound)
	// l10n 是基础层，不能 import ai；由组合根把 AI 侧实现的槽位翻译端口接上。
	w.l10n.SetTranslator(l10ntranslator.New(w.ai.Service), aicontract.MarketRoleKeys, w.ai.Service)
	w.workbench = workbenchhttp.NewWorkbenchModule(workbenchhttp.WorkbenchDeps{
		Platform: w.platform,
		Pages:    w.pageSvc, Blocks: w.blocks.Service, Templates: w.templates.Service,
		Products: products, Catalog: products, Collections: w.content.Collections, Instances: w.presentations.Service,
		Blueprints: w.blueprints.Service, Articles: w.content.Service,
		Orders: w.orders.Service, Analytics: analyticsMod.Service,
		PageKinds: w.pageSvc, Currencies: settings,
		Projects:  w.projects.Service,
		HomePrefs: w.admin.Service,
		AIConfig:  settings,
	})
}

func (a *workbenchDirectory) PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]aicontract.PageCommit, error) {
	rows, err := a.publications.PageCommits(ctx, project, site, at, id)
	if err != nil {
		return nil, err
	}
	events := make([]aicontract.PageCommit, len(rows))
	for i, row := range rows {
		events[i] = aicontract.PageCommit{ID: row.ID, Path: row.Path, CompletedAt: row.CompletedAt}
	}
	return events, nil
}
