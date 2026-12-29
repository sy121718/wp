package contentdto

import (
	"strings"
	"unicode"

	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/richtext"
	"go_wp/pkg/seo"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/bulkids"
)

// ArticleFormReq 是文章新建 / 更新的表单；主关键词由标题与正文自动推导。
//
// 字段名与模板控件逐字一致；正文在绑定后过富文本白名单，其余字段去首尾空白。
// 放在 DTO 里而不是控制器里：同一条表单会被新建、更新与 SEO 评分三个端点复用，
// 清洗与取值的口径只能有一份。
type ArticleFormReq struct {
	// ProjectID 决定文章归属的工程：contents 是工程隔离表，
	// 写入口必须显式给出，不从会话或全局当前工程推断。
	ProjectID        string   `form:"projectId"`
	ID               string   `form:"id"`
	Slug             string   `form:"slug"`
	Title            string   `form:"title"`
	Category         string   `form:"category" binding:"max=100"`
	CategoryID       string   `form:"categoryId"`
	CategoryIDs      []string `form:"categoryIds"`
	CategorySlug     string   `form:"categorySlug"`
	Categories       []string `form:"-"`
	CategorySlugs    []string `form:"-"`
	Body             string   `form:"body"`
	BodyMode         string   `form:"bodyMode"`
	BodyBlockID      string   `form:"bodyBlockId"`
	OpenVisual       string   `form:"openVisual"`
	Excerpt          string   `form:"excerpt"`
	FeaturedImage    string   `form:"featuredImage"`
	FeaturedImageAlt string   `form:"featuredImageAlt" binding:"max=500"`

	// SEO 三项是编辑者显式填写的搜索展示字段：留空才回退标题 / 摘要 / 自动关键词，
	// 不再把标题与摘要当作「SEO 字段」重复写死。
	SEOTitle       string `form:"seoTitle" binding:"max=200"`
	SEODescription string `form:"seoDescription" binding:"max=500"`
	FocusKeyword   string `form:"focusKeyword" binding:"max=100"`

	// 公开署名与日期独立于记录时间和发布排期。缺省保留旧值，显式空串清除。
	Author      *string `form:"author" binding:"omitempty,max=200"`
	PublishedAt *string `form:"publishedAt" binding:"omitempty,max=35"`
	ModifiedAt  *string `form:"updatedAt" binding:"omitempty,max=35"`

	// URL 只被 SEO 评分端点读取（评分看的是「文章挂在哪个路径」）。
	URL string `form:"url"`

	// TargetSiteIDs / TargetSitesPresent 用于区分「表单未带投放区」与「用户主动取消全部投放」。
	TargetSiteIDs      []string `form:"targetSiteIds"`
	TargetSitesPresent string   `form:"targetSitesPresent"`
}

// DefaultSlugFromTitle 把文章标题归一为默认路径（slug）：去首尾空白与斜杠，
// 空白与标点折叠为连字符，保留 Unicode 字母数字（含中文）。
func DefaultSlugFromTitle(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	lastDash := true
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			lastDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r) || r == '/':
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "article"
	}
	return out
}

