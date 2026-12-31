package contentservice

import (
	"context"
	"errors"
	"go_wp/pkg/pagination"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	pagecontract "go_wp/internal/module/page/contract"
	pageenums "go_wp/internal/module/page/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/utils"
)

type articleCategories interface {
	ListAllArticleCategories(ctx context.Context, projectID string) ([]*contentdto.ContentResp, error)
}

// ArticleListReader 读取文章分页与每页条数。
type ArticleListReader interface {
	GetContentSettings(ctx context.Context, projectID string) (*contentdto.ContentSettingsResp, error)
	ListPage(ctx context.Context, req *contentdto.ListPageReq) (*contentdto.ListPageResp, error)
}

// ArticleProjects 按工程选择器的统一规则解析默认工程，同时返回同一次读取的选项。
func ArticleProjects(ctx context.Context, reader projectcontract.ProjectReader, requested string) (string, []contentdto.OptionResp, error) {
	if reader == nil {
		return strings.TrimSpace(requested), nil, nil
	}
	projects, err := reader.List(ctx)
	if err != nil {
		return "", nil, err
	}
	options := make([]contentdto.OptionResp, 0, len(projects))
	for _, p := range projects {
		options = append(options, contentdto.OptionResp{ID: p.ID, Name: p.Name})
	}
	return projectcontract.PickSelected(requested, projects), options, nil
}

