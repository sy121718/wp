package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	blockenums "go_wp/internal/module/block/enums"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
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
)

const (
	ArticlesPageTemplate   = "admin/content/articles.html"
	ArticleNewPageTemplate = "admin/content/article_new.html"

	ArticleEditPageTemplate = "admin/content/article_edit.html"

	// ArticleDetailPageTemplate 是文章详情（只读 + 发布 / 预览 / 复制）整页模板。
	ArticleDetailPageTemplate = "admin/content/article_detail.html"

	ArticleCreatedTemplate = "admin/content/components/article_created.html"

	ArticleVisualBodyTemplate = "admin/content/components/article_visual_body.html"

	ArticleStaleDrawerTemplate = "admin/partials/stale_pages_drawer.html"
)

const (
	articleEntityType = "article"

	articleListPageSize = 20
)

type articlePublishPort interface {
	GetByEntity(ctx context.Context, req *presentationdto.GetByEntityReq) (res *presentationdto.InstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationdto.CreateInstanceReq) (res *presentationdto.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationdto.RebuildReq) (res *presentationdto.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationdto.UpdateURLReq) (res *presentationdto.InstanceResp, err error)

	PreviewInstance(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)

	// ReapplyPreset 按指定模板（空串则按绑定默认）重新发布，切换模板与切回跟随模板共用。
	ReapplyPreset(ctx context.Context, req *presentationdto.ReapplyPresetReq) (res *presentationdto.InstanceResp, err error)

	presentationcontract.DetailBatchPort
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

// ArticlePublishTargetPort 是文章编辑页多站投放的最小读写端口，由组合根注入以避免引入依赖环。
type ArticlePublishTargetPort interface {
	ListTargetSiteIDs(ctx context.Context, projectID, entityType, entityID string) ([]string, error)
	ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error)
}

func (h *Handle) ArticlesPage(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleListQuery](c)
	if err != nil {
		q = &contentdto.ArticleListQuery{}
	}
	pageview.RenderPage(c, ArticlesPageTemplate, h.articleListPage(c, q))
}

// articleListPage 组装文章列表页的全部业务事实：工程作用域、筛选、分页与失效提示。
// 控制器只保留「绑定 → 调业务 → 选模板」三步。
func (h *Handle) articleListPage(c *web.Ctx, q *contentdto.ArticleListQuery) *contentdto.ArticleListPageResp {
	ctx := c.Request().Context()
	pageErr := facing.Msg{}
	q.Normalize()
	projects := articleProjectOptions(ctx, h)
	projectID := articleProjectOrDefault(q.ProjectID, projects)

	// 未显式指定每页条数时，使用「文章设置」里的默认值（读设置失败回落 20）。
	if q.Limit < 1 {
		q.Limit = articleListPageSize
		if st, serr := h.svc.GetContentSettings(ctx, projectID); serr == nil && st != nil && st.ArticlePageSize >= 1 {
			q.Limit = st.ArticlePageSize
		}
	}

	// 发布态是发布侧事实：一次取全工程已发布文章，既供行内状态，也供 Tab 计数与筛选裁剪。
	published := articlePublishedPathsOf(ctx, h, projectID)
	publishedIDs := sortedPathIDs(published)

	catID := ""
	if len(q.CategoryIDs) > 0 {
		catID = q.CategoryIDs[0]
	}
	req := &contentdto.ListPageReq{
		ProjectID:    projectID,
		EntityType:   articleEntityType,
		Keyword:      q.Keyword,
		CategoryID:   catID,
		CategoryIDs:  q.CategoryIDs,
		Status:       q.Status,
		PublishedIDs: publishedIDs,
		DateFrom:     q.DateFrom,
		DateTo:       q.DateTo,
		Page:         q.Page,
		Limit:        q.Limit,
	}
	list, total, page, limit, pageErr := h.articleListRows(c, req, pageErr)

	data := articleListPageData(list, published, pageErr, projectID, projects,
		articleCategoryOptionsOf(ctx, h, projectID))
	data.Projects = projects
	h.fillArticleListFacts(ctx, data, q, req, total, page, limit)
	return data
}

