package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	blockenums "go_wp/internal/module/block/enums"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pageenums "go_wp/internal/module/page/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/bulkids"
	"go_wp/pkg/web/reqparams"
	"go_wp/pkg/web/safepath"
)

const (
	ArticlesPageTemplate   = "admin/content/articles.html"
	ArticleNewPageTemplate = "admin/content/article_new.html"

	ArticleEditPageTemplate = "admin/content/article_edit.html"

	// ArticleDetailPageTemplate 是文章详情（只读 + 发布 / 预览 / 复制）整页模板。
	ArticleDetailPageTemplate = "admin/content/article_detail.html"

	ArticleCreatedTemplate = "admin/content/components/article_created.html"

	ArticleStaleDrawerTemplate = "admin/partials/stale_pages_drawer.html"
)

const (
	articleEntityType = "article"

	articleListPageSize = 20

	articlePageTitle = "MsgArticlesTtl"
	articleEditTitle = "MsgArtsEditTtl"
	articleNewTitle  = "新建文章"

	articleEmptyField = "—"

	articleBlogPathPrefix = "/blog/"
)

const (
	articleCreatedText = contentenums.OkCreated
	articleSavedText   = contentenums.OkSaved
	articleDeletedText = contentenums.OkDeleted
)

type articleMsg = facing.Msg

var articleFallbacks = map[string]string{

	articleCreatedText:      "文章已创建。写完正文后记得保存。",
	articleSavedText:        "已保存。引用这篇文章的页面与已发布的详情页已标记待重建。",
	articleDeletedText:      "文章已删除。",
	articleMissingIDText:    "缺少文章标识，请回到列表页重试。",
	articleMissingTitleText: "请先填写文章标题。",
	articleMissingSlugText:  "请先填写文章路径（slug）。",

	articleImportEmptyBodyText: "这篇文章的正文是空的，没有可导入的内容。先写点东西再导入。",
	articleImportNoProjectText: "请先选择目标站点工程。",
	articleImportNoPathText:    "请填写新页面的访问路径。",
	articleImportNoPageText:    "导入需要页面能力（未装配），请联系管理员。",
	articleImportDepsText:      "页面能力未装配（装配缺陷），本页只显示文章内容。",
}

const (
	articleMissingIDText    = contentenums.ErrMissingID
	articleMissingTitleText = contentenums.ErrMissingTitle
	articleMissingSlugText  = contentenums.ErrMissingSlug
)

func articleFacingMsgOf(key string) articleMsg {
	return articleMsg{Key: key, Fallback: articleFallbacks[key]}
}

var (
	articleCreatedMsg = articleFacingMsgOf(articleCreatedText)
	articleSavedMsg   = articleFacingMsgOf(articleSavedText)
	articleDeletedMsg = articleFacingMsgOf(articleDeletedText)

	articleMissingIDMsg = articleFacingMsgOf(articleMissingIDText)

	articleMissingTitleMsg = articleFacingMsgOf(articleMissingTitleText)
	articleMissingSlugMsg  = articleFacingMsgOf(articleMissingSlugText)
)

type articlePublishPort interface {
	GetByEntity(ctx context.Context, req *presentationdto.GetByEntityReq) (res *presentationdto.InstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationdto.CreateInstanceReq) (res *presentationdto.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationdto.RebuildReq) (res *presentationdto.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationdto.UpdateURLReq) (res *presentationdto.InstanceResp, err error)

	PreviewInstance(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)

	// ReapplyPreset 按指定模板（空串则按绑定默认）重新发布，切换模板与切回跟随模板共用。
	ReapplyPreset(ctx context.Context, req *presentationdto.ReapplyPresetReq) (res *presentationdto.InstanceResp, err error)
}

// ArticlePagePort 是文章后台页面所需的最小页面端口。
type ArticlePagePort interface {
	Create(ctx context.Context, req *pagecontract.CreateReq) (res *pagecontract.PageResp, err error)
	ListArticleCopies(ctx context.Context, req *pagecontract.ArticleCopyListReq) (res []pagecontract.ArticleCopyResp, err error)
	ListStalePages(ctx context.Context, req *pagecontract.StalePageListReq) (res *pagecontract.StalePageListResp, err error)
}

