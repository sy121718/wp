package routers

import (
	"context"

	"go_wp/internal/builder/publish"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blockservice "go_wp/internal/module/block/service"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nhttp "go_wp/internal/module/l10n/inbound/http"
	l10nservice "go_wp/internal/module/l10n/service"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navigationservice "go_wp/internal/module/navigation/service"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	presentationservice "go_wp/internal/module/presentation/service"
	producthttp "go_wp/internal/module/product/inbound/http"
	publicationservice "go_wp/internal/module/publication/service"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/realtime"
	"go_wp/pkg/web"
)

func (a *assembly) installContentCore(w *moduleWiring) {
	w.masterdata = masterdatahttp.NewMasterDataModule(masterdatahttp.MasterDataDeps{
		Platform: w.platform, Projects: w.projects.Service,
	})
	contentMod, err := contenthttp.NewContentModule(contenthttp.ContentDeps{
		Platform: w.platform, Invalidator: a.fanout,
		Projects: w.projects.Service, Sites: w.projects.Sites, ModuleSettings: w.projects.Service,
	})
	if err != nil {
		panic(err)
	}
	w.content = contentMod
	w.templates = contenttemplatehttp.NewContentTemplateModule(contenttemplatehttp.ContentTemplateDeps{
		Platform: w.platform, Entities: contentMod.Entities,
		Projects: w.projects.Service,
	})
	w.blocks = blockhttp.NewBlockModule(blockhttp.BlockDeps{
		Platform: w.platform, Projects: w.projects.Service,
	})
	w.navigation = navigationhttp.NewNavigationModule(navigationhttp.NavigationDeps{
		Platform: w.platform, Projects: w.projects.Service,
		Sites: w.projects.Sites,
	})
}