// fillArticleListFacts 把筛选回显、分页基址与失效提示写进页面数据。
func (h *Handle) fillArticleListFacts(ctx context.Context, data *contentdto.ArticleListPageResp,
	q *contentdto.ArticleListQuery, req *contentdto.ListPageReq, total int64, page, limit int) {
	projectID := req.ProjectID
	data.Keyword = q.Keyword
	data.CategoryID = req.CategoryID
	data.CategoryIDs = req.CategoryIDs
	data.DateFrom = req.DateFrom
	data.DateTo = req.DateTo
	data.Status = req.Status
	data.Limit = limit
	data.ProjectID = projectID
	data.ClearFilterURL = reqparams.FilterBaseURL("/admin/articles", map[string]string{
		"limit": strconv.Itoa(limit), "projectId": projectID,
	})
	// 筛选串不含问号：模板里写 ?{{...}}，端点路径本身保持静态 ——
	// 写端点的字段契约按 METHOD+PATH 对账，动态 action 等于没有契约。
	filter := url.Values{"limit": {strconv.Itoa(limit)}}
	for key, value := range map[string]string{
		"keyword": q.Keyword, "projectId": projectID,
		"status": req.Status, "dateFrom": req.DateFrom, "dateTo": req.DateTo,
	} {
		if value != "" {
			filter.Set(key, value)
		}
	}
	for _, cid := range req.CategoryIDs {
		if cid != "" {
			filter.Add("categoryId", cid)
		}
	}
	data.FilterQuery = filter.Encode()
	data.Total = int(total)
	// 分页链接带走同一份筛选串：翻页不该丢分类 / 状态 / 日期条件。
	// limit 不进 Base —— 分页组件自己追加 limit，重复带上只会出现两个 limit=。
	pageFilter := url.Values{}
	for key, values := range filter {
		if key == "limit" {
			continue
		}
		pageFilter[key] = values
	}
	base := "/admin/articles?"
	if encoded := pageFilter.Encode(); encoded != "" {
		base += encoded
	}
	data.Pagination = pagination.Page{Total: total, Page: page, Limit: limit, Base: base}
	data.StaleImpact = articleStaleImpact(ctx, h)
}

// articleListRows 取本页文章并把读取失败收敛成页面错误事实。
func (h *Handle) articleListRows(c *web.Ctx, req *contentdto.ListPageReq, pageErr facing.Msg,
) (list []*contentdto.ContentResp, total int64, page, limit int, out facing.Msg) {
	out = pageErr
	page, limit = req.Page, req.Limit
	res, err := h.svc.ListPage(c.Request().Context(), req)
	if err != nil {
		return nil, 0, page, limit, firstNonEmptyMsg(out, articlePageErr(c, err))
	}
	if res == nil {
		return nil, 0, page, limit, out
	}
	return res.Items, res.Total, res.Page, res.Limit, out
}

func (h *Handle) ArticleEditPage(c *web.Ctx) {
	ctx := c.Request().Context()
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	if q.ProjectID == "" {
		q.ProjectID = articleProjectOrDefault("", articleProjectOptions(ctx, h))
	}
	id := q.ID

	pageErr := facing.Msg{}

	var item *contentdto.ContentResp
	if id != "" {
		got, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: q.ProjectID, ID: id})
		if err != nil {
			pageErr = articlePageErr(c, err)
		} else {
			item = got
		}
	}
	pageview.RenderPage(c, ArticleEditPageTemplate, articleEditPageData(ctx, h, item, id, pageErr, requestScoreLang(c), q.ProjectID, h.editFactsOf(ctx, q.ProjectID, id, q.Lang)))
}

// ArticleDetailPage 渲染文章只读详情：发布 / 改 URL / 详情预览 / 复制为独立页面都在这里。
func (h *Handle) ArticleDetailPage(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil || strings.TrimSpace(q.ID) == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	q.Normalize()
	pageview.RenderPage(c, ArticleDetailPageTemplate, h.articleDetailView(c, q))
}