// ArticleProjectPort 是文章后台页面所需的最小工程端口（选择器 + 详情页路径解析）。
// ArticleProjectPort 是文章页与发布路径派生共用的工程读口，直接复用契约里的 ProjectReader。
type ArticleProjectPort = projectcontract.ProjectReader

type articlePageHandle struct {
	contents  contentcontract.ContentService
	projects  ArticleProjectPort
	templates contenttemplatecontract.ContentTemplateService

	instances articlePublishPort

	pages ArticlePagePort

	linkLocator presentationcontract.PublishedEntityLocator

	// l10n 是编辑页的语种与槽位读口（组合根注入）。
	l10n l10ncontract.EditReader
}

// NewArticlePageHandle 构造文章页 Handle。
//
// 内链建议要「已发布路径」，发布实例端口实现了 PublishedEntityLocator 就顺手取过来，
// 没实现则只给建议不给路径 —— 不再由装配处事后补注入。
func NewArticlePageHandle(contents contentcontract.ContentService, projects ArticleProjectPort,
	templates contenttemplatecontract.ContentTemplateService, instances articlePublishPort,
	pages ArticlePagePort) *articlePageHandle {
	h := &articlePageHandle{
		contents: contents, projects: projects, templates: templates,
		instances: instances, pages: pages,
	}
	if loc, ok := instances.(presentationcontract.PublishedEntityLocator); ok {
		h.linkLocator = loc
	}
	return h
}

func (h *articlePageHandle) ArticlesPage(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleListQuery](c)
	if err != nil {
		q = &contentdto.ArticleListQuery{}
	}
	pageview.RenderPage(c, ArticlesPageTemplate, h.articleListPage(c, q))
}

// articleListPage 组装文章列表页的全部业务事实：工程作用域、筛选、分页与失效提示。
// 控制器只保留「绑定 → 调业务 → 选模板」三步。
func (h *articlePageHandle) articleListPage(c *web.Ctx, q *contentdto.ArticleListQuery) *contentdto.ArticleListPageResp {
	ctx := c.Request().Context()
	pageErr := articleMsg{}
	q.Normalize()
	page, limit := q.Page, q.Limit
	keyword := q.Keyword
	projects := articleProjectOptions(ctx, h)
	projectID := articleProjectOrDefault(q.ProjectID, projects)
	var (
		list  []*contentdto.ContentResp
		total int64
	)
	res, err := h.contents.ListPage(ctx, &contentdto.ListPageReq{
		ProjectID:  projectID,
		EntityType: articleEntityType,
		Keyword:    keyword,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		pageErr = firstNonEmptyMsg(pageErr, articleFacingErrMsg(c, err))
	} else if res != nil {
		list = res.Items
		total = res.Total
		page = res.Page
		limit = res.Limit
	}
	data := articleListPageData(list, articlesPublished(ctx, h, list), pageErr, projectID, projects)
	data.Keyword = keyword
	data.Limit = limit
	data.ProjectID = projectID
	data.Projects = projects
	data.ClearFilterURL = reqparams.FilterBaseURL("/admin/articles", map[string]string{
		"limit": strconv.Itoa(limit), "projectId": projectID,
	})
	// 筛选串不含问号：模板里写 ?{{...}}，端点路径本身保持静态 ——
	// 写端点的字段契约按 METHOD+PATH 对账，动态 action 等于没有契约。
	filter := url.Values{"keyword": {keyword}, "limit": {strconv.Itoa(limit)}}
	if projectID != "" {
		filter.Set("projectId", projectID)
	}
	data.FilterQuery = filter.Encode()
	if err == nil {
		data.Total = int(total)
	}
	data.Pagination = pagination.Page{Total: total, Page: page, Limit: limit,
		Base: reqparams.FilterBaseURL("/admin/articles", map[string]string{"keyword": keyword, "projectId": projectID})}
	data.StaleImpact = articleStaleImpact(ctx, h)
	return data
}

func (h *articlePageHandle) ArticleEditPage(c *web.Ctx) {
	ctx := c.Request().Context()
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	id := q.ID

	pageErr := articleMsg{}

	var item *contentdto.ContentResp
	if id != "" {
		got, err := h.contents.Get(ctx, &contentdto.GetReq{ProjectID: q.ProjectID, ID: id})
		if err != nil {
			pageErr = articleFacingErrMsg(c, err)
		} else {
			item = got
		}
	}
	pageview.RenderPage(c, ArticleEditPageTemplate, articleEditPageData(ctx, h, item, id, pageErr, requestScoreLang(c), q.ProjectID, h.editFactsOf(ctx, q.ProjectID, id, q.Lang)))
}

// ArticleDetailPage 渲染文章只读详情：发布 / 改 URL / 详情预览 / 复制为独立页面都在这里。
func (h *articlePageHandle) ArticleDetailPage(c *web.Ctx) {
	ctx := c.Request().Context()
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	id := q.ID
	if id == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}

	pageErr := articleMsg{}
	var item *contentdto.ContentResp
	got, gerr := h.contents.Get(ctx, &contentdto.GetReq{ProjectID: q.ProjectID, ID: id})
	if gerr != nil {
		pageErr = articleFacingErrMsg(c, gerr)
	} else {
		item = got
	}
	pageview.RenderPage(c, ArticleDetailPageTemplate, articleDetailPageData(ctx, h, item, id, pageErr, q.ProjectID))
}

