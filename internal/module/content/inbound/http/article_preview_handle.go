package contenthttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	pagecontract "go_wp/internal/module/page/contract"
	pageenums "go_wp/internal/module/page/enums"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/richdoc"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	seoscore "go_wp/pkg/seo"
	"go_wp/pkg/seo/scoreview"
	"go_wp/pkg/seo/scoring"
	pageview "go_wp/pkg/view"
)

const (
	SeoScoreFragmentTemplate      = "fragments/seo_score"
	ArticleImportFragmentTemplate = "fragments/article_import"

	ArticleSeoDrawerTemplate = "admin/content/article_seo_drawer.html"

	ContentPreviewNoticeTemplate = "admin/preview_notice.html"

	ArticleImportedTemplate = "admin/content/article_imported.html"
)

type scoreView = scoreview.View

func (h *articlePageHandle) ArticleScorePanel(c *gin.Context) {
	form, err := binding.ParseForm[contentdto.ArticleFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	form.Normalize()
	pageview.RenderBare(c, SeoScoreFragmentTemplate, &SeoScoreFragmentView{
		Score: articleScoreViewOf(form.Data(), form.URL, requestScoreLang(c)),
	})
}

func (h *articlePageHandle) ArticleSeoDrawer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	id := q.ID
	if id == "" || h == nil || h.contents == nil {
		c.Status(http.StatusNotFound)
		return
	}
	got, err := h.contents.Get(c.Request.Context(), &contentdto.GetReq{ID: id})
	if err != nil {
		logger.Scene("content").With("article_id", id).Error(err, "读取文章失败（SEO 评测抽屉片段）")
		c.Status(http.StatusNotFound)
		return
	}
	item := got
	if item == nil || item.ID != id {
		c.Status(http.StatusNotFound)
		return
	}
	data := item.Data
	pageview.RenderBare(c, ArticleSeoDrawerTemplate, &ArticleSeoDrawerResp{
		Score: articleScoreViewOf(data, articlePreviewURL(articleSlugOf(item)), requestScoreLang(c)),
		IsNew: false,
	})
}

func (h *articlePageHandle) ArticlePreviewFrame(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	q, err := binding.ParseQuery[contentdto.ArticleIDQuery](c)
	if err != nil {
		q = &contentdto.ArticleIDQuery{}
	}
	q.Normalize()
	id := q.ID
	if id == "" {
		pageview.RenderBare(c, ContentPreviewNoticeTemplate, previewPlaceholderResp(c, contentenums.PreviewNeedSave, "保存这篇文章后，这里会显示它的详情页真实形态。"))
		return
	}
	if h == nil || h.instances == nil {
		pageview.RenderBare(c, ContentPreviewNoticeTemplate, previewPlaceholderResp(c, contentenums.PreviewUnavailable, "预览不可用：发布能力未装配。"))
		return
	}
	res, err := h.instances.PreviewInstance(c.Request.Context(), &presentationdto.PreviewInstanceReq{
		EntityType: articleEntityType, EntityID: id,
	})
	if err != nil {
		logger.Scene("content").With("article_id", id).Error(err, "文章详情页预览渲染失败")
		pageview.RenderBare(c, ContentPreviewNoticeTemplate, previewPlaceholderResp(c, contentenums.PreviewFailed, "预览渲染失败（多半是这部文章还没有可用的详情页模板）。"))
		return
	}
	if res == nil || strings.TrimSpace(res.HTML) == "" {
		pageview.RenderBare(c, ContentPreviewNoticeTemplate, previewPlaceholderResp(c, contentenums.PreviewEmpty, "还没有可渲染的详情页：先给 article 类型建一套内容模板。"))
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(res.HTML))
}

// previewPlaceholderResp 只交词条事实；模板按请求语言取词（见 admin/preview_notice.html）。
func previewPlaceholderResp(c *gin.Context, key, fallback string) PreviewNoticeResp {
	return PreviewNoticeResp{Key: key, Fallback: fallback, Lang: response.RequestLanguage(c)}
}

const (
	articleImportKind       = "home"
	articleImportTargetType = "none"

	articleImportPathPrefix = "/article-"
)

