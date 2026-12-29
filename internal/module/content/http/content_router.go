package contenthttp

import (
	blockcontract "go_wp/internal/module/block/contract"
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
	"net/http"
	"time"
)

const contentSearchRateLimit = 90

type ArticleInstances interface {
	articlePublishPort
	presentationcontract.ArchiveStateReader
	presentationcontract.ArchiveInstanceEnsurer
}

// ContentDeps 是 content 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type ContentDeps struct {
	Projects       projectcontract.ProjectReader
	ModuleSettings projectcontract.ModuleSettingsPort
	Platform       *platform.Platform

	Invalidator       contentcontract.DependencyInvalidator
	Translator        l10n.SourceTranslator
	Templates         contenttemplatecontract.ContentTemplateService
	Pages             ArticlePagePort
	Blocks            blockcontract.BlockService
	Instances         ArticleInstances
	SearchEntities    contentcontract.EntitySearchSource
	PublishedEntities presentationcontract.PublishedEntityIndex

	// PublishedLocator 取实体真实发布路径，集合与相邻文章链接据此生成。
	PublishedLocator presentationcontract.PublishedEntityLocator

	// 编辑页读取投放站点，内容服务在实体事务内同步投放。
	Sites            projectcontract.SiteReader
	Targets          presentationcontract.PublishTargetService
	EditReader       l10ncontract.EditReader
	PublicMiddleware []web.Middleware
}

// ContentModule 是 content 模块的装配结果；集合源与实体源注册表由模块持有。
type ContentModule struct {
	Service *contentservice.Service

	Collections core.CollectionRegistry
	Entities    core.EntitySourceRegistry

	platform          *platform.Platform
	projects          projectcontract.ProjectReader
	templates         contenttemplatecontract.ContentTemplateService
	pages             ArticlePagePort
	instances         ArticleInstances
	searchEntities    contentcontract.EntitySearchSource
	publishedEntities presentationcontract.PublishedEntityIndex
	publishedLocator  presentationcontract.PublishedEntityLocator
	sites             projectcontract.SiteReader
	targets           presentationcontract.PublishTargetReader
	publicMiddleware  []web.Middleware

	// l10n 是编辑页的本地化读口（组合根注入，nil 时编辑页只显示主语言）。
	l10n l10ncontract.EditReader
}

// NewContentModule 构造 content 服务与两份构建期注册表。
func NewContentModule(d ContentDeps) (*ContentModule, error) {
	svc := contentservice.NewService(d.Platform.DB, d.Invalidator, d.Translator)
	svc.Link(contentservice.ContentLinkDeps{PublishedLocator: d.PublishedLocator, Projects: d.Projects, ModuleSettings: d.ModuleSettings, Targets: d.Targets, Blocks: d.Blocks})
	collections, err := contentservice.NewCollectionRegistry(svc)
	if err != nil {
		return nil, err
	}
	entities, err := contentservice.NewEntitySourceRegistry(svc)
	if err != nil {
		return nil, err
	}
	return &ContentModule{
		Service:     svc,
		Collections: collections,
		Entities:    entities,
		platform:    d.Platform, projects: d.Projects,
		templates:         d.Templates,
		pages:             d.Pages,
		instances:         d.Instances,
		searchEntities:    d.SearchEntities,
		publishedEntities: d.PublishedEntities,
		publishedLocator:  d.PublishedLocator,
		sites:             d.Sites,
		targets:           d.Targets,
		publicMiddleware:  d.PublicMiddleware,
	}, nil
}

// Link 接齐页面与搜索所需的晚接端口。
func (m *ContentModule) Link(d ContentDeps) {
	if d.Platform != nil {
		m.platform = d.Platform
	}
	if d.Translator != nil {
		m.Service.Link(contentservice.ContentLinkDeps{SourceTranslator: d.Translator})
	}
	if d.Templates != nil {
		m.templates = d.Templates
	}
	if d.Pages != nil {
		m.pages = d.Pages
	}
	if d.Blocks != nil {
		m.Service.Link(contentservice.ContentLinkDeps{Blocks: d.Blocks})
	}
	if d.Instances != nil {
		m.instances = d.Instances
	}
	if d.SearchEntities != nil {
		m.searchEntities = d.SearchEntities
	}
	if d.EditReader != nil {
		m.l10n = d.EditReader
	}
	if d.PublishedLocator != nil {
		m.publishedLocator = d.PublishedLocator
		m.Service.Link(contentservice.ContentLinkDeps{PublishedLocator: d.PublishedLocator})
	}
	if d.Targets != nil {
		m.targets = d.Targets
		m.Service.Link(contentservice.ContentLinkDeps{Targets: d.Targets})
	}
	if d.PublishedEntities != nil {
		m.publishedEntities = d.PublishedEntities
	}
	if d.Sites != nil {
		m.sites = d.Sites
	}
	if len(d.PublicMiddleware) > 0 {
		m.publicMiddleware = d.PublicMiddleware
	}
}