func (h *articlePageHandle) ArticleCreate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	if form.Title == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(articleMissingTitleText))
		return
	}
	if form.Slug == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(articleMissingSlugText))
		return
	}
	res, err := h.contents.Create(c.Request().Context(), &contentdto.CreateReq{
		ProjectID: form.ProjectID, EntityType: articleEntityType, Slug: form.Slug, Data: form.Data(),
	})
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	// 成功交业务视图：结论与「打开编辑器」的真实链接都由 Jet 生成，
	// 发起表单按 data-write-nav 声明的节点导航（与商品新建同一契约）。
	pageview.RenderFragment(c, ArticleCreatedTemplate, contentdto.ArticleCreatedView{ID: res.ID})
}

func (h *articlePageHandle) ArticleUpdate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	if form.ID == "" {
		pageview.FailMessage(c, articleErrScene, articleMissingIDMsg.Key, articleMissingIDMsg.Fallback)
		return
	}
	if form.Title == "" {
		pageview.FailMessage(c, articleErrScene, articleMissingTitleMsg.Key, articleMissingTitleMsg.Fallback)
		return
	}
	if _, err := h.contents.Update(c.Request().Context(), &contentdto.UpdateReq{
		ProjectID: form.ProjectID, ID: form.ID, Data: form.Data(),
	}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	// 编辑是普通表单写：成功交共享成功出口（单根状态节点），失败进入发起宿主的错误区。
	// 不再回 JSON —— 同一页面里的新建已是 HTML 结论，更新没有理由是另一种协议。
	pageview.SuccessMessage(c, articleSavedMsg.Key, articleSavedMsg.Fallback, articleSavedMsg.Args...)
}

func (h *articlePageHandle) ArticleDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleDeleteReq](c)
	if err != nil {
		articleListJump(c, false, articleMissingIDMsg)
		return
	}
	if req.ID == "" {
		articleListJump(c, false, articleMissingIDMsg)
		return
	}
	if err := h.contents.Delete(c.Request().Context(), &contentdto.DeleteReq{ProjectID: req.ProjectID, ID: req.ID}); err != nil {
		articleListJump(c, false, articleFacingErrMsg(c, err))
		return
	}
	articleListJump(c, true, articleDeletedMsg)
}

func (h *articlePageHandle) ArticlesBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	// 原始 ids 原样交给 service：去重、上限与整批拒绝都归它。
	if err := h.contents.BulkDeleteArticles(c.Request().Context(), req.ProjectID, req.IDs); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.Success(c)
}

var articleBulkResultTemplates = []articleMsg{
	{Key: contentenums.BulkArticleNoneSelected, Fallback: "没有选中任何文章，列表未改动。"},
	{Key: contentenums.BulkArticleAllDeleted, Fallback: "已删除 %s 篇文章。"},
	{Key: contentenums.BulkArticleAllSkipped, Fallback: "%s 篇文章都未能删除，列表未改动。"},
	{Key: contentenums.BulkArticlePartial, Fallback: "已删除 %s 篇，%s 篇未能删除（可能已被删除）。"},
}

