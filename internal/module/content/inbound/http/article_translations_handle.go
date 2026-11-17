package contenthttp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const ArticleTranslationsTemplate = "admin/content/article_translations.html"

type articleTranslationRow struct {
	Context string
	Field   string

	FieldKey      string
	FieldFallback string
	Source        string
	SourceHash    string
	Target        string
	Engine        string
	Translated    bool

	Rich bool
}

type articleTranslationGroup struct {
	Key        string
	EntityType string
	EntityID   string
	Title      string
	Subtitle   string
	Rows       []articleTranslationRow
}

type articleTranslationHandle struct {
	contents contentcontract.ContentService
	writer   *i18n.ContentWriter
}

// NewArticleTranslationHandle 构造文章译文页 Handle：译文写入器可为 nil（只读与管理照常）。
func NewArticleTranslationHandle(contents contentcontract.ContentService,
	writer *i18n.ContentWriter) *articleTranslationHandle {
	return &articleTranslationHandle{contents: contents, writer: writer}
}

var articleFieldLabel = map[string]articleTranslationText{
	"title":   {contentenums.TranslationsFieldTitle, "标题"},
	"body":    {contentenums.TranslationsFieldBody, "正文"},
	"excerpt": {contentenums.TranslationsFieldExcerpt, "摘要"},
}

type articleTranslationText struct{ Key, Fallback string }

func articleTranslationTextField(field string) (key, fallback string) {
	if item, ok := articleFieldLabel[field]; ok {
		return item.Key, item.Fallback
	}
	return "", field
}

func (h *articleTranslationHandle) ArticleTranslations(c *gin.Context) {
	data := h.build(c, translationsQuery(c))
	pageview.RenderPage(c, ArticleTranslationsTemplate, data)
}

// translationsQuery 读译文的取数参数（筛选 / 分页）；POST 时先看表单里的预置值。
func translationsQuery(c *gin.Context) *contentdto.ArticleTranslationsSaveReq {
	req, err := binding.ParseForm[contentdto.ArticleTranslationsSaveReq](c)
	if err != nil || c.Request.Method != http.MethodPost {
		q, qerr := binding.ParseQuery[contentdto.ArticleTranslationsQuery](c)
		if qerr != nil {
			q = &contentdto.ArticleTranslationsQuery{}
		}
		q.Normalize()
		return &contentdto.ArticleTranslationsSaveReq{
			Lang:    q.Lang,
			Project: q.Project,
			Keyword: q.Keyword,
			Page:    strconv.Itoa(q.Page),
			Limit:   strconv.Itoa(q.Limit),
		}
	}
	req.Normalize()
	return req
}