func (h *Handle) articleDetailView(c *web.Ctx, q *contentdto.ArticleIDQuery) *contentdto.ArticleDetailPageResp {
	ctx := c.Request().Context()
	projectID := q.ProjectID
	if projectID == "" {
		projectID = articleProjectOrDefault("", articleProjectOptions(ctx, h))
	}
	item, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: q.ID})
	var pageErr facing.Msg
	if err != nil {
		pageErr = articlePageErr(c, err)
		item = nil
	}
	view := articleDetailPageData(ctx, h, item, q.ID, pageErr, projectID)
	if siteID := strings.TrimSpace(c.QueryValue("siteId")); siteID != "" {
		view.SelectedSiteID, view.SiteID = siteID, siteID
	}
	return view
}

func articleApplyCategorySelection(ctx context.Context, h *Handle, form *contentdto.ArticleFormReq) {
	if form == nil || h == nil || h.svc == nil || form.ProjectID == "" {
		return
	}
	wantIDs := form.CategoryIDs
	if len(wantIDs) == 0 && form.CategoryID != "" {
		wantIDs = []string{form.CategoryID}
	}
	form.CategoryID, form.Category, form.CategorySlug = "", "", ""
	form.CategoryIDs, form.Categories, form.CategorySlugs = nil, nil, nil
	if len(wantIDs) == 0 {
		return
	}
	list, err := h.svc.List(ctx, &contentdto.ListReq{
		ProjectID:  form.ProjectID,
		EntityType: contentcontract.EntityTypeArticleCategory,
	})
	if err != nil || len(list) == 0 {
		return
	}
	byID := make(map[string]*contentdto.ContentResp, len(list))
	for _, cat := range list {
		if cat != nil {
			byID[cat.ID] = cat
		}
	}
	for _, cid := range wantIDs {
		got, ok := byID[cid]
		if !ok || got == nil {
			continue
		}
		form.CategoryIDs = append(form.CategoryIDs, got.ID)
		form.Categories = append(form.Categories, articleStr(got.Data, "title"))
		form.CategorySlugs = append(form.CategorySlugs, got.Slug)
	}
	if len(form.CategoryIDs) > 0 {
		form.CategoryID = form.CategoryIDs[0]
		form.Category = form.Categories[0]
		form.CategorySlug = form.CategorySlugs[0]
	}
}

func (h *Handle) createArticleWithOptionalVisual(ctx context.Context, form *contentdto.ArticleFormReq) (*contentdto.ContentResp, string, error) {
	if form.ProjectID == "" {
		form.ProjectID = articleProjectOrDefault("", articleProjectOptions(ctx, h))
	}
	articleApplyCategorySelection(ctx, h, form)
	res, err := h.svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: form.ProjectID, EntityType: articleEntityType, Slug: form.Slug, Data: form.Data(),
		TargetSitesPresent: form.TargetSitesPresent, TargetSiteIDs: form.TargetSiteIDs,
	})
	if err != nil {
		return nil, "", err
	}
	if form.OpenVisual != "1" || h.blocks == nil {
		return res, "", nil
	}
	redirectURL, err := h.openArticleVisualBody(ctx, form.ProjectID, res.ID)
	if err != nil {
		return nil, "", err
	}
	return res, redirectURL, nil
}

func (h *Handle) ArticleCreate(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	if form.Title == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingTitle))
		return
	}
	res, redirectURL, err := h.createArticleWithOptionalVisual(c.Request().Context(), form)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	// 成功交业务视图：结论与「打开编辑器」的真实链接都由 Jet 生成，
	// 发起表单按 data-write-nav 声明的节点导航（与商品新建同一契约）。
	pageview.RenderFragment(c, ArticleCreatedTemplate, contentdto.ArticleCreatedView{ID: res.ID, ProjectID: form.ProjectID, RedirectURL: redirectURL})
}

func (h *Handle) ArticleUpdate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	if form.ID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingID))
		return
	}
	if form.Title == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingTitle))
		return
	}
	ctx := c.Request().Context()
	articleApplyCategorySelection(ctx, h, form)
	if _, err := h.svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: form.ProjectID, ID: form.ID, Slug: form.Slug, Data: form.Data(),
		TargetSitesPresent: form.TargetSitesPresent, TargetSiteIDs: form.TargetSiteIDs,
	}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	// 编辑是普通表单写：成功交共享成功出口（单根状态节点），失败进入发起宿主的错误区。
	// 不再回 JSON —— 同一页面里的新建已是 HTML 结论，更新没有理由是另一种协议。
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}