func articleBulkDeleteResult(deleted, skipped int) articleMsg {
	switch {
	case deleted == 0 && skipped == 0:
		return articleBulkResultTemplates[0]
	case skipped == 0:
		return articleBulkResultTemplates[1].WithArgs(strconv.Itoa(deleted))
	case deleted == 0:
		return articleBulkResultTemplates[2].WithArgs(strconv.Itoa(skipped))
	default:
		return articleBulkResultTemplates[3].WithArgs(strconv.Itoa(deleted), strconv.Itoa(skipped))
	}
}

func (h *articlePageHandle) ArticleNewPage(c *web.Ctx) {
	pageview.RenderPage(c, ArticleNewPageTemplate, &contentdto.ArticleNewPageResp{
		Title: articleNewTitle,

		Form: &contentdto.ArticleFormResp{},
	})
}

func articleListPageData(list []*contentdto.ContentResp, published map[string]string, pageErr articleMsg,
	projectID string, projects []contentdto.OptionResp) *contentdto.ArticleListPageResp {
	rows := make([]contentdto.ArticleListRowResp, 0, len(list))
	for _, it := range list {
		rows = append(rows, articleListRow(it, published[it.ID], projectID))
	}
	return &contentdto.ArticleListPageResp{
		Title:          articlePageTitle,
		Rows:           rows,
		Total:          len(rows),
		Empty:          len(rows) == 0,
		Err:            pageErr,
		BlogBase:       articleBlogPathPrefix,
		Keyword:        "",
		ClearFilterURL: "/admin/articles",
		Limit:          articleListPageSize,

		FilterQuery: "",

		ProjectID: projectID,
		Projects:  projects,
	}
}

func articleListRow(it *contentdto.ContentResp, urlPath, projectID string) contentdto.ArticleListRowResp {
	published := strings.TrimSpace(urlPath) != ""
	stateKey, stateFallback := articleStateLabel(published)
	return contentdto.ArticleListRowResp{
		ID:        it.ID,
		ProjectID: projectID,
		Title:     articleTextOrEmpty(articleStr(it.Data, "title")),
		Slug:      articleTextOrEmpty(it.Slug),
		Excerpt:   articleTextOrEmpty(articleStr(it.Data, "excerpt")),
		Revision:  it.Revision,
		UpdatedAt: it.UpdatedAt,
		Published: published,
		URLPath:   urlPath,
		PublicURL: urlPath,
		EditURL:   articleEditURL(it.ID, projectID),

		StateKey:      stateKey,
		StateFallback: stateFallback,
	}
}

// editFactsOf 取该文章在当前语种下的本地化槽位事实；未装配或读取失败时给空事实。
func (h *articlePageHandle) editFactsOf(ctx context.Context, projectID, id, lang string) l10ncontract.EditFacts {
	if h.l10n == nil || id == "" {
		return l10ncontract.EditFacts{}
	}
	facts, err := h.l10n.EditFacts(ctx, projectID, l10n.EntityArticle, id, lang)
	if err != nil {
		return l10ncontract.EditFacts{}
	}
	return facts
}

func articleStateLabel(published bool) (key, fallback string) {
	if published {
		return contentenums.StatePublished, "已发布"
	}
	return contentenums.StateUnpublished, "未发布"
}

func articleEditPageData(ctx context.Context, h *articlePageHandle, item *contentdto.ContentResp,
	id string, pageErr articleMsg, lang, projectID string, l10nFacts l10ncontract.EditFacts) *contentdto.ArticleEditPageResp {
	data := map[string]any{}
	if item != nil {
		data = item.Data
	}
	form := contentdto.ArticleEditFormResp{
		ProjectID:        projectID,
		ID:               id,
		Slug:             articleSlugOf(item),
		Title:            articleStr(data, "title"),
		Category:         articleStr(data, "category"),
		Body:             articleStr(data, "body"),
		Excerpt:          articleStr(data, "excerpt"),
		FeaturedImage:    articleStr(data, "featuredImage"),
		FeaturedImageAlt: articleStr(data, "featuredImageAlt"),
		Revision:         articleRevisionOf(item),
		UpdatedAt:        articleUpdatedAtOf(item),
	}
	out := &contentdto.ArticleEditPageResp{
		Title:           articleEditTitle,
		IsNew:           item == nil && id == "",
		Form:            form,
		Err:             pageErr,
		ListURL:         "/admin/articles",
		TemplateEditURL: "",

		Score: articleScoreViewOf(data, articlePreviewURL(articleSlugOf(item)), lang),

		L10n: l10nFacts,
	}
	projects := articleProjectOptions(ctx, h)
	out.ArticleImportBlockResp = articleImportBlockView(h, item, id, projects)
	out.ArticleCopyListBlockResp = articleCopyListView(ctx, h, id, projects)
	return out
}

