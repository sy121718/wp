package routers

import (
	"go_wp/internal/module/admin/outbound/aipermdirectory"
	aihttp "go_wp/internal/module/ai/inbound/http"
	l10ntranslator "go_wp/internal/module/ai/outbound/l10ntranslator"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	commentcontract "go_wp/internal/module/comment/contract"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/web"
)

func (a *assembly) installInsight(w *moduleWiring) {
	products := w.products.Service
	settings := w.sysconfig.Service

	w.comments = commenthttp.NewCommentModule(commenthttp.CommentDeps{
		Platform: w.platform,
		EntityTypes: []commentcontract.EntityType{
			contenthttp.CommentEntityType(),
			producthttp.CommentEntityType(),
		},
		Policy: products,
		PublicMiddleware: []web.Middleware{
			userhttp.VisitorIdentityMiddleware(w.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
		Projects: w.projects.Service,
	})
	analyticsMod := analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsDeps{
		Platform: w.platform, Pepper: w.secret,
		Projects: w.projects.Service,
	})
	w.analytics = analyticsMod
	seoMod := seohttp.NewSeoModule(seohttp.SeoDeps{
		Platform: w.platform, CipherSecret: w.secret, Analytics: analyticsMod.Service,
		Projects: w.projects.Service,
	})
	w.seo = seoMod
	w.ai = aihttp.NewAIModule(aihttp.AIDeps{
		Platform: w.platform, Secret: w.secret, Tools: a.toolReg, Settings: settings,
		PermIndex:     buildPermIndexFromPolicy(),
		PermDirectory: aipermdirectory.New(w.admin.Service),
	})
	// l10n 是基础层，不能 import ai；由组合根把 AI 侧实现的槽位翻译端口接上。
	w.l10n.SetTranslator(l10ntranslator.New(w.ai.Service))
	w.workbench = workbenchhttp.NewWorkbenchModule(workbenchhttp.WorkbenchDeps{
		Platform: w.platform,
		Pages:    w.pageSvc, Blocks: w.blocks.Service, Templates: w.templates.Service,
		Products: products, ProductSearch: products, Collections: w.content.Collections, Instances: w.presentations.Service,
		Blueprints: w.blueprints.Service, Articles: w.content.Service,
		Orders: w.orders.Service, Analytics: analyticsMod.Service,
		PageKinds: w.pageSvc, Currencies: settings,
		Projects: w.projects.Service,
	})
}