func (h *Handle) ArticleDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingID))
		return
	}
	if req.ID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrMissingID))
		return
	}
	if err := h.svc.Delete(c.Request().Context(), &contentdto.DeleteReq{ProjectID: req.ProjectID, ID: req.ID}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkDeleted, "文章已删除。")
}

func (h *Handle) ArticlesBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	// 原始 ids 原样交给 service：去重、上限与整批拒绝都归它。
	if err := h.svc.BulkDeleteArticles(c.Request().Context(), req.ProjectID, req.IDs); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) ArticlesBulkCategory(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkCategoryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.svc.BulkUpdateArticleCategory(c.Request().Context(), req.ProjectID, req.IDs, req.CategoryID); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
}

type articleCategoryReader interface {
	ListArticleCategories(ctx context.Context, projectID string) ([]string, error)
}

func articleCategoriesOf(ctx context.Context, h *Handle, projectID string) []string {
	if h == nil || h.svc == nil || projectID == "" {
		return nil
	}
	cr, ok := h.svc.(articleCategoryReader)
	if !ok {
		return nil
	}
	cats, err := cr.ListArticleCategories(ctx, projectID)
	if err != nil {
		return nil
	}
	return cats
}

func articleCategoryOptionsOf(ctx context.Context, h *Handle, projectID string) []contentdto.ArticleCategoryOptionResp {
	if h == nil || h.svc == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	list, err := h.svc.ListAllArticleCategories(ctx, projectID)
	if err != nil || len(list) == 0 {
		return nil
	}
	type sortItem struct {
		order int
		opt   contentdto.ArticleCategoryOptionResp
	}
	items := make([]sortItem, 0, len(list))
	for _, it := range list {
		if it == nil {
			continue
		}
		items = append(items, sortItem{
			order: articleInt(it.Data, "sortOrder"),
			opt: contentdto.ArticleCategoryOptionResp{
				ID:    it.ID,
				Title: articleStr(it.Data, "title"),
				Slug:  it.Slug,
			},
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].order != items[j].order {
			return items[i].order < items[j].order
		}
		return items[i].opt.Title < items[j].opt.Title
	})
	out := make([]contentdto.ArticleCategoryOptionResp, len(items))
	for i := range items {
		out[i] = items[i].opt
	}
	return out
}

func articleInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func (h *Handle) ArticleNewPage(c *web.Ctx) {
	ctx := c.Request().Context()
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	pageview.RenderPage(c, ArticleNewPageTemplate, &contentdto.ArticleNewPageResp{
		Form:                &contentdto.ArticleFormResp{ProjectID: projectID},
		Categories:          articleCategoriesOf(ctx, h, projectID),
		CategoryOptions:     articleCategoryOptionsOf(ctx, h, projectID),
		VisualBodyAvailable: h != nil && h.blocks != nil,
	})
}

func articleListPageData(list []*contentdto.ContentResp, published map[string]string, pageErr facing.Msg,
	projectID string, projects []contentdto.OptionResp,
	cats []contentdto.ArticleCategoryOptionResp) *contentdto.ArticleListPageResp {
	rows := make([]contentdto.ArticleListRowResp, 0, len(list))
	for _, it := range list {
		rows = append(rows, articleListRow(it, published[it.ID], projectID, cats))
	}
	return &contentdto.ArticleListPageResp{
		Rows:            rows,
		Total:           len(rows),
		Empty:           len(rows) == 0,
		Err:             pageErr,
		Keyword:         "",
		ClearFilterURL:  "/admin/articles",
		Limit:           articleListPageSize,
		CategoryOptions: cats,

		FilterQuery: "",

		ProjectID: projectID,
		Projects:  projects,
	}
}

