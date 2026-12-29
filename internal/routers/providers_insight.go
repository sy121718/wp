package routers

import (
	"context"
	"time"

	aicontract "go_wp/internal/module/ai/contract"
	aihttp "go_wp/internal/module/ai/http"
	l10ntranslator "go_wp/internal/module/ai/outbound/l10ntranslator"
	analyticshttp "go_wp/internal/module/analytics/http"
	commentcontract "go_wp/internal/module/comment/contract"
	commenthttp "go_wp/internal/module/comment/http"
	contenthttp "go_wp/internal/module/content/http"
	imbothttp "go_wp/internal/module/imbot/http"
	livechathttp "go_wp/internal/module/livechat/http"
	producthttp "go_wp/internal/module/product/http"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	userhttp "go_wp/internal/module/user/http"
	workbenchhttp "go_wp/internal/module/workbench/http"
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

func (w *moduleWiring) provideComment() commenthttp.CommentDeps {
	return commenthttp.CommentDeps{
		EntityTypes: []commentcontract.EntityType{
			contenthttp.CommentEntityType(),
			producthttp.CommentEntityType(),
		},
		Policy:               commentcontract.NewCompositePolicy(w.products.Service, w.content.Service),
		PublicReadMiddleware: []web.Middleware{w.a.hostScopeMiddleware()},
	}
}

func (w *moduleWiring) provideAnalytics() analyticshttp.AnalyticsDeps {
	return analyticshttp.AnalyticsDeps{
		PublicMiddleware: []web.Middleware{collectHostScopeMiddleware(w.a.hostRegistry)},
	}
}

func (w *moduleWiring) provideAi() aihttp.AIDeps {
	directory := &workbenchDirectory{
		registry: w.projects.HostRegistry, projects: w.projects.Service,
		sites: w.projects.Sites, publications: w.publications.Service,
	}
	return aihttp.AIDeps{
		CanAccess:    routeAuthorizer(w.a.router, false),
		WorkbenchCtx: aiworkspace.New(w.knowledge.Service, w.skill.Service, directory),
		PageEvents:   directory,
	}
}

func (w *moduleWiring) readyAi() error {
	// 由组合根接入翻译端口，避免基础层反向依赖 AI。
	w.l10n.SetTranslator(l10ntranslator.New(w.ai.Service), aicontract.MarketRoleKeys, w.ai.Service)
	return nil
}

func (w *moduleWiring) provideImbot() imbothttp.ImbotDeps {
	return imbothttp.ImbotDeps{Assistant: w.ai.Assistant}
}

func (w *moduleWiring) provideLivechat() livechathttp.LivechatDeps {
	return livechathttp.LivechatDeps{
		PublicMiddleware: []web.Middleware{w.a.hostScopeMiddleware(), userhttp.VisitorCSRFMiddleware()},
	}
}

func (w *moduleWiring) readyLivechat() error {
	// 未命中管理员命令的入站消息交给在线客服匹配访客会话与坐席指令。
	w.imbot.Service.SetSecondaryInboundHandler(w.livechat.Service.HandleIMInbound)
	return nil
}

func (w *moduleWiring) provideWorkbench() workbenchhttp.WorkbenchDeps {
	return workbenchhttp.WorkbenchDeps{Collections: w.content.Collections}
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