func (a *assembly) installPublishing(w *moduleWiring) {
	// 实时广播中心：AI 预译进度的 worker 写点推送与在线客服/后台进度条共用同一个 Hub。
	// 工程命名空间由 realtime.Scope.ProjectID 承担，不按模块各建一个 Hub。
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		logger.Scene("init").Error(err, "初始化实时广播中心失败")
		panic(err)
	}
	w.hub = hub
	settings := w.sysconfig.Service
	registry := l10n.NewRegistry()
	// slug 槽位的归一化与保留前缀校验依赖工程的语言清单与 URL 方案：
	// 由组合根注入读口，l10n 服务不反向依赖 project 模块（不变量 9）。
	directory := l10nservice.NewDirectory()
	w.l10n = l10nservice.New(l10nservice.Deps{
		DB: w.platform.DB, Registry: registry, Invalidator: a.fanout, Directory: directory, Progress: hub,
		SlugPolicy: func(ctx context.Context, projectID string) (publish.SlugPolicy, error) {
			langs, err := w.projects.Service.EnabledLangs(ctx, projectID)
			if err != nil {
				return publish.SlugPolicy{}, err
			}
			defaultLang, err := w.projects.Service.DefaultLocale(ctx, projectID)
			if err != nil {
				return publish.SlugPolicy{}, err
			}
			rule := pipeline.LangURLRuleForProjectWithDefault(ctx, w.projects.Service, projectID, defaultLang)
			return publish.SlugPolicy{Rule: rule, Langs: langs}, nil
		},
		Locales: func(ctx context.Context, projectID string) ([]string, string, error) {
			langs, err := w.projects.Service.EnabledLangs(ctx, projectID)
			if err != nil {
				return nil, "", err
			}
			defaultLang, err := w.projects.Service.DefaultLocale(ctx, projectID)
			if err != nil {
				return nil, "", err
			}
			return langs, defaultLang, nil
		},
		// worker 重启后恢复 pending 作业：工程清单来自 project 模块读口。
		ProjectIDs: func(ctx context.Context) ([]string, error) {
			return w.projects.Service.ListProjectIDs(ctx)
		},
	})

	w.page = pagehttp.NewPageModule(pagehttp.PageDeps{
		Platform:       w.platform,
		ProjectCreator: w.projects.Service,
		Artifacts:      w.artifacts.Service,
		Publications:   w.publications.Service,
		Blocks:         w.blocks.Service,
		Collections:    w.content.Collections,
		Navigation:     w.navigation.Service,
		Media:          w.media.Service,
		PageLinkDeps: pageservice.PageLinkDeps{
			Sites:             w.projects.Sites,
			Blueprints:        w.blueprints.Service,
			BuildQueue:        w.builds.Service,
			Products:          w.products.Service,
			Entities:          w.content.Entities,
			StructureTemplate: w.templates.Service,
			TemplateExistence: w.templates.Service,
			ActionInvalidator: a.fanout,
			CheckoutCountries: settings.Countries,
			L10n:              w.l10n,
		},
		Projects: w.projects.Service,
	})
	w.pageSvc = w.page.Service
	w.publications.Service.Link(publicationservice.PublicationLinkDeps{PagePathKinds: w.pageSvc})

	// 实体槽位 Provider：由组合根显式注册，引擎与 pkg 不认识业务模块（不变量 9）。
	if err := registry.RegisterProvider(w.pageSvc.L10nProvider()); err != nil {
		panic(err)
	}
	if err := registry.RegisterProvider(w.blocks.Service.L10nProvider()); err != nil {
		panic(err)
	}
	if err := registry.RegisterProvider(w.products.Service.L10nProvider()); err != nil {
		panic(err)
	}
	if err := registry.RegisterProvider(w.products.Service.CategoryL10nProvider()); err != nil {
		panic(err)
	}
	if err := registry.RegisterProvider(w.navigation.Service.L10nProvider()); err != nil {
		panic(err)
	}
	if err := registry.RegisterProvider(w.content.Service.L10nProvider()); err != nil {
		panic(err)
	}

	// 实体目录：翻译中心要能列出「从没翻译过」的实体，所以由拥有实体的模块给事实。
	if err := directory.Register(l10n.EntityPage, w.pageSvc.L10nDirectory()); err != nil {
		panic(err)
	}
	if err := directory.Register(l10n.EntityBlock, w.blocks.Service.L10nDirectory()); err != nil {
		panic(err)
	}
	if err := directory.Register(l10n.EntityProduct, w.products.Service.L10nDirectory()); err != nil {
		panic(err)
	}
	if err := directory.Register(l10n.EntityCategory, w.products.Service.L10nCategoryDirectory()); err != nil {
		panic(err)
	}
	if err := directory.Register(l10n.EntityArticle, w.content.Service.L10nDirectory()); err != nil {
		panic(err)
	}
	if err := directory.Register(l10n.EntityNavigation, w.navigation.Service.L10nDirectory()); err != nil {
		panic(err)
	}

	// 构建期内容译文读口：数据源/页面/展示渲染都从这里取已审译文，
	// 不再有 sys_translation 的旁路。晚接是因为这些模块先于本地化服务构造。
	w.content.Service.Link(contentservice.ContentLinkDeps{SourceTranslator: w.l10n})
	w.products.Link(producthttp.ProductDeps{Translator: w.l10n, L10nEnqueuer: w.l10n})
	w.pageSvc.Link(pageservice.PageLinkDeps{SourceTranslator: w.l10n})
	w.content.Service.Link(contentservice.ContentLinkDeps{L10nEnqueuer: w.l10n})
	w.navigation.Service.Link(navigationservice.NavigationLinkDeps{L10nEnqueuer: w.l10n})
	w.blocks.Service.Link(blockservice.BlockLinkDeps{L10nEnqueuer: w.l10n})

	w.i18n = i18nhttp.NewModule(i18nhttp.Deps{Platform: w.platform, Pages: w.pageSvc, Dict: settings})
	w.l10nCenter = l10nhttp.NewModule(l10nhttp.Deps{
		Platform: w.platform, Service: w.l10n,
		ListProjects: func(ctx context.Context) ([]l10ncontract.ProjectOption, error) {
			list, err := w.projects.Service.List(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]l10ncontract.ProjectOption, 0, len(list))
			for _, item := range list {
				out = append(out, l10ncontract.ProjectOption{ID: item.ID, Name: item.Name})
			}
			return out, nil
		},
		EnabledLangs: func(ctx context.Context, projectID string) ([]string, error) {
			return w.projects.Service.EnabledLangs(ctx, projectID)
		},
		Hub: hub,
		// 进度与实时通道的工程身份只走服务端读口：会话里没有工程绑定，
		// 未显式指定时由工程读口判定（单工程自动选中，多工程要求显式绑定）。
		ResolveProject: func(ctx context.Context, explicit string) (string, error) {
			return w.projects.Service.ResolveProjectID(ctx, explicit)
		},
	})

	w.presentations = presentationhttp.NewPresentationModule(presentationhttp.PresentationDeps{
		Platform:     w.platform,
		Templates:    w.templates.Service,
		Entities:     w.content.Entities,
		Blocks:       w.blocks.Service,
		Publications: w.publications.Service,
		LinkPage:     w.page.LinkPage(),
		PresentationLinkDeps: presentationservice.PresentationLinkDeps{
			Sites:                w.projects.Sites,
			SiteTemplateBindings: contenttemplateservice.NewSiteTemplateBindingService(w.platform.DB),
			Page:                 w.pageSvc,
			BuildQueue:           w.builds.Service,
			MediaProbe:           w.media.Service.ProbeImageVariants,
			CheckoutCountries:    settings.Countries,
			Collections:          w.content.Collections,
			Products:             w.products.Service,
			Navigation:           w.navigation.Service,
			L10n:                 w.l10n,
			SourceTranslator:     w.l10n,
			FormNoticeSender:     w.mail.Service,
		},
		SiteMiddleware: []web.Middleware{
			a.hostScopeMiddleware(),
			userhttp.VisitorIdentityMiddleware(w.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
		SiteFormPepper: w.secret,
		Projects:       w.projects.Service,
	})
	w.presentations.Service.RegisterFormNoticeHandler()
	if err := registry.RegisterProvider(w.presentations.Service.L10nProvider()); err != nil {
		panic(err)
	}
}