const (
	articleImportEmptyBodyText = contentenums.ImportErrEmptyBody
	articleImportNoProjectText = contentenums.ImportErrNoProject
	articleImportNoPathText    = contentenums.ImportErrNoPath
	articleImportNoPageText    = contentenums.ImportErrNoPageCapability
	articleImportDepsText      = contentenums.ImportErrDepsMissing
)

func articleImportTextMsg(key string) articleMsg {
	return articleMsg{Key: key, Fallback: articleFallbacks[key]}
}

type articleImportText struct{ Key, Fallback string }

type articleImportPreviewView struct {
	OK        bool
	NodeCount int

	CountText string
	Types     []articleImportTypeView
	Warnings  []articleImportWarningView
	Lossless  bool
}

type articleImportTypeView struct {
	Type string

	LabelKey      string
	LabelFallback string
	Count         int
}

type articleImportWarningView struct {
	Tag string

	ActionKey      string
	ActionFallback string

	Detail string
}

var articleComponentLabels = map[string]articleImportText{
	"core.heading":   {contentenums.ImportNodeHeading, "标题"},
	"core.text":      {contentenums.ImportNodeText, "正文"},
	"core.list":      {contentenums.ImportNodeList, "列表"},
	"core.quote":     {contentenums.ImportNodeQuote, "引用"},
	"core.image":     {contentenums.ImportNodeImage, "图片"},
	"core.divider":   {contentenums.ImportNodeDivider, "分隔线"},
	"core.table":     {contentenums.ImportNodeTable, "表格"},
	"core.container": {contentenums.ImportNodeContainer, "容器"},
}

var articleImportActionLabels = map[richdoc.WarningAction]articleImportText{
	richdoc.ActionUnwrap:      {contentenums.ImportActionUnwrap, "去壳保留内容"},
	richdoc.ActionDrop:        {contentenums.ImportActionDrop, "已丢弃"},
	richdoc.ActionTrim:        {contentenums.ImportActionTrim, "已裁剪"},
	richdoc.ActionPlaceholder: {contentenums.ImportActionPlaceholder, "占位（不可还原）"},
}

func (h *articlePageHandle) ArticleImportPreview(c *gin.Context) {
	form, err := binding.ParseForm[contentdto.ArticleImportReq](c)
	if err != nil {
		pageview.RenderBare(c, ArticleImportFragmentTemplate, &ArticleImportFragmentView{
			Preview: articleImportPreviewView{}, Err: articleImportErrMsg(c, err),
		})
		return
	}
	item, err := h.articleByID(c, form.ID)
	if err != nil {
		pageview.RenderBare(c, ArticleImportFragmentTemplate, &ArticleImportFragmentView{
			Preview: articleImportPreviewView{}, Err: articleImportErrMsg(c, err),
		})
		return
	}
	res, err := richdoc.HTMLToNodes(articleStr(item.Data, "body"))
	if err != nil {
		pageview.RenderBare(c, ArticleImportFragmentTemplate, &ArticleImportFragmentView{
			Preview: articleImportPreviewView{}, Err: articleImportErrMsg(c, err),
		})
		return
	}

	pageview.RenderBare(c, ArticleImportFragmentTemplate, &ArticleImportFragmentView{
		Preview: articleImportPreviewViewOf(c, res), Err: articleMsg{},
	})
}