func articleListRow(it *contentdto.ContentResp, urlPath, projectID string,
	cats []contentdto.ArticleCategoryOptionResp) contentdto.ArticleListRowResp {
	published := strings.TrimSpace(urlPath) != ""
	stateKey, stateFallback := articleStateLabel(published)
	return contentdto.ArticleListRowResp{
		ID:        it.ID,
		ProjectID: projectID,
		Title:     articleStr(it.Data, "title"),
		Slug:      it.Slug,
		Excerpt:   articleStr(it.Data, "excerpt"),
		Revision:  it.Revision,
		UpdatedAt: it.UpdatedAt,
		Published: published,
		URLPath:   urlPath,
		PublicURL: urlPath,
		EditURL:   articleEditURL(it.ID, projectID),

		CategoryName: articleCategoryNamesOf(it.Data, cats),

		StateKey:      stateKey,
		StateFallback: stateFallback,
	}
}

// articleCategoryNamesOf 把文章的分类 id 翻成显示名；多分类用顿号连接，未知 id 直接跳过。
func articleCategoryNamesOf(data map[string]any, cats []contentdto.ArticleCategoryOptionResp) string {
	ids := articleStrSlice(data, "categoryIds")
	if len(ids) == 0 {
		if id := articleStr(data, "categoryId"); id != "" {
			ids = []string{id}
		}
	}
	if len(ids) == 0 || len(cats) == 0 {
		return ""
	}
	byID := make(map[string]string, len(cats))
	for _, c := range cats {
		byID[c.ID] = c.Title
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := strings.TrimSpace(byID[id]); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, "、")
}

// articlePublishedPathsOf 取本工程已发布文章的 id→路径索引：一次查询覆盖整页状态、
// Tab 计数与筛选裁剪，避免逐行再问一次发布实例。
func articlePublishedPathsOf(ctx context.Context, h *Handle, projectID string) map[string]string {
	if h == nil || h.publishedEntities == nil || projectID == "" {
		return nil
	}
	paths, err := h.publishedEntities.PublishedEntityIndex(ctx, projectID, articleEntityType, "")
	if err != nil {
		return nil
	}
	return paths
}

