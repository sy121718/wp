package routers

import (
	"context"
	"fmt"

	"go_wp/internal/builder/publish"
	blockservice "go_wp/internal/module/block/service"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/http"
	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nhttp "go_wp/internal/module/l10n/http"
	l10nservice "go_wp/internal/module/l10n/service"
	navigationservice "go_wp/internal/module/navigation/service"
	pagehttp "go_wp/internal/module/page/http"
	pageservice "go_wp/internal/module/page/service"
	presentationhttp "go_wp/internal/module/presentation/http"
	presentationservice "go_wp/internal/module/presentation/service"
	producthttp "go_wp/internal/module/product/http"
	publicationservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/pkg/realtime"
)

func (w *moduleWiring) provideContent() contenthttp.ContentDeps {
	return contenthttp.ContentDeps{Invalidator: w.a.fanout}
}

func (w *moduleWiring) provideContenttemplate() contenttemplatehttp.ContentTemplateDeps {
	return contenttemplatehttp.ContentTemplateDeps{Entities: w.content.Entities}
}

// initTranslation 在工程服务就绪后建立共享翻译资源，实体槽位随页面和展示服务就绪后登记。
func (w *moduleWiring) initTranslation() error {
	// 实时广播中心：AI 预译进度的 worker 写点推送与在线客服/后台进度条共用同一个 Hub。
	// 工程命名空间由 realtime.Scope.ProjectID 承担，不按模块各建一个 Hub。
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		return fmt.Errorf("初始化 l10n 实时广播中心: %w", err)
	}
	w.hub = hub
	registry := l10n.NewRegistry()
	// slug 槽位的归一化与保留前缀校验依赖工程的语言清单与 URL 方案：
	// 由组合根注入读口，l10n 服务不反向依赖 project 模块（不变量 9）。
	directory := l10nservice.NewDirectory()
	w.l10n = l10nservice.New(l10nservice.Deps{
		DB: w.platform.DB, Registry: registry, Invalidator: w.a.fanout, Directory: directory, Progress: hub,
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
		ProjectIDs: w.projects.Service.ListProjectIDs,
	})
	return nil
}

func (w *moduleWiring) providePage() pagehttp.PageDeps {
	return pagehttp.PageDeps{
		Collections: w.content.Collections,
		PageLinkDeps: pageservice.PageLinkDeps{
			Sites:             w.projects.Sites,
			Blueprints:        w.blueprints.Service,
			BuildQueue:        w.builds.Service,
			Products:          w.products.Service,
			Entities:          w.content.Entities,
			StructureTemplate: w.templates.Service,
			TemplateExistence: w.templates.Service,
			DesignDrafts:      w.templates.Service,
			ActionInvalidator: w.a.fanout,
			CheckoutCountries: w.sysconfig.Service.Countries,
			L10n:              w.l10n,
		},
	}
}