// Setup 是 content 模块唯一公开路由入口：API、后台页面与访客检索都在这里一次挂完。
func (m *ContentModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	registerContentAPI(p.API, m.Service, m.Collections)
	setupContentOpenAPI(p.OpenAPI, m.Service)
	registerContentPages(p.AdminPages, m.Service, m.projects, m.templates, m.pages,
		m.instances, m.l10n, m.publishedEntities, m.publishedLocator, m.sites, m.targets)
	setupContentPublicRoutes(p.Router,
		contentservice.NewPublicSearchService(m.Service, m.searchEntities, m.publishedEntities),
		m.publicMiddleware...)
}

// registerContentAPI 挂内容 API；它只由 Setup 调用。
func registerContentAPI(api *web.Router, svc *contentservice.Service,
	collections core.CollectionSchemaProvider) {
	if api == nil {
		return
	}
	handle := NewHandle(svc, collections)

	g := api.Group("/content").Scene("content").JSON()
	g.POST("/create", handle.Create).OnSuccess(contentenums.MsgCreateSuccess)
	g.POST("/update", handle.Update).OnSuccess(contentenums.MsgUpdateSuccess)
	g.GET("/get", handle.Get).OnSuccess(contentenums.MsgDetailSuccess)
	g.GET("/list", handle.List).OnSuccess(contentenums.MsgListSuccess)
	g.GET("/collections", handle.Collections).OnSuccess(contentenums.MsgCollectionsSuccess)
	g.POST("/delete", handle.Delete).OnSuccess(contentenums.MsgDeleteSuccess)
}

func setupContentOpenAPI(api *web.Router, svc contentOpenAPIStore) {
	if api == nil || svc == nil {
		return
	}
	h := &contentOpenAPIHandle{svc: svc}
	ag := api.Group("/articles")
	ag.GET("", h.ListArticles).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/list", Method: "GET"}}, Summary: "按工程与条件列出文章或内容实体", Query: contentdto.ListReq{}, Resp: []contentdto.ContentResp{}})
	ag.GET("/{id}", h.GetArticle).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/get", Method: "GET"}}, Summary: "读取单篇文章详情", Query: contentdto.OpenAPIProjectQuery{}, Resp: contentdto.ContentResp{}})
	ag.POST("", h.CreateArticle).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/create", Method: "POST"}}, Summary: "创建文章或内容实体", Req: contentdto.OpenAPIArticleCreateReq{}, Resp: contentdto.ContentResp{}, SupportsDryRun: true, RequiresIdem: true})
	ag.PATCH("/{id}", h.UpdateArticle).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/update", Method: "POST"}}, Summary: "局部更新文章或内容字段", Req: contentdto.OpenAPIArticlePatchReq{}, Resp: contentdto.ContentResp{}, SupportsDryRun: true, RequiresIdem: true})
	ag.DELETE("/{id}", h.DeleteArticle).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/delete", Method: "POST"}}, Summary: "删除文章或内容实体（支持 ?dryRun=true）", Query: contentdto.OpenAPIProjectQuery{}, SupportsDryRun: true, RequiresIdem: true})
	api.GET("/article-categories", h.ListArticleCategories).OpenAPI(web.APIMeta{Domain: "content", ActingAs: []web.APITarget{{Path: "/api/content/list", Method: "GET"}}, Summary: "列出工程全部文章分类", Query: contentdto.OpenAPIProjectQuery{}, Resp: []contentdto.ContentResp{}})
}