// articleDetailPageData 组装文章详情页：只读事实、发布状态与预览。
func articleDetailPageData(ctx context.Context, h *articlePageHandle, item *contentdto.ContentResp,
	id string, pageErr articleMsg, projectID string) *contentdto.ArticleDetailPageResp {
	data := map[string]any{}
	if item != nil {
		data = item.Data
	}
	out := &contentdto.ArticleDetailPageResp{
		Title: articleEditTitle, Form: contentdto.ArticleEditFormResp{
			ProjectID:        projectID,
			ID:               id,
			Slug:             articleSlugOf(item),
			Title:            articleStr(data, "title"),
			Category:         articleStr(data, "category"),
			Body:             articleStr(data, "body"),
			Excerpt:          articleStr(data, "excerpt"),
			FeaturedImage:    articleStr(data, "featuredImage"),
			FeaturedImageAlt: articleStr(data, "featuredImageAlt"),
			Revision:         articleRevisionOf(item),
			UpdatedAt:        articleUpdatedAtOf(item),
		},
		Err:     pageErr,
		ListURL: "/admin/articles",
	}
	projectOptions := articleProjectOptions(ctx, h)
	if projectID == "" && len(projectOptions) == 1 {
		projectID = projectOptions[0].ID
	}
	out.ArticlePublishBlockResp = articlePublishView(ctx, h, id, articleSlugOf(item), projectID, projectOptions)
	if h.templates != nil && id != "" && out.ProjectID != "" {
		if resolved, err := h.templates.ResolveTemplateScoped(ctx, out.ProjectID, articleEntityType); err == nil && resolved != nil {
			out.TemplateEditURL = articleTemplateEditURL(resolved.TemplateID, articleEntityType, id, out.ProjectID)
		}
	}
	return out
}