// sortedPathIDs 把索引的 key 收成有序 id 清单：SQL 的 IN 清单需要稳定顺序。
func sortedPathIDs(paths map[string]string) []string {
	if len(paths) == 0 {
		return nil
	}
	ids := make([]string, 0, len(paths))
	for id := range paths {
		if strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// editFactsOf 取该文章在当前语种下的本地化槽位事实；未装配或读取失败时给空事实。
func (h *Handle) editFactsOf(ctx context.Context, projectID, id, lang string) l10ncontract.EditFacts {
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

func articleStrSlice(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	var out []string
	switch v := m[key].(type) {
	case []string:
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

func resolveArticleCategorySelection(data map[string]any, catOptions []contentdto.ArticleCategoryOptionResp) (ids []string, id, name, slug string) {
	ids = articleStrSlice(data, "categoryIds")
	id = articleStr(data, "categoryId")
	name = articleStr(data, "category")
	slug = articleStr(data, "categorySlug")
	if len(ids) == 0 && id != "" {
		ids = []string{id}
	}
	if len(ids) == 0 && name != "" {
		for _, opt := range catOptions {
			if opt.Title == name || opt.Slug == name {
				return []string{opt.ID}, opt.ID, name, opt.Slug
			}
		}
	}
	if id == "" && len(ids) > 0 {
		id = ids[0]
	}
	return ids, id, name, slug
}

func articleBodyModeOf(data map[string]any) string {
	if articleStr(data, "bodyMode") == "visual" {
		return "visual"
	}
	return "rich"
}

func articleEditPageData(ctx context.Context, h *Handle, item *contentdto.ContentResp,
	id string, pageErr facing.Msg, lang, projectID string, l10nFacts l10ncontract.EditFacts) *contentdto.ArticleEditPageResp {
	data := map[string]any{}
	if item != nil {
		data = item.Data
	}
	bodyMode, bodyBlockID := articleBodyModeOf(data), articleStr(data, "bodyBlockId")
	catOptions := articleCategoryOptionsOf(ctx, h, projectID)
	catIDs, catID, catName, catSlug := resolveArticleCategorySelection(data, catOptions)
	form := contentdto.ArticleEditFormResp{
		ProjectID: projectID, ID: id, Slug: articleSlugOf(item),
		Title: articleStr(data, "title"), Category: catName, CategoryID: catID, CategoryIDs: catIDs, CategorySlug: catSlug,
		Body: articleStr(data, "body"), BodyMode: bodyMode, BodyBlockID: bodyBlockID,
		Excerpt: articleStr(data, "excerpt"), FeaturedImage: articleStr(data, "featuredImage"),
		FeaturedImageAlt: articleStr(data, "featuredImageAlt"),
		SEOTitle:         articleStr(data, "seoTitle"),
		SEODescription:   articleStr(data, "seoDescription"),
		FocusKeyword:     articleStr(data, "focusKeyword"),
		Revision:         articleRevisionOf(item), UpdatedAt: articleUpdatedAtOf(item),
	}
	out := &contentdto.ArticleEditPageResp{
		IsNew: item == nil && id == "", Form: form, Categories: articleCategoriesOf(ctx, h, projectID),
		CategoryOptions: catOptions, Err: pageErr, ListURL: "/admin/articles", TemplateEditURL: "",
		VisualBodyAvailable: h != nil && h.blocks != nil && item != nil && id != "",
		VisualBodyURL:       articleVisualBodyWorkbenchURL(bodyBlockID, id, projectID),
		Score:               articleScoreViewOf(data, articlePreviewURLOf(catSlug, articleSlugOf(item)), lang),
		L10n:                l10nFacts,
	}
	projects := articleProjectOptions(ctx, h)
	out.Sites, out.TargetSiteIDs, out.TargetSites = articleSitesAndTargets(ctx, h, projectID, id)
	out.ArticleImportBlockResp = articleImportBlockView(h, item, id, projects)
	out.ArticleCopyListBlockResp = articleCopyListView(ctx, h, id, projects)
	return out
}

// articleSitesAndTargets 读取当前工程可投放站点与文章已投放站点；新建文章默认勾选 IsDefault 站点。
func articleSitesAndTargets(ctx context.Context, h *Handle, projectID, id string) ([]projectcontract.SiteResp, []string, map[string]bool) {
	if h == nil || h.sites == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil, nil
	}
	sites, err := h.sites.ListSites(ctx, projectID)
	if err != nil {
		logger.Scene("content").Error(err, "读取工程站点列表失败")
		return nil, nil, nil
	}
	if len(sites) == 0 {
		return sites, nil, nil
	}
	var targetIDs []string
	if strings.TrimSpace(id) != "" {
		if h.targets != nil {
			ids, terr := h.targets.ListTargetSiteIDs(ctx, projectID, articleEntityType, id)
			if terr != nil {
				logger.Scene("content").Error(terr, "读取文章投放站点失败")
			} else {
				targetIDs = utils.MergeTrimmed("", ids)
			}
		}
	} else {
		for _, s := range sites {
			if s.IsDefault && strings.TrimSpace(s.ID) != "" {
				targetIDs = append(targetIDs, strings.TrimSpace(s.ID))
			}
		}
	}
	if len(targetIDs) == 0 {
		return sites, nil, nil
	}
	targetMap := make(map[string]bool, len(targetIDs))
	for _, tid := range targetIDs {
		targetMap[tid] = true
	}
	return sites, targetIDs, targetMap
}

// articleDetailPageData 组装文章详情页：只读事实、发布状态与预览。
func articleDetailPageData(ctx context.Context, h *Handle, item *contentdto.ContentResp,
	id string, pageErr facing.Msg, projectID string) *contentdto.ArticleDetailPageResp {
	data := map[string]any{}
	if item != nil {
		data = item.Data
	}
	out := &contentdto.ArticleDetailPageResp{
		Form: contentdto.ArticleEditFormResp{
			ProjectID:        projectID,
			ID:               id,
			Slug:             articleSlugOf(item),
			Title:            articleStr(data, "title"),
			Category:         articleStr(data, "category"),
			Body:             articleStr(data, "body"),
			Excerpt:          articleStr(data, "excerpt"),
			FeaturedImage:    articleStr(data, "featuredImage"),
			FeaturedImageAlt: articleStr(data, "featuredImageAlt"),
			SEOTitle:         articleStr(data, "seoTitle"),
			SEODescription:   articleStr(data, "seoDescription"),
			FocusKeyword:     articleStr(data, "focusKeyword"),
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
	if h.tpl != nil && id != "" && out.ProjectID != "" {
		if resolved, err := h.tpl.ResolveTemplateScoped(ctx, out.ProjectID, articleEntityType); err == nil && resolved != nil {
			out.TemplateEditURL = articleTemplateEditURL(resolved.TemplateID, articleEntityType, id, out.ProjectID)
		}
	}
	return out
}

func articleProjectOptions(ctx context.Context, h *Handle) []contentdto.OptionResp {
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

func firstNonEmptyMsg(values ...facing.Msg) facing.Msg {
	for _, v := range values {
		if !v.Empty() {
			return v
		}
	}
	return facing.Msg{}
}

const staleImpactPageLimit = 8

func staleImpactView(available bool, pages []contentdto.StalePageRowResp, total int, truncated bool, hint facing.Msg) *contentdto.StaleImpactResp {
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

func articleStaleImpact(ctx context.Context, h *Handle) *contentdto.StaleImpactResp {
	if h == nil || h.pages == nil {

		return staleImpactView(false, nil, 0, false,
			facing.Msg{Key: blockenums.ImpactUnavailableNoPageCapability,
				Fallback: "页面能力未装配（装配层未把 page 契约传给块管理页），本次无法统计待重建影响面。"})
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{
		Limit:      staleImpactPageLimit,
		Descending: true,
	})
	if err != nil {

		logger.Scene("content").Error(err, "读取全站待重建清单失败，待重建影响面本次不可用")
		return staleImpactView(false, nil, 0, false,
			facing.Msg{Key: blockenums.ImpactUnavailableProjectReadFailed,
				Fallback: "读取站点工程失败，本次无法统计待重建影响面。"})
	}
	if res == nil {
		logger.Scene("content").Warn("全站待重建清单返回空结果（契约实现异常）")
		return staleImpactView(false, nil, 0, false, facing.Msg{})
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
	return staleImpactView(true, pages, res.Total, res.Truncated, facing.Msg{})
}

func (h *Handle) ArticleStaleDrawer(c *web.Ctx) {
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

// articleTargetsSyncErr 把投放站点同步失败收敛为受控错误事实：
// 保留上游 4xx/5xx 状态码，不泄出底层原文，并明确告知文章主体已写入、重试保存可幂等修复。
func articleTargetsSyncErr(created bool, err error) error {
	status := http.StatusInternalServerError
	if s, ok := facing.StatusOf(err); ok && s >= http.StatusBadRequest && s <= http.StatusNetworkAuthenticationRequired {
		status = s
	}
	if created {
		return facing.WithStatus(
			facing.NewMessage("artTgtAddFail", "文章已创建，但投放站点同步失败；请前往文章列表打开该文章编辑页重试保存投放站点。"),
			status,
		)
	}
	return facing.WithStatus(
		facing.NewMessage("artTgtSyncFail", "文章主体已保存，但投放站点同步失败；当前表单内容未丢失，请稍后重试保存。"),
		status,
	)
}

func articleStr(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return strings.TrimSpace(s)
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
	return articlePreviewURLOf("", slug)
}

func articlePreviewURLOf(categorySlug, slug string) string {
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if slug == "" {
		return ""
	}
	cat := strings.Trim(strings.TrimSpace(categorySlug), "/")
	if cat != "" {
		return "/blog/" + cat + "/" + slug
	}
	return "/blog/" + slug
}

func requestScoreLang(c *web.Ctx) string {
	return response.RequestLanguage(c)
}

func articlePageErr(c *web.Ctx, err error) facing.Msg {
	if msg, ok := articleBulkIDsMsg(err); ok {
		return msg
	}
	f := pageview.PageErrorFact(c, articleErrScene, err)
	if f.Key == "" {
		return facing.Msg{}
	}
	return facing.Msg{Key: f.Key, Fallback: f.Fallback}
}

func articleBulkIDsMsg(err error) (facing.Msg, bool) {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {
		return facing.Msg{}, false
	}
	return facing.Msg{Key: bulkids.MsgTooMany, Fallback: bulkids.TooManyTemplate}.
		WithArgs(strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count)), true
}