// ArticleCategoryOptions 只读取选定工程，先按排序值、再按名称排列。
func ArticleCategoryOptions(ctx context.Context, reader articleCategories, projectID string) ([]contentdto.ArticleCategoryOptionResp, error) {
	if reader == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	list, err := reader.ListAllArticleCategories(ctx, projectID)
	if err != nil {
		return nil, err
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
	return out, nil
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

func articleStr(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return strings.TrimSpace(s)
}

// ReadArticles 将当前工程的发布索引同时用于筛选和状态，分类只建一次名称索引。
func ReadArticles(ctx context.Context, reader ArticleListReader, index presentationcontract.PublishedEntityIndex, projectID string, q *contentdto.ArticleListQuery, categories []contentdto.ArticleCategoryOptionResp) (*contentdto.ArticleListResult, error) {
	normalizeArticleFilter(q)
	if q.Limit < 1 {
		q.Limit = 20
		settings, err := reader.GetContentSettings(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if settings != nil && settings.ArticlePageSize >= 1 {
			q.Limit = settings.ArticlePageSize
		}
	}
	q.Page, q.Limit = pagination.NormalizePageParams(q.Page, q.Limit, 20, 100)
	req := &contentdto.ListPageReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticle, Keyword: q.Keyword, CategoryIDs: q.CategoryIDs, Status: q.Status, DateFrom: q.DateFrom, DateTo: q.DateTo, Page: q.Page, Limit: q.Limit,
	}
	if len(q.CategoryIDs) > 0 {
		req.CategoryID = q.CategoryIDs[0]
	}
	paths, err := articlePublicationFilter(ctx, index, req)
	if err != nil {
		return nil, err
	}
	result, err := reader.ListPage(ctx, req)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("文章列表未返回分页结果")
	}
	return ArticleListResult(result, req, paths, categories), nil
}

func articlePublicationFilter(ctx context.Context, index presentationcontract.PublishedEntityIndex, req *contentdto.ListPageReq) (map[string]string, error) {
	if index == nil || req.ProjectID == "" {
		return nil, nil
	}
	paths, err := index.PublishedEntityIndex(ctx, req.ProjectID, "", req.EntityType, "")
	if err != nil {
		return nil, err
	}
	for id, path := range paths {
		if strings.TrimSpace(id) != "" && strings.TrimSpace(path) != "" {
			req.PublishedIDs = append(req.PublishedIDs, id)
		}
	}
	sort.Strings(req.PublishedIDs)
	return paths, nil
}

func ArticleListResult(result *contentdto.ListPageResp, req *contentdto.ListPageReq, paths map[string]string, categories []contentdto.ArticleCategoryOptionResp) *contentdto.ArticleListResult {
	byID := make(map[string]string, len(categories))
	for _, c := range categories {
		byID[c.ID] = c.Title
	}
	rows := make([]contentdto.ArticleListRowResp, 0, len(result.Items))
	for _, it := range result.Items {
		path := strings.TrimSpace(paths[it.ID])
		rows = append(rows, contentdto.ArticleListRowResp{
			ID: it.ID, ProjectID: req.ProjectID, Title: articleStr(it.Data, "title"), Slug: it.Slug, Excerpt: articleStr(it.Data, "excerpt"),
			Revision: it.Revision, UpdatedAt: it.UpdatedAt, Published: path != "", URLPath: path, PublicURL: path, CategoryName: articleExportCategoryNames(it.Data, byID),
		})
	}
	limit := result.Pagination.Limit
	filter := url.Values{"limit": {strconv.Itoa(limit)}}
	for key, value := range map[string]string{"keyword": req.Keyword, "projectId": req.ProjectID, "status": req.Status, "dateFrom": req.DateFrom, "dateTo": req.DateTo} {
		if value != "" {
			filter.Set(key, value)
		}
	}
	for _, id := range req.CategoryIDs {
		filter.Add("categoryId", id)
	}
	return &contentdto.ArticleListResult{
		Rows: rows, Empty: len(rows) == 0, Total: int(result.Pagination.Total), Pagination: result.Pagination,
		Keyword: req.Keyword, CategoryID: req.CategoryID, CategoryIDs: req.CategoryIDs, DateFrom: req.DateFrom, DateTo: req.DateTo, Status: req.Status, Limit: limit,
		CategoryOptions: categories, ProjectID: req.ProjectID, FilterQuery: filter.Encode(),
	}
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

// ArticleForm 同一篇文章的详情和编辑页共享正文、分类与版本事实。
func ArticleForm(item *contentdto.ContentResp, projectID string, catOptions []contentdto.ArticleCategoryOptionResp) contentdto.ArticleEditFormResp {
	if item == nil {
		item = &contentdto.ContentResp{}
	}
	data := item.Data
	bodyMode, bodyBlockID := articleBodyModeOf(data), articleStr(data, "bodyBlockId")
	catIDs, catID, catName, catSlug := resolveArticleCategorySelection(data, catOptions)
	return contentdto.ArticleEditFormResp{
		ProjectID: projectID, ID: item.ID, Slug: item.Slug,
		Title: articleStr(data, "title"), Category: catName, CategoryID: catID, CategoryIDs: catIDs, CategorySlug: catSlug,
		Body: articleStr(data, "body"), BodyMode: bodyMode, BodyBlockID: bodyBlockID,
		Excerpt: articleStr(data, "excerpt"), FeaturedImage: articleStr(data, "featuredImage"),
		FeaturedImageAlt: articleStr(data, "featuredImageAlt"),
		SEOTitle:         articleStr(data, "seoTitle"),
		SEODescription:   articleStr(data, "seoDescription"),
		FocusKeyword:     articleStr(data, "focusKeyword"),
		Author:           articleStr(data, "author"),
		PublishedAt:      articleStr(data, "publishedAt"),
		ModifiedAt:       articleStr(data, "updatedAt"),
		Revision:         item.Revision, UpdatedAt: item.UpdatedAt,
	}

}

// ArticleSites 只展示当前工程内可选的站点。
func ArticleSites(ctx context.Context, sitesReader projectcontract.SiteReader, projectID string) ([]projectcontract.SiteResp, error) {
	if sitesReader == nil || projectID == "" {
		return nil, nil
	}
	sites, err := sitesReader.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, site := range sites {
		if site.ID == "" || site.ProjectID != projectID {
			return nil, contentenums.Err(contentenums.PublishErrUnavailable)
		}
	}
	return sites, nil
}

// ArticleSitesAndTargets 读取本工程可投放站点；只对尚未创建的文章预选默认站点。
func ArticleSitesAndTargets(ctx context.Context, sitesReader projectcontract.SiteReader, targets presentationcontract.PublishTargetReader, projectID, id string) ([]projectcontract.SiteResp, map[string]bool, error) {
	sites, err := ArticleSites(ctx, sitesReader, projectID)
	if err != nil || len(sites) == 0 {
		return sites, nil, err
	}
	selected := make(map[string]bool, len(sites))
	for _, site := range sites {
		selected[site.ID] = id == "" && site.IsDefault
	}
	if id != "" {
		if targets == nil {
			// 站点选择和投放编辑相互独立。缺投放读口时仍可选择布局站点。
			return sites, nil, nil
		}
		ids, err := targets.ListTargetSiteIDsByEntity(ctx, projectID, contentcontract.EntityTypeArticle, id)
		if err != nil {
			return nil, nil, err
		}
		for _, sid := range utils.MergeTrimmed("", ids) {
			if _, ok := selected[sid]; !ok {
				return nil, nil, contentenums.Err(contentenums.PublishErrUnavailable)
			}
			selected[sid] = true
		}
	}
	return sites, selected, nil
}

func ArticlePreviewURL(categorySlug, slug string) string {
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

func ArticleStalePages(res *pagecontract.StalePageListResp, limit int) *contentdto.StalePagesDrawerResp {
	rows := make([]contentdto.StalePageRowResp, 0, len(res.Pages))

	projects := make(map[string]struct{}, 2)
	for i := range res.Pages {
		projects[res.Pages[i].ProjectID] = struct{}{}
		rows = append(rows, contentdto.StalePageRowResp{
			ID:          res.Pages[i].ID,
			Path:        res.Pages[i].Path,
			ProjectID:   res.Pages[i].ProjectID,
			ProjectName: res.Pages[i].ProjectName,

			Published: res.Pages[i].Published,

			RebuildFailure: rebuildFailureViewOf(res.Pages[i].RebuildFailedStage, res.Pages[i].RebuildFailedAt),
		})
	}
	return &contentdto.StalePagesDrawerResp{
		Rows: rows, Total: res.Total, Truncated: res.Truncated,
		Limit: limit, MultiProject: len(projects) > 1,
	}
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
func normalizeArticleFilter(q *contentdto.ArticleListQuery) {
	q.ProjectID = strings.TrimSpace(q.ProjectID)
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.CategoryIDs = utils.MergeTrimmed("", q.CategoryIDs)
	q.Status = normalizeArticleStatus(q.Status)
	q.DateFrom = strings.TrimSpace(q.DateFrom)
	q.DateTo = strings.TrimSpace(q.DateTo)
}
func normalizeArticleStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case contentdto.ArticleStatusPublished:
		return contentdto.ArticleStatusPublished
	case contentdto.ArticleStatusUnpublished:
		return contentdto.ArticleStatusUnpublished
	default:
		return ""
	}
}