func articleProjectOptions(ctx context.Context, h *articlePageHandle) []contentdto.OptionResp {
	out := []contentdto.OptionResp{}
	if h.projects == nil {
		return out
	}
	list, err := h.projects.List(ctx)
	if err != nil {
		return out
	}
	for _, p := range list {
		out = append(out, contentdto.OptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}

func articleTemplateEditURL(templateID, entityType, entityID, projectID string) string {
	q := url.Values{}
	q.Set("template", templateID)
	q.Set("entityType", entityType)
	q.Set("entityId", entityID)
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	return "/workbench?" + q.Encode()
}

func firstNonEmptyMsg(values ...articleMsg) articleMsg {
	for _, v := range values {
		if !v.Empty() {
			return v
		}
	}
	return articleMsg{}
}

const staleImpactPageLimit = 8

func staleImpactView(available bool, pages []contentdto.StalePageRowResp, total int, truncated bool, hint articleMsg) *contentdto.StaleImpactResp {
	if pages == nil {
		pages = []contentdto.StalePageRowResp{}
	}
	return &contentdto.StaleImpactResp{
		Available: available,
		Pages:     pages,
		Total:     total,
		Truncated: truncated,
		Limit:     staleImpactPageLimit,
		Hint:      hint,
	}
}

func articleStaleImpact(ctx context.Context, h *articlePageHandle) *contentdto.StaleImpactResp {
	if h == nil || h.pages == nil {

		return staleImpactView(false, nil, 0, false,
			articleMsg{Key: blockenums.ImpactUnavailableNoPageCapability,
				Fallback: "页面能力未装配（装配层未把 page 契约传给块管理页），本次无法统计待重建影响面。"})
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{
		Limit:      staleImpactPageLimit,
		Descending: true,
	})
	if err != nil {

		logger.Scene("content").Error(err, "读取全站待重建清单失败，待重建影响面本次不可用")
		return staleImpactView(false, nil, 0, false,
			articleMsg{Key: blockenums.ImpactUnavailableProjectReadFailed,
				Fallback: "读取站点工程失败，本次无法统计待重建影响面。"})
	}
	if res == nil {
		logger.Scene("content").Warn("全站待重建清单返回空结果（契约实现异常）")
		return staleImpactView(false, nil, 0, false, articleMsg{})
	}
	pages := make([]contentdto.StalePageRowResp, 0, len(res.Pages))
	for i := range res.Pages {

		pages = append(pages, contentdto.StalePageRowResp{
			ID:          res.Pages[i].ID,
			Path:        res.Pages[i].Path,
			ProjectID:   res.Pages[i].ProjectID,
			ProjectName: res.Pages[i].ProjectName,
		})
	}
	return staleImpactView(true, pages, res.Total, res.Truncated, articleMsg{})
}

func (h *articlePageHandle) ArticleStaleDrawer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	if h == nil || h.pages == nil {
		c.WriteHeader(http.StatusNotFound)
		return
	}
	res, err := h.pages.ListStalePages(c.Request().Context(), &pagecontract.StalePageListReq{
		Limit:      staleImpactPageLimit,
		Descending: true,
	})
	if err != nil {
		logger.Scene("content").Error(err, "读取全站待重建清单失败（抽屉片段）")
		c.WriteHeader(http.StatusNotFound)
		return
	}
	if res == nil {
		logger.Scene("content").Warn("全站待重建清单返回空结果（契约实现异常，抽屉片段）")
		c.WriteHeader(http.StatusNotFound)
		return
	}
	rows := make([]contentdto.StalePageRowResp, 0, len(res.Pages))

	projects := make(map[string]struct{}, 2)
	for i := range res.Pages {
		projects[res.Pages[i].ProjectID] = struct{}{}
		rows = append(rows, contentdto.StalePageRowResp{
			ID:          res.Pages[i].ID,
			Path:        res.Pages[i].Path,
			ProjectName: res.Pages[i].ProjectName,

			Published: res.Pages[i].Published,

			RebuildFailure: rebuildFailureViewOf(res.Pages[i].RebuildFailedStage, res.Pages[i].RebuildFailedAt),
		})
	}
	pageview.RenderBare(c, ArticleStaleDrawerTemplate, &contentdto.StalePagesDrawerResp{
		Rows: rows, Total: res.Total, Truncated: res.Truncated,
		Limit: staleImpactPageLimit, MultiProject: len(projects) > 1,
	})
}

func rebuildFailureViewOf(stage string, at *utils.JSONTime) contentdto.RebuildFailureView {
	if strings.TrimSpace(stage) == "" && at == nil {
		return contentdto.RebuildFailureView{}
	}
	view := contentdto.RebuildFailureView{Has: true, StageFallback: stage}
	view.StageKey, view.StageFallback = pageenums.RebuildStageLabel(stage)
	if at != nil {
		view.At = time.Time(*at).Local().Format("2006-01-02 15:04")
	}
	return view
}

const articleErrScene = "content"

func articleStr(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return strings.TrimSpace(s)
}

func articleTextOrEmpty(value string) string {
	if strings.TrimSpace(value) == "" {
		return articleEmptyField
	}
	return value
}

func articleSlugOf(item *contentdto.ContentResp) string {
	if item == nil {
		return ""
	}
	return item.Slug
}

func articleRevisionOf(item *contentdto.ContentResp) int64 {
	if item == nil {
		return 0
	}
	return item.Revision
}

func articleUpdatedAtOf(item *contentdto.ContentResp) string {
	if item == nil {
		return ""
	}
	return item.UpdatedAt
}

func articleEditURL(id, projectID string) string {
	q := url.Values{"id": {id}}
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	return "/admin/articles/edit?" + q.Encode()
}

// articleProjectOrDefault 收敛列表页的工程上下文：显式 projectId 优先，
// 否则落到第一个工程 —— 后台入口必须带工程，不能靠「不限工程」的读。
func articleProjectOrDefault(projectID string, projects []contentdto.OptionResp) string {
	if projectID = strings.TrimSpace(projectID); projectID != "" {
		return projectID
	}
	if len(projects) > 0 {
		return projects[0].ID
	}
	return ""
}

func articlePreviewURL(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ""
	}
	return articleBlogPathPrefix + slug
}