// Normalize 统一清洗正文并去掉其余字段的首尾空白；路径留空时默认按标题生成。
func (r *ArticleFormReq) Normalize() {
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.ID = strings.TrimSpace(r.ID)
	r.Title = strings.TrimSpace(r.Title)
	r.Slug = strings.Trim(strings.TrimSpace(r.Slug), "/")
	if r.Slug == "" && r.Title != "" {
		r.Slug = DefaultSlugFromTitle(r.Title)
	}
	r.Category = strings.TrimSpace(r.Category)
	r.CategoryID = strings.TrimSpace(r.CategoryID)
	r.CategorySlug = strings.TrimSpace(r.CategorySlug)
	r.CategoryIDs = utils.MergeTrimmed("", r.CategoryIDs)
	if len(r.CategoryIDs) == 0 && r.CategoryID != "" {
		r.CategoryIDs = []string{r.CategoryID}
	}
	r.Body = richtext.SanitizeRichHTML(r.Body)
	if strings.TrimSpace(r.BodyMode) == "visual" {
		r.BodyMode = "visual"
	} else {
		r.BodyMode = "rich"
	}
	r.BodyBlockID = strings.TrimSpace(r.BodyBlockID)
	r.OpenVisual = strings.TrimSpace(r.OpenVisual)
	r.Excerpt = strings.TrimSpace(r.Excerpt)
	r.FeaturedImage = strings.TrimSpace(r.FeaturedImage)
	r.FeaturedImageAlt = strings.TrimSpace(r.FeaturedImageAlt)
	r.SEOTitle = strings.TrimSpace(r.SEOTitle)
	r.SEODescription = strings.TrimSpace(r.SEODescription)
	r.FocusKeyword = strings.TrimSpace(r.FocusKeyword)
	r.URL = strings.TrimSpace(r.URL)
	r.TargetSiteIDs = utils.MergeTrimmed("", r.TargetSiteIDs)
	r.TargetSitesPresent = strings.TrimSpace(r.TargetSitesPresent)
}

// Data 把表单投影成内容实体的数据字段。
func (r *ArticleFormReq) Data() map[string]any {
	out := map[string]any{
		"title":            r.Title,
		"category":         r.Category,
		"categoryId":       r.CategoryID,
		"categorySlug":     r.CategorySlug,
		"categories":       r.Categories,
		"categoryIds":      r.CategoryIDs,
		"categorySlugs":    r.CategorySlugs,
		"body":             r.Body,
		"excerpt":          r.Excerpt,
		"featuredImage":    r.FeaturedImage,
		"featuredImageAlt": r.FeaturedImageAlt,
		"seoTitle":         utils.FirstNonEmpty(r.SEOTitle, r.Title),
		"seoDescription":   utils.FirstNonEmpty(r.SEODescription, r.Excerpt),
		"focusKeyword":     utils.FirstNonEmpty(r.FocusKeyword, seo.AutoFocusKeyword(r.Title, r.Body)),
	}
	if r.BodyMode != "" {
		out["bodyMode"] = r.BodyMode
	}
	if r.BodyBlockID != "" {
		out["bodyBlockId"] = r.BodyBlockID
	}
	if r.Author != nil {
		out["author"] = strings.TrimSpace(*r.Author)
	}
	if r.PublishedAt != nil {
		out["publishedAt"] = strings.TrimSpace(*r.PublishedAt)
	}
	if r.ModifiedAt != nil {
		out["updatedAt"] = strings.TrimSpace(*r.ModifiedAt)
	}
	return out
}

// ArticleVisualBodyReq 是「用可视化编辑本文正文」的表单。
type ArticleVisualBodyReq struct {
	ID        string `form:"id"`
	ProjectID string `form:"projectId"`
}

// Validate 修剪并校验必填标识。
func (r *ArticleVisualBodyReq) Validate() error {
	r.ID = strings.TrimSpace(r.ID)
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	if r.ID == "" || r.ProjectID == "" {
		return contentenums.Err(contentenums.ErrMissingID)
	}
	return nil
}

// ArticleBodyModeReq 是切换文章正文编辑模式（rich / visual）的表单。
type ArticleBodyModeReq struct {
	ID        string `form:"id"`
	ProjectID string `form:"projectId"`
	BodyMode  string `form:"bodyMode"`
}

// Validate 修剪并校验必填标识与合法模式值。
func (r *ArticleBodyModeReq) Validate() error {
	r.ID = strings.TrimSpace(r.ID)
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.BodyMode = strings.TrimSpace(r.BodyMode)
	if r.ID == "" || r.ProjectID == "" || (r.BodyMode != "rich" && r.BodyMode != "visual") {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	return nil
}

// ArticleRebuildReq 在指定工程重新发布文章，不改变其他工程的副本。
type ArticleRebuildReq struct {
	ID        string `form:"id" binding:"required"`
	ProjectID string `form:"projectId" binding:"required"`
	SiteID    string `form:"siteId"`
}

// ArticleDeleteReq 是单条删除表单。
type ArticleDeleteReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id"`
}