func (h *articlePageHandle) ArticleImportCreate(c *gin.Context) {
	form, err := binding.ParseForm[contentdto.ArticleImportReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id, projectID, draftPath := form.ID, form.ProjectID, form.DraftPath

	if id == "" {
		articleListJump(c, false, articleMissingIDMsg)
		return
	}
	if h.pages == nil {
		articleEditJump(c, false, id, articleImportTextMsg(articleImportDepsText))
		return
	}
	if projectID == "" {
		articleEditJump(c, false, id, articleImportTextMsg(articleImportNoProjectText))
		return
	}
	if draftPath == "" {
		articleEditJump(c, false, id, articleImportTextMsg(articleImportNoPathText))
		return
	}
	item, err := h.contents.Get(c.Request.Context(), &contentdto.GetReq{ID: id})
	if err != nil {
		articleEditJump(c, false, id, articleImportErrMsg(c, err))
		return
	}
	res, err := richdoc.HTMLToNodes(articleStr(item.Data, "body"))
	if err != nil {
		articleEditJump(c, false, id, articleImportErrMsg(c, err))
		return
	}
	if len(res.Nodes) == 0 {
		articleEditJump(c, false, id, articleImportTextMsg(articleImportEmptyBodyText))
		return
	}
	doc, err := articleImportDocument(item.Data, res.Nodes)
	if err != nil {
		articleEditJump(c, false, id, articleImportErrMsg(c, err))
		return
	}
	page, err := h.pages.Create(c.Request.Context(), &pagecontract.CreateReq{
		ProjectID:         projectID,
		Kind:              articleImportKind,
		ContentTargetType: articleImportTargetType,
		DraftPath:         draftPath,
		DraftDocument:     doc,
	})
	if err != nil {
		articleEditJump(c, false, id, articleImportErrMsg(c, err))
		return
	}

	// 成功给业务结论片段：目标链接由实体事实生成，导航由发起表单声明的选择器执行；
	// 后端不发 302（界面导航只由发起模板的 data-write-nav 决定）。
	c.Header("Cache-Control", "no-store")
	pageview.RenderFragment(c, ArticleImportedTemplate, articleImportedView{PageID: page.ID})
}

// articleImportedView 是导入成功的结论事实：只带新页面 id，链接由 Jet 生成。
type articleImportedView struct {
	PageID string
}

func (h *articlePageHandle) articleByID(c *gin.Context, id string) (*contentdto.ContentResp, error) {
	if id == "" {
		return nil, errArticleIDMissing
	}
	return h.contents.Get(c.Request.Context(), &contentdto.GetReq{ID: id})
}

var errArticleIDMissing = &articleImportError{text: articleMissingIDText}

type articleImportError struct{ text string }

func (e *articleImportError) Error() string { return e.text }

func articleImportDocument(data map[string]any, nodes []*core.Node) (json.RawMessage, error) {
	seo := map[string]any{"schemaType": "article"}
	if v := articleStr(data, "title"); v != "" {
		seo["title"] = v
	}
	if v := articleStr(data, "excerpt"); v != "" {
		seo["description"] = v
	}
	if v := articleStr(data, "focusKeyword"); v != "" {
		seo["focusKeyword"] = v
	}
	doc := map[string]any{
		"settings": map[string]any{

			"layout": map[string]any{"mode": "full"},
			"seo":    seo,
		},
		"root": nodes,
	}
	return json.Marshal(doc)
}

func articleImportPreviewViewOf(c *gin.Context, res *richdoc.Result) articleImportPreviewView {
	if res == nil {
		return articleImportPreviewView{}
	}
	counts := map[string]int{}
	order := make([]string, 0, len(res.Nodes))
	for _, n := range res.Nodes {
		if n == nil {
			continue
		}
		if _, seen := counts[n.Type]; !seen {
			order = append(order, n.Type)
		}
		counts[n.Type]++
	}
	view := articleImportPreviewView{
		OK:        true,
		NodeCount: len(res.Nodes),
		// 已登记例外：CountText 的具名占位符 {count} 在模板 tf（%s）里无法表达，
		// 中英语序也不同；与 fragments/article_import.html 文件头记录的是同一处。
		CountText: response.FillText(c, contentenums.ImportResultCount,
			"转换结果：{count} 个组件", map[string]string{"count": strconv.Itoa(len(res.Nodes))}),
		Lossless: len(res.Warnings) == 0,
		Types:    make([]articleImportTypeView, 0, len(order)),
		Warnings: make([]articleImportWarningView, 0, len(res.Warnings)),
	}
	for _, t := range order {

		labelKey, labelFallback := "", t
		if item, ok := articleComponentLabels[t]; ok {
			labelKey, labelFallback = item.Key, item.Fallback
		}
		view.Types = append(view.Types, articleImportTypeView{
			Type: t, LabelKey: labelKey, LabelFallback: labelFallback, Count: counts[t],
		})
	}
	for _, w := range res.Warnings {
		actionKey, actionFallback := "", string(w.Action)
		if item, ok := articleImportActionLabels[w.Action]; ok {
			actionKey, actionFallback = item.Key, item.Fallback
		}
		view.Warnings = append(view.Warnings, articleImportWarningView{
			Tag: w.Tag, ActionKey: actionKey, ActionFallback: actionFallback, Detail: w.Detail,
		})
	}
	return view
}

func articleImportErrMsg(c *gin.Context, err error) articleMsg {
	return articleErrMsgOf(c, articleImportFallbacks, err)
}

var articleImportFallbacks = map[string]string{
	pageenums.ErrInvalidParam:    "提交的信息不完整，请检查工程与页面路径后重试。",
	pageenums.ErrProjectNotFound: "选择的站点工程不存在，请刷新页面后重试。",
	pageenums.ErrInvalidKind:     "页面类型与内容目标不匹配（导入用的是普通页面类型），这是程序错误，请联系管理员。",
	pageenums.ErrInvalidDocument: "生成的页面草稿不合法，请联系管理员（这是导入器的缺陷）。",
	pageenums.ErrInvalidPath:     "页面路径不合法：只能包含字母、数字、连字符与斜杠。",
	pageenums.ErrPathOccupied:    "这个页面路径已经被占用了，换一个（例如在末尾加 -2）。",
}

func articleImportBlockView(h *articlePageHandle, item *contentdto.ContentResp, id string,
	projectOptions []OptionResp) ArticleImportBlockResp {
	if id == "" {
		return articleImportUnavailable(articleMsg{Key: contentenums.ImportHintSaveFirst, Fallback: "先保存这篇文章，再回来把它导入画布。"})
	}
	if h == nil || h.pages == nil {
		return articleImportUnavailable(articleImportTextMsg(articleImportDepsText))
	}
	if len(projectOptions) == 0 {
		return articleImportUnavailable(articleMsg{Key: contentenums.ImportHintNoProject, Fallback: "还没有站点工程：先在「页面」里建一个工程，导入需要知道页面挂到哪个站。"})
	}

	slug := articleSlugOf(item)
	defaultPath := articleImportPathPrefix + "new"
	if slug != "" {
		defaultPath = articleImportPathPrefix + slug
	}
	return ArticleImportBlockResp{
		ImportAvailable:     true,
		ImportProjects:      projectOptions,
		ImportDefaultPath:   defaultPath,
		ImportHasPublished:  articleStr(itemData(item), "body") != "",
		ImportPreviewTarget: "#article-import-result",
	}
}

func articleImportUnavailable(hint articleMsg) ArticleImportBlockResp {

	return ArticleImportBlockResp{ImportHint: hint}
}

func itemData(item *contentdto.ContentResp) map[string]any {
	if item == nil || item.Data == nil {
		return map[string]any{}
	}
	return item.Data
}

func scoreViewFromResult(res *scoring.Result, _ ...func(key, fallback string) string) scoreView {
	return scoreview.Of(res)
}

func articleScoreViewOf(data map[string]any, articleURL, lang string,
	_ ...func(key, fallback string) string) scoreView {
	sv := scoreViewFromResult(seoscore.ScoreArticle(data, articleURL, lang))
	if !sv.OK {
		return sv
	}

	sv.SerpTitle = articleStr(data, "title")
	sv.HasSerpTitle = strings.TrimSpace(sv.SerpTitle) != ""
	sv.SerpDesc = articleStr(data, "excerpt")
	sv.HasSerpDesc = strings.TrimSpace(sv.SerpDesc) != ""
	sv.SerpURL = articleURL
	if strings.TrimSpace(sv.SerpURL) == "" {
		sv.SerpURL = articleBlogPathPrefix + "example"
	}
	sv.HasSerpURL = true
	return sv
}

type SeoScoreFragmentView struct {
	Score any
}

type ArticleImportFragmentView struct {
	Preview any

	Err any
}

type ArticleSeoDrawerResp struct {
	Score any
	IsNew bool
}

type ArticleImportBlockResp struct {
	ImportAvailable     bool
	ImportHint          any
	ImportProjects      []OptionResp
	ImportDefaultPath   string
	ImportHasPublished  bool
	ImportPreviewTarget string
}

type PreviewNoticeResp struct {
	Key      string
	Fallback string
	Lang     string
}