func (w *moduleWiring) readyPage() error {
	registry, directory := w.l10n.Registry(), w.l10n.Directory()
	w.pageSvc = w.page.Service
	w.publications.Service.Link(publicationservice.PublicationLinkDeps{PagePathKinds: w.pageSvc})

	// 实体槽位 Provider：由组合根显式注册，引擎与 pkg 不认识业务模块（不变量 9）。
	if err := registry.RegisterProvider(w.pageSvc.L10nProvider()); err != nil {
		return fmt.Errorf("注册 page 模块本地化槽位: %w", err)
	}
	if err := registry.RegisterProvider(w.blocks.Service.L10nProvider()); err != nil {
		return fmt.Errorf("注册 block 模块本地化槽位: %w", err)
	}
	if err := registry.RegisterProvider(w.products.Service.L10nProvider()); err != nil {
		return fmt.Errorf("注册 product 模块本地化槽位: %w", err)
	}
	if err := registry.RegisterProvider(w.products.Service.CategoryL10nProvider()); err != nil {
		return fmt.Errorf("注册 product 模块分类本地化槽位: %w", err)
	}
	if err := registry.RegisterProvider(w.navigation.Service.L10nProvider()); err != nil {
		return fmt.Errorf("注册 navigation 模块本地化槽位: %w", err)
	}
	if err := registry.RegisterProvider(w.content.Service.L10nProvider()); err != nil {
		return fmt.Errorf("注册 content 模块本地化槽位: %w", err)
	}

	// 实体目录：翻译中心要能列出「从没翻译过」的实体，所以由拥有实体的模块给事实。
	if err := directory.Register(l10n.EntityPage, w.pageSvc.L10nDirectory()); err != nil {
		return fmt.Errorf("注册 page 模块本地化目录: %w", err)
	}
	if err := directory.Register(l10n.EntityBlock, w.blocks.Service.L10nDirectory()); err != nil {
		return fmt.Errorf("注册 block 模块本地化目录: %w", err)
	}
	if err := directory.Register(l10n.EntityProduct, w.products.Service.L10nDirectory()); err != nil {
		return fmt.Errorf("注册 product 模块本地化目录: %w", err)
	}
	if err := directory.Register(l10n.EntityCategory, w.products.Service.L10nCategoryDirectory()); err != nil {
		return fmt.Errorf("注册 product 模块分类本地化目录: %w", err)
	}
	if err := directory.Register(l10n.EntityArticle, w.content.Service.L10nDirectory()); err != nil {
		return fmt.Errorf("注册 content 模块本地化目录: %w", err)
	}
	if err := directory.Register(l10n.EntityNavigation, w.navigation.Service.L10nDirectory()); err != nil {
		return fmt.Errorf("注册 navigation 模块本地化目录: %w", err)
	}

	// 构建期内容译文读口：数据源/页面/展示渲染都从这里取已审译文，
	// 在各模块就绪并登记槽位后一并接入。
	w.content.Link(contenthttp.ContentDeps{Translator: w.l10n})
	w.products.Link(producthttp.ProductDeps{Translator: w.l10n, L10nEnqueuer: w.l10n})
	w.pageSvc.Link(pageservice.PageLinkDeps{SourceTranslator: w.l10n})
	w.content.Service.Link(contentservice.ContentLinkDeps{L10nEnqueuer: w.l10n})
	w.navigation.Service.Link(navigationservice.NavigationLinkDeps{L10nEnqueuer: w.l10n})
	w.blocks.Service.Link(blockservice.BlockLinkDeps{L10nEnqueuer: w.l10n})
	return nil
}

func (w *moduleWiring) provideL10n() l10nhttp.Deps {
	return l10nhttp.Deps{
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
		EnabledLangs: w.projects.Service.EnabledLangs,
		// 进度与实时通道的工程身份只走服务端读口：会话里没有工程绑定，
		// 未显式指定时由工程读口判定（单工程自动选中，多工程要求显式绑定）。
		ResolveProject: w.projects.Service.ResolveProjectID,
	}
}

func (w *moduleWiring) providePresentation() presentationhttp.PresentationDeps {
	return presentationhttp.PresentationDeps{
		Entities: w.content.Entities,
		LinkPage: w.page.LinkPage(),
		PresentationLinkDeps: presentationservice.PresentationLinkDeps{
			Sites:                w.projects.Sites,
			SiteTemplateBindings: w.templates.SiteBindings,
			Page:                 w.pageSvc,
			BuildQueue:           w.builds.Service,
			MediaProbe:           w.media.Service.ProbeImageVariants,
			MediaBatchProbe:      w.media.Service.ProbeImageVariantsBatch,
			CheckoutCountries:    w.sysconfig.Service.Countries,
			Collections:          w.content.Collections,
			Products:             w.products.Service,
			Navigation:           w.navigation.Service,
			L10n:                 w.l10n,
			SourceTranslator:     w.l10n,
			FormNoticeSender:     w.mail.Service,
		},
	}
}

func (w *moduleWiring) readyPresentation() error {
	w.presentations.Service.RegisterFormNoticeHandler()
	if err := w.l10n.Registry().RegisterProvider(w.presentations.Service.L10nProvider()); err != nil {
		return fmt.Errorf("注册 presentation 模块本地化槽位: %w", err)
	}
	return nil
}