func (h *articleTranslationHandle) SaveArticleTranslations(c *gin.Context) {
	ctx := c.Request.Context()
	req, err := binding.ParseForm[contentdto.ArticleTranslationsSaveReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	req.Normalize()
	lang, projectID, keyword := req.Lang, req.Project, req.Keyword
	page, _ := strconv.Atoi(req.Page)
	data := h.build(c, req)

	if page != data.Page || req.Limit != strconv.Itoa(data.Limit) {
		data.Errors = []articleMsg{articleTranslationMsg(contentenums.TranslationsErrPageChanged, "列表页码已变化，请刷新后重试")}
		pageview.RenderPage(c, ArticleTranslationsTemplate, data)
		return
	}

	contexts := req.RowContext
	hashes := req.RowHash
	targets := req.RowTarget
	if len(contexts) != len(hashes) || len(contexts) != len(targets) {
		data.Errors = []articleMsg{articleTranslationMsg(contentenums.TranslationsErrRowCountMismatch, "提交的行数不一致，请刷新后重试")}
		pageview.RenderPage(c, ArticleTranslationsTemplate, data)
		return
	}
	if h.writer == nil {
		data.Errors = []articleMsg{articleTranslationMsg(contentenums.TranslationsErrStorageUnavailable, "译文存储不可用")}
		pageview.RenderPage(c, ArticleTranslationsTemplate, data)
		return
	}

	var rowErrors []articleMsg
	items := make([]i18n.ContentWriteItem, 0, len(contexts))
	keys := make([]string, 0, len(contexts))
	queued := map[string]bool{}
	for i := range contexts {
		contextName := strings.TrimSpace(contexts[i])
		source, ok := data.sourceOf(contextName, hashes[i])
		if !ok {
			rowErrors = append(rowErrors, articleTranslationFilled(c,
				contentenums.TranslationsErrSourceChanged, "{context}：原文已变化，请刷新后重试",
				map[string]string{"context": contextName}))
			continue
		}
		target := strings.TrimSpace(targets[i])
		if target == "" {
			continue
		}
		key := i18n.ContentIndexKey(source.SourceHash, contextName)
		if queued[key] {
			continue
		}
		queued[key] = true
		if verr := validateArticleTarget(contextName, source, target); verr != "" {

			rowErrors = append(rowErrors, articleTranslationFilled(c, verr, articleTranslationFallbacks[verr],
				map[string]string{"context": contextName}))
			continue
		}
		items = append(items, i18n.ContentWriteItem{
			SourceHash: source.SourceHash, Context: contextName, Lang: lang,
			SourceText: source.Source, TargetText: target, Engine: i18n.ContentEngineManual,
		})
		keys = append(keys, key)
	}
	if len(rowErrors) > 0 {
		data.Errors = rowErrors
		pageview.RenderPage(c, ArticleTranslationsTemplate, data)
		return
	}
	if len(items) == 0 {
		articleTranslationDone(c, projectID, lang, keyword, data.Page, data.Limit, 0)
		return
	}

	hashesAll := make([]string, 0, len(items))
	for _, it := range items {
		hashesAll = append(hashesAll, it.SourceHash)
	}
	before, berr := h.writer.LoadDetails(ctx, lang, hashesAll)
	if berr != nil {
		logger.Scene("content").With("lang", lang).Error(berr, "读取现有文章译文失败，按全部变更处理")
		before = map[string]i18n.ContentTargetInfo{}
	}
	pending := make([]i18n.ContentWriteItem, 0, len(items))
	changed := make([]string, 0, len(items))
	for i, item := range items {
		prev := before[keys[i]]
		if prev.TargetText == item.TargetText && prev.Engine == i18n.ContentEngineManual {
			continue
		}
		pending = append(pending, item)
		changed = append(changed, keys[i])
	}
	written := 0
	if len(pending) > 0 {
		var uerr error
		written, uerr = h.writer.Upsert(ctx, pending)
		if uerr != nil {
			logger.Scene("content").
				With("lang", lang).
				With("user_id", builtin.CurrentUserID(c)).
				Error(uerr, "写入文章译文失败")

			data.Errors = []articleMsg{articleTranslationFilled(c,
				contentenums.TranslationsErrSaveFailed, "保存失败：{detail}",
				map[string]string{"detail": response.MsgText(c, articleErrMsgQuiet(c, uerr))})}
			pageview.RenderPage(c, ArticleTranslationsTemplate, data)
			return
		}
	}
	articleTranslationDone(c, projectID, lang, keyword, data.Page, data.Limit, written)
}

func articleTranslationMsg(key, fallback string) articleMsg {
	return articleMsg{Key: key, Fallback: fallback}
}

// articleTranslationFilled 组装一条**已填好具名参数**的消息事实。
//
// 已登记例外：这几条词条用 `{detail}` / `{count}` 具名占位符，而模板注入的 tf 只支持 %s；
// 换占位符要改写已 seed 的词条，中英语序也不同。与 fragments/article_import.html 的
// CountText 是同一类（见该片段文件头）。其余消息一律只交 key + 兜底。
func articleTranslationFilled(c *gin.Context, key, fallback string, params map[string]string) articleMsg {
	return articleMsg{Fallback: response.FillText(c, key, fallback, params)}
}

func articleErrFilled(c *gin.Context, key, fallback string, err error) articleMsg {
	return articleTranslationFilled(c, key, fallback,
		map[string]string{"detail": response.MsgText(c, articleErrMsgQuiet(c, err))})
}

func articleTranslationDone(c *gin.Context, projectID, lang, keyword string, page, limit, written int) {
	var msg articleMsg
	if written > 0 {
		msg = articleTranslationFilled(c,
			contentenums.TranslationsSaved, "已保存 {count} 条译文（下次构建生效）。",
			map[string]string{"count": strconv.Itoa(written)})
	} else {
		msg = articleTranslationMsg(contentenums.TranslationsSavedNone, "没有需要写入的变化。")
	}
	articlePageJump(c, true, msg,
		articleTranslationLocation(projectID, lang, keyword, page, limit),
		articleMsg{Key: contentenums.TranslationsHeading, Fallback: "文章翻译"})
}

type articleTranslationsData struct {
	Title      string
	Menu       string
	Lang       string
	Keyword    string
	Page       int
	Limit      int
	ProjectID  string
	HasData    bool
	Pagination pagination.Page
	Langs      []translationLangOption
	Groups     []articleTranslationGroup
	RowCount   int
	Done       int
	Total      int
	Saved      bool
	SavedNote  string
	Errors     []articleMsg
}

func (d *articleTranslationsData) sourceOf(contextName, hash string) (articleTranslationRow, bool) {
	for _, g := range d.Groups {
		for _, r := range g.Rows {
			if r.Context == contextName && r.SourceHash == hash {
				return r, true
			}
		}
	}
	return articleTranslationRow{}, false
}

var articleTranslationFallbacks = map[string]string{
	contentenums.TranslationsErrContextInvalid:  "语境非法：不是文章的可翻译字段",
	contentenums.TranslationsErrNotTranslatable: "原文不参与翻译（空串、纯数字或纯符号）",
	contentenums.TranslationsErrRichMismatch:    "正文译文的形态与原文不一致：原文含 HTML 标签时译文也必须含标签",
}

func validateArticleTarget(contextName string, source articleTranslationRow, target string) string {
	entityType, field, ok := i18n.ParseContentContext(contextName)
	if !ok || !contentcontract.IsTranslatableField(entityType, field) {
		return contentenums.TranslationsErrContextInvalid
	}
	if !i18n.ShouldTranslateContent(source.Source) {
		return contentenums.TranslationsErrNotTranslatable
	}
	if source.Rich && hasMarkup(source.Source) != hasMarkup(target) {
		return contentenums.TranslationsErrRichMismatch
	}
	return ""
}

func articleTranslationLocation(projectID, lang, keyword string, page, limit int) string {
	q := url.Values{"lang": {lang}}
	if projectID != "" {
		q.Set("project", projectID)
	}
	if keyword != "" {
		q.Set("keyword", keyword)
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if limit != 20 {
		q.Set("limit", strconv.Itoa(limit))
	}
	return "/admin/articles/translations?" + q.Encode()
}

func (h *articleTranslationHandle) build(c *gin.Context, req *contentdto.ArticleTranslationsSaveReq) *articleTranslationsData {
	ctx := c.Request.Context()
	lang, projectID, keyword := req.Lang, req.Project, req.Keyword
	page, _ := strconv.Atoi(req.Page)
	limit, _ := strconv.Atoi(req.Limit)
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if page < 1 {
		page = 1
	}
	data := &articleTranslationsData{
		Title: contentenums.TranslationsHeading, Menu: "article-translations", Lang: lang,
		Keyword: keyword, Page: page, Limit: limit, ProjectID: projectID,
		Groups: []articleTranslationGroup{},
	}
	for _, code := range i18n.AvailableLangs() {
		data.Langs = append(data.Langs, translationLangOption{Code: code, Label: code, Active: code == lang})
	}
	if lang == "" {
		return data
	}
	if h.contents == nil {
		data.Errors = []articleMsg{articleTranslationMsg(contentenums.TranslationsErrDepsMissing, "内容模块未装配")}
		return data
	}
	filter := &contentdto.ListReq{EntityType: "article", Keyword: keyword}
	total, err := h.contents.Count(ctx, filter)
	if err != nil {
		data.Errors = []articleMsg{articleErrFilled(c,
			contentenums.TranslationsErrCountFailed, "读取文章总数失败：{detail}", err)}
		return data
	}
	data.HasData = total > 0
	if keyword != "" && total == 0 {

		unfiltered, countErr := h.contents.Count(ctx, &contentdto.ListReq{EntityType: "article"})
		if countErr != nil {
			data.Errors = []articleMsg{articleErrFilled(c,
				contentenums.TranslationsErrCountFailed, "读取文章总数失败：{detail}", countErr)}
			return data
		}
		data.HasData = unfiltered > 0
	}
	page = articleClampPage(page, limit, total)
	data.Page = page
	filter.Limit, filter.Offset = limit, (page-1)*limit
	list, err := h.contents.List(ctx, filter)
	if err != nil {

		data.Errors = []articleMsg{articleErrFilled(c,
			contentenums.TranslationsErrListFailed, "读取文章列表失败：{detail}", err)}
		return data
	}
	pg := pagination.Page{Total: total, Page: page, Limit: limit}

	pg.Base = reqparams.FilterBaseURL("/admin/articles/translations", map[string]string{
		"lang": lang, "project": projectID, "keyword": keyword, "limit": strconv.Itoa(limit),
	})
	data.Pagination = pg
	fields := contentcontract.TranslatableFields("article")

	type rowRef struct {
		groupIdx int
		rowIdx   int
		hash     string
		context  string
	}
	var refs []rowRef
	groups := make([]articleTranslationGroup, 0, len(list))
	for _, item := range list {
		group := articleTranslationGroup{
			Key: item.ID, EntityType: "article", EntityID: item.ID,
			Subtitle: item.Slug, Rows: []articleTranslationRow{},
		}
		if t, ok := item.Data["title"].(string); ok {
			group.Title = t
		}
		for _, f := range fields {
			src, ok := item.Data[f].(string)
			if !ok || !i18n.ShouldTranslateContent(src) {
				continue
			}
			contextName := i18n.ContentContext("article", f)
			h := i18n.ContentHash(src)
			refs = append(refs, rowRef{
				groupIdx: len(groups), rowIdx: len(group.Rows), hash: h, context: contextName,
			})
			fieldKey, fieldFallback := articleTranslationTextField(f)
			group.Rows = append(group.Rows, articleTranslationRow{
				Context: contextName, Field: f, FieldKey: fieldKey, FieldFallback: fieldFallback,
				Source: src, SourceHash: h, Rich: f == "body",
			})
		}
		data.RowCount += len(group.Rows)
		data.Total++
		groups = append(groups, group)
	}
	data.Groups = groups

	if h.writer != nil && len(refs) > 0 {
		hashes := make([]string, 0, len(refs))
		for _, r := range refs {
			hashes = append(hashes, r.hash)
		}
		targets, lerr := h.writer.LoadTargets(ctx, lang, hashes)
		if lerr != nil {
			logger.Scene("content").With("lang", lang).Error(lerr, "读取现有文章译文失败")
		} else {
			for _, r := range refs {
				if t, ok := targets[i18n.ContentIndexKey(r.hash, r.context)]; ok && t != "" {
					data.Groups[r.groupIdx].Rows[r.rowIdx].Target = t
					data.Groups[r.groupIdx].Rows[r.rowIdx].Translated = true
					data.Done++
				}
			}
		}
	}
	return data
}

func hasMarkup(s string) bool {
	return strings.Contains(s, "<") && strings.Contains(s, ">")
}