// ArticleBulkDeleteReq 是文章批量删除表单：ids 按真实字段重复提交。
type ArticleBulkDeleteReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
}

// NormalizeIDs 校验并归一化待批量处理的文章 ID 列表。
func (r *ArticleBulkDeleteReq) NormalizeIDs() ([]string, error) {
	return bulkids.Normalize(r.IDs)
}

// ArticleBulkCategoryReq 是文章批量改分类表单（categoryId 为空表示清空分类）。
type ArticleBulkCategoryReq struct {
	ProjectID  string   `form:"projectId"`
	IDs        []string `form:"ids"`
	CategoryID string   `form:"categoryId"`
}

// ArticleImportReq 在已保存文章的所属工程内选择目标站点。
type ArticleImportReq struct {
	ID        string `form:"id" binding:"required,uuid"`
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
	DraftPath string `form:"draftPath" binding:"required"`
}

func (r *ArticleImportReq) Validate() error {
	r.DraftPath = strings.TrimSpace(r.DraftPath)
	if r.DraftPath == "" {
		return contentenums.Err(contentenums.ImportErrNoPath)
	}
	return nil
}

// ArticleLinkReq 是内链建议的表单：当前文章、工程、主关键词与正文已用链接（每行一条）。
type ArticleLinkReq struct {
	ID           string `form:"id"`
	ProjectID    string `form:"projectId"`
	FocusKeyword string `form:"focusKeyword"`
	Linked       string `form:"linked"`
}

// Normalize 去掉短字段的首尾空白；linked 是整段文本，只在这里统一裁剪。
func (r *ArticleLinkReq) Normalize() {
	r.ID = strings.TrimSpace(r.ID)
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.Linked = strings.TrimSpace(r.Linked)
}

// ArticlePublishReq 是发布文章详情页的表单。
type ArticlePublishReq struct {
	ID         string `form:"id"`
	ProjectID  string `form:"projectId"`
	SiteID     string `form:"siteId"`
	URLPath    string `form:"urlPath"`
	TemplateID string `form:"templateId"`
}

// ArticleSwitchTemplateReq 是切换文章详情模板的表单；templateId 为空表示跟随默认模板。
type ArticleSwitchTemplateReq struct {
	ID         string `form:"id" binding:"required"`
	ProjectID  string `form:"projectId" binding:"required"`
	SiteID     string `form:"siteId"`
	TemplateID string `form:"templateId"`
}

// ArticleURLReq 是修改文章访问路径的表单。
type ArticleURLReq struct {
	ID           string `form:"id"`
	ProjectID    string `form:"projectId" binding:"required"`
	SiteID       string `form:"siteId"`
	NewPath      string `form:"newPath"`
	WithRedirect bool   `form:"withRedirect"`
}

// ArticleTranslationsSaveReq 是文章译文保存表单：上下文 / 原文哈希 / 译文三列按行重复提交。
//
// Page / Limit 保持字符串：回跳页码是「和当前页比对」的预置值，
// 非数字输入按原逻辑落到「页码已变化」的受控提示，而不是绑定失败。
type ArticleTranslationsSaveReq struct {
	Lang    string `form:"lang"`
	Project string `form:"project"`
	Keyword string `form:"keyword"`
	Page    string `form:"page"`
	Limit   string `form:"limit"`

	RowContext []string `form:"rowContext"`
	RowHash    []string `form:"rowHash"`
	RowTarget  []string `form:"rowTarget"`
}

// Normalize 只去掉列表预置项的首尾空白；语言与工程标识由调用方进一步校验。
func (r *ArticleTranslationsSaveReq) Normalize() {
	r.Lang = strings.TrimSpace(r.Lang)
	r.Project = strings.TrimSpace(r.Project)
	r.Keyword = strings.TrimSpace(r.Keyword)
	for i := range r.RowContext {
		r.RowContext[i] = strings.TrimSpace(r.RowContext[i])
	}
}