// registerContentPages 挂后台页面组；跨模块端口与本地化读口都是入参，只由 Setup 调用。
func registerContentPages(pages *web.Router, contents *contentservice.Service,
	projects ArticleProjectPort, templates contenttemplatecontract.ContentTemplateService,
	pageSvc ArticlePagePort,
	instances ArticleInstances,
	l10nEditor l10ncontract.EditReader,
	publishedEntities presentationcontract.PublishedEntityIndex,
	linkLocator presentationcontract.PublishedEntityLocator,
	sites projectcontract.SiteReader,
	targets presentationcontract.PublishTargetReader) {
	if pages == nil {
		return
	}

	articlePages := NewHandle(contents, nil, ArticlePagePorts{
		Projects: projects, Templates: templates, PublishInstances: instances,
		Pages: pageSvc, LinkLocator: linkLocator, L10n: l10nEditor,
		PublishedEntities: publishedEntities,
		Sites:             sites, Targets: targets,
	})

	pages = pages.Scene(articleErrScene)
	pages.GET("/articles",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticlesPage).Name("admin.content.index")
	pages.Scene("article_export").Stream().GET("/articles/export",
		web.NoStore,
		mw.PageAuthz("/api/content/export"),
		articlePages.ArticlesExport).Name("admin.content.export")

	previews := pages.Group("", web.NoStore)
	mw.GuardFragment(previews.GET("/articles/changes", articlePages.ArticleHistory).Fragment().Name("admin.content.history"), "/api/content/list")
	previews.Fragment().GET("/articles/stale/drawer", mw.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleStaleDrawer).Name("admin.content.staleDrawer")

	pages.GET("/articles/new",
		mw.CasbinMiddlewareForPathAs("/api/content/create", http.MethodPost),
		articlePages.ArticleNewPage).Name("admin.content.new")

	pages.GET("/articles/edit",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleEditPage).Name("admin.content.edit")

	pages.GET("/articles/detail",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleDetailPage).Name("admin.content.detail")

	pages.Fragment().POST("/articles/create", mw.CasbinMiddlewareForPath("/api/content/create"), articlePages.ArticleCreate).Name("admin.content.create")

	pages.SuccessFragment().POST("/articles/update", mw.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticleUpdate).OnSuccess(contentenums.OkSaved, "已保存。").Name("admin.content.update")

	pages.SuccessFragment().POST("/articles/delete", mw.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticleDelete).OnSuccess(contentenums.OkDeleted, "文章已删除。").Name("admin.content.delete")

	pages.POST("/articles/bulk-delete", mw.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticlesBulkDelete).Name("admin.content.bulkDelete")
	pages.SuccessFragment().POST("/articles/bulk-category", mw.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticlesBulkCategory).OnSuccess(contentenums.OkSaved, "已保存。").Name("admin.content.bulkCategory")
	pages.SuccessFragment().POST("/articles/bulk-publish", mw.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticlesBulkPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。").Name("admin.content.bulkPublish")
	pages.SuccessFragment().POST("/articles/bulk-unpublish", mw.CasbinMiddlewareForPath("/api/presentation/delete"), articlePages.ArticlesBulkUnpublish).OnSuccess(contentenums.PublishOkUnpublished, "已转为草稿并下线。").Name("admin.content.bulkUnpublish")

	// 文章分类管理（CRUD + 默认归档发布 + 可视化落地页接管 + 重置为默认归档）。
	pages.GET("/article-categories", mw.PageAuthz("/api/content/list"), articlePages.ArticleCategoriesPage).Name("admin.content.categories")
	pages.GET("/article-categories/detail", mw.PageAuthzAs("/api/content/update", http.MethodPost), articlePages.ArticleCategoryEditPage).Name("admin.content.categoryDetail")
	previews.Stream().GET("/article-categories/preview", mw.PageAuthz("/api/content/list"), articlePages.ArticleCategoryPreview).Name("admin.content.categoryPreview")
	pages.GET("/article-categories/new", mw.CasbinMiddlewareForPathAs("/api/content/create", http.MethodPost), articlePages.ArticleCategoryNewDrawer).Fragment().Name("admin.content.categoryNew")
	pages.GET("/article-categories/form", mw.CasbinMiddlewareForPathAs("/api/content/update", http.MethodPost), articlePages.ArticleCategoryEditDrawer).Fragment().Name("admin.content.categoryEdit")
	pages.Fragment().POST("/article-categories/create", mw.CasbinMiddlewareForPath("/api/content/create"), articlePages.ArticleCategoryCreate).Name("admin.content.categoryCreate")
	pages.SuccessFragment().POST("/article-categories/update", mw.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticleCategoryUpdate).OnSuccess(contentenums.OkSaved, "已保存。").Name("admin.content.categoryUpdate")
	pages.SuccessFragment().POST("/article-categories/delete", mw.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticleCategoryDelete).OnSuccess(contentenums.OkDeleted, "已删除。").Name("admin.content.categoryDelete")
	pages.SuccessFragment().POST("/article-categories/bulk-delete", mw.CasbinMiddlewareForPath("/api/content/delete"), articlePages.ArticleCategoriesBulkDelete).OnSuccess(contentenums.OkDeleted, "已删除。").Name("admin.content.categoryBulkDelete")
	pages.SuccessFragment().POST("/article-categories/publish", mw.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticleCategoryPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。").Name("admin.content.categoryPublish")
	pages.Fragment().POST("/article-categories/visual", mw.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticleCategoryVisualOpen).Name("admin.content.categoryVisual")
	pages.SuccessFragment().POST("/article-categories/apply-template", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleCategoryApplyTemplate).OnSuccess(contentenums.OkSaved, "已切换落地页模板。").Name("admin.content.categoryApplyTemplate")
	pages.SuccessFragment().POST("/article-categories/reset-archive", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleCategoryResetArchive).OnSuccess(contentenums.OkSaved, "已恢复默认归档筛选。").Name("admin.content.categoryReset")

	// 文章设置：文章类云模板的前端绑定入口（详情/列表各一个角色）。
	pages.Scene(articleSettingsErrScene).GET("/articles/settings",
		mw.PageAuthz("/api/content/list"),
		articlePages.ArticleSettingsPage).Name("admin.content.settings")

	pages.Scene(articleSettingsErrScene).POST("/articles/settings/bind",
		mw.CasbinMiddlewareForPath("/api/content/update"),
		articlePages.ArticleSettingsTemplateBind).Name("admin.content.settingsSave")

	pages.Scene(articleSettingsErrScene).POST("/articles/settings/save",
		mw.CasbinMiddlewareForPath("/api/content/update"),
		articlePages.ArticleSettingsSave).Name("admin.content.settingsGeneralSave")

	pages.POST("/articles/score",
		mw.CasbinMiddlewareForPathAs("/api/content/list", http.MethodGet),
		articlePages.ArticleScorePanel).Fragment().Name("admin.content.score")

	previews.Fragment().GET("/articles/seo/drawer", mw.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticleSeoDrawer).Name("admin.content.seoDrawer")

	previews.Stream().GET("/articles/preview-frame", mw.CasbinMiddlewareForPath("/api/content/list"),
		articlePages.ArticlePreviewFrame).Name("admin.content.previewFrame")

	pages.JSON().POST("/articles/link-suggestions",
		mw.CasbinMiddlewareForPathAs("/api/content/list", http.MethodGet),
		articlePages.ArticleLinkSuggestions).Name("admin.content.linkSuggestions")

	// 转换预览只读取保存的文章；使用已登记的 GET 读策略，创建页面仍单独检查写权限。
	pages.POST("/articles/import-preview",
		mw.CasbinMiddlewareForPathAs("/api/content/list", http.MethodGet),
		articlePages.ArticleImportPreview).Fragment().Name("admin.content.importPreview")

	pages.Fragment().POST("/articles/import-page", mw.CasbinMiddlewareForPath("/api/page/create"), articlePages.ArticleImportCreate).Name("admin.content.importPage")

	// 文章正文双模式：一键将富文本等比转为可视化区块进入工作台，以及在富文本与可视化模式间切换。
	pages.Fragment().POST("/articles/visual-body",
		mw.CasbinMiddlewareForPath("/api/block/create"),
		mw.CasbinMiddlewareForPath("/api/content/update"),
		articlePages.ArticleVisualBodyOpen).Name("admin.content.visualBody")
	pages.SuccessFragment().POST("/articles/body-mode", mw.CasbinMiddlewareForPath("/api/content/update"), articlePages.ArticleBodyModeSwitch).OnSuccess(contentenums.OkSaved, "已保存。").Name("admin.content.bodyMode")

	pages.SuccessFragment().POST("/articles/publish", mw.CasbinMiddlewareForPath("/api/presentation/create"), articlePages.ArticlePublish).OnSuccess(contentenums.PublishOkPublished, "已发布。").Name("admin.content.publish")

	pages.SuccessFragment().POST("/articles/rebuild", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleRebuild).OnSuccess(contentenums.PublishOkRebuilt, "已重新发布。").Name("admin.content.rebuild")

	pages.SuccessFragment().POST("/articles/url", mw.CasbinMiddlewareForPath("/api/presentation/update-url"), articlePages.ArticleUpdateURL).OnSuccess(contentenums.PublishOkURLUpdated, "已改 URL。").Name("admin.content.url")

	// 切换详情模板与切回跟随默认模板共用：templateId 空 = 跟随绑定默认。
	pages.SuccessFragment().POST("/articles/switch-template", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), articlePages.ArticleSwitchTemplate).OnSuccess(contentenums.PublishOkSwitched, "已切换详情模板并重新发布。").Name("admin.content.switchTemplate")
}

// setupContentPublicRoutes 挂访客检索入口；只由 Setup 调用。
func setupContentPublicRoutes(engine *web.Router, reader *contentservice.PublicSearchService, publicMW ...web.Middleware) {
	if engine == nil || reader == nil {
		return
	}
	handlers := make([]any, 0, len(publicMW)+2)
	handlers = append(handlers, utils.AnySlice(publicMW)...)
	handlers = append(handlers,
		mw.RequestRateLimitMiddleware(contentSearchRateLimit, time.Minute),
		NewContentPublicHandle(reader.PublicSearch).Search)
	engine.Scene("content").JSON().GET("/api/site/search", handlers...)
}

// CommentEntityType 声明内容模块可挂载评论的实体类型，由组合根登记给 comment 模块（AGENTS.md 不变量 9）。
func CommentEntityType() commentcontract.EntityType {
	return commentcontract.EntityType{
		Type:  contentcontract.EntityTypeArticle,
		Label: commentcontract.LabelPair{Key: contentenums.ListHeading, Fallback: "文章"},
	}
}