func articlesPublished(ctx context.Context, h *articlePageHandle, list []*contentdto.ContentResp) map[string]string {
	out := map[string]string{}
	if h.linkLocator == nil || len(list) == 0 {
		return out
	}
	ids := make([]string, 0, len(list))
	for _, item := range list {
		ids = append(ids, item.ID)
	}
	for _, p := range articleProjectOptions(ctx, h) {
		candidates, err := h.linkLocator.PublishedEntityPaths(ctx, p.ID, articleEntityType, "", ids)
		if err != nil {
			continue
		}
		for id := range candidates {
			if out[id] != "" {
				continue
			}
			inst, err := h.instances.GetByEntity(ctx, &presentationdto.GetByEntityReq{ProjectID: p.ID, EntityType: articleEntityType, EntityID: id})
			if err != nil {
				continue
			}
			if paths := articleActivePaths(ctx, h.instances, inst); len(paths) > 0 {
				out[id] = paths[0].Path
			}
		}
	}
	return out
}

func requestScoreLang(c *web.Ctx) string {
	return response.RequestLanguage(c)
}

func articleErrMsg(c *web.Ctx, err error) articleMsg {
	return articleErrMsgOf(c, articleFallbacks, err)
}

func articleErrMsgQuiet(c *web.Ctx, err error) articleMsg {
	return articleErrMsgOfFact(articleFallbacks, pageview.PageErrorFactQuiet(c, articleErrScene, err))
}

func articleFacingErrMsg(c *web.Ctx, err error) articleMsg {
	if msg, ok := articleBulkIDsMsg(err); ok {
		return msg
	}
	return articleErrMsg(c, err)
}

func articleErrMsgOf(c *web.Ctx, scoped map[string]string, err error) articleMsg {
	return articleErrMsgOfFact(scoped, pageview.PageErrorFact(c, articleErrScene, err))
}

func articleErrMsgOfFact(scoped map[string]string, fact pageview.ErrFact) articleMsg {
	if fact.Key == "" {
		return articleMsg{}
	}
	return articleMsg{Key: fact.Key, Fallback: articleErrFallback(scoped, fact.Key, fact.Fallback)}
}

func articleErrFallback(scoped map[string]string, key, factFallback string) string {

	for _, fb := range []string{scoped[key], articleFallbacks[key], factFallback} {
		if fb = strings.TrimSpace(fb); fb != "" {
			return fb
		}
	}
	return key
}

func articleBulkIDsMsg(err error) (articleMsg, bool) {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {
		return articleMsg{}, false
	}
	return articleMsg{Key: bulkids.MsgTooMany, Fallback: bulkids.TooManyTemplate}.
		WithArgs(strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count)), true
}

func articleJumpListBack(c *web.Ctx) string {
	return safepath.FromRequest(c.Request().URL.Query(), articleListPath, "/admin", "content", "keyword", "limit")
}

func articleJumpEditBack(c *web.Ctx, id string) string {
	return safepath.WithParams(articleEditPagePath, map[string]string{"id": strings.TrimSpace(id)})
}

var (
	articleJumpListMsg = articleMsg{Key: articlePageTitle, Fallback: "文章"}
	articleJumpEditMsg = articleMsg{Key: articleEditTitle, Fallback: "编辑文章"}
)

func articlePageJump(c *web.Ctx, ok bool, msg articleMsg, _ string, _ articleMsg) {
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, articleErrScene, msg.Key, msg.Fallback, msg.Args...)
}

func articleListJump(c *web.Ctx, ok bool, msg articleMsg) {
	articlePageJump(c, ok, msg, articleJumpListBack(c), articleJumpListMsg)
}

func articleEditJump(c *web.Ctx, ok bool, id string, msg articleMsg) {
	articlePageJump(c, ok, msg, articleJumpEditBack(c, id), articleJumpEditMsg)
}
