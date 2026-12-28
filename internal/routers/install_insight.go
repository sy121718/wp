package routers

import (
	"context"
	"errors"
	"time"

	aicontract "go_wp/internal/module/ai/contract"
	aihttp "go_wp/internal/module/ai/inbound/http"
	l10ntranslator "go_wp/internal/module/ai/outbound/l10ntranslator"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	commentcontract "go_wp/internal/module/comment/contract"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	imbothttp "go_wp/internal/module/imbot/inbound/http"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	livechathttp "go_wp/internal/module/livechat/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	seohttp "go_wp/internal/module/seo/inbound/http"
	skillcontract "go_wp/internal/module/skill/contract"
	skillservice "go_wp/internal/module/skill/service"
	userhttp "go_wp/internal/module/user/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/web"
)

type aiWorkbenchContextAdapter struct {
	publications pubcontract.PageCommitReader
	projects     projectcontract.ProjectLister
	sites        projectcontract.SiteReader
	knowledge    knowledgecontract.SearchService
	skills       *skillservice.Service
}

func (a *aiWorkbenchContextAdapter) ListProjects(ctx context.Context) ([]aicontract.WorkbenchProject, error) {
	if a == nil || a.projects == nil {
		return nil, errors.New("工作台工程目录未接入")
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

func (a *aiWorkbenchContextAdapter) ListSites(ctx context.Context, projectID string) ([]aicontract.WorkbenchSite, error) {
	if a == nil || a.sites == nil {
		return nil, errors.New("工作台站点目录未接入")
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

func (a *aiWorkbenchContextAdapter) GetSite(ctx context.Context, projectID, siteID string) (*aicontract.WorkbenchSite, error) {
	if a == nil || a.sites == nil {
		return nil, errors.New("工作台站点目录未接入")
	}
	row, err := a.sites.GetSite(ctx, projectID, siteID)
	if err != nil || row == nil {
		return nil, err
	}
	return &aicontract.WorkbenchSite{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name}, nil
}

func (a *aiWorkbenchContextAdapter) SearchKnowledge(ctx context.Context, projectID, siteID, query string, limit int) ([]aicontract.WorkbenchKnowledge, error) {
	if a == nil || a.knowledge == nil {
		return nil, errors.New("工作台知识检索未接入")
	}
	hits, err := a.knowledge.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, SiteID: siteID, Query: query, Limit: limit, NaturalLanguage: true})
	if err != nil {
		return nil, err
	}
	out := make([]aicontract.WorkbenchKnowledge, 0, len(hits))
	for _, h := range hits {
		out = append(out, aicontract.WorkbenchKnowledge{SiteID: h.SiteID, SourceType: h.SourceType, DocKey: h.DocKey, Title: h.Title, VersionNo: h.VersionNo, ChunkNo: h.ChunkNo, Snippet: h.Snippet})
	}
	return out, nil
}

func (a *aiWorkbenchContextAdapter) ListSkills(ctx context.Context, projectID string) ([]aicontract.WorkbenchSkill, error) {
	if a == nil || a.skills == nil {
		return nil, errors.New("工作台技能目录未接入")
	}
	page, err := a.skills.Page(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("工作台技能目录缺少响应")
	}
	out := make([]aicontract.WorkbenchSkill, 0, len(page.Skills))
	for _, s := range page.Skills {
		if !s.Enabled {
			continue
		}
		out = append(out, aicontract.WorkbenchSkill{
			Key:         s.Key,
			Name:        s.Name,
			Description: s.Description,
		})
	}
	return out, nil
}

func (a *aiWorkbenchContextAdapter) RunSkill(ctx context.Context, projectID, skillKey, params string, actorID uint64) (string, error) {
	if a == nil || a.skills == nil {
		return "", errors.New("工作台技能未接入")
	}
	res, err := a.skills.RunForJob(ctx, skillcontract.RunRequest{
		ProjectID: projectID,
		SkillKey:  skillKey,
		Params:    params,
		ActorID:   actorID,
	})
	if err != nil {
		return "", err
	}
	if res == nil {
		return "", errors.New("工作台技能缺少响应")
	}
	return string(res.Result), nil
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
	aiContext := &aiWorkbenchContextAdapter{projects: w.projects.Service, skills: w.skill.Service, sites: w.projects.Sites, knowledge: w.knowledge.Service, publications: w.publications.Service}
	w.ai = aihttp.NewAIModule(aihttp.AIDeps{
		Navigation: w.admin.Service, CanAccess: routeAuthorizer(a.router, false),
		Platform: w.platform, Secret: w.secret, Settings: settings,
		PermDirectory: w.admin.Service,
		Admins:        w.admin.Service,
		AdminStates:   w.admin.Service,
		WorkbenchCtx:  aiContext, PageEvents: aiContext, DraftPreview: w.pageSvc,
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

func (a *aiWorkbenchContextAdapter) RecallDesign(ctx context.Context, projectID, topic, query string) (string, error) {
	return a.skills.RecallDesign(ctx, projectID, topic, query)
}

func (a *aiWorkbenchContextAdapter) PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]aicontract.PageCommit, error) {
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
