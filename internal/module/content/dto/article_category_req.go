package contentdto

import (
	"strconv"
	"strings"

	contentenums "go_wp/internal/module/content/enums"
)

// ArticleCategoryListQuery 是文章分类列表筛选查询。
type ArticleCategoryListQuery struct {
	ProjectID string `form:"projectId"`
	Keyword   string `form:"keyword"`
}

func (q *ArticleCategoryListQuery) Normalize() {
	if q == nil {
		return
	}
	q.ProjectID = strings.TrimSpace(q.ProjectID)
	q.Keyword = strings.TrimSpace(q.Keyword)
}

// ArticleCategoryIDQuery 是打开分类编辑抽屉时的定位查询。
type ArticleCategoryIDQuery struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
	ID        string `form:"id"`
	Mode      string `form:"mode"`
}

func (q *ArticleCategoryIDQuery) Normalize() {
	if q == nil {
		return
	}
	q.ProjectID = strings.TrimSpace(q.ProjectID)
	q.SiteID = strings.TrimSpace(q.SiteID)
	q.ID = strings.TrimSpace(q.ID)
	q.Mode = strings.TrimSpace(q.Mode)
}

// ArticleCategoryFormReq 是文章分类新建 / 更新表单。
type ArticleCategoryFormReq struct {
	ProjectID        string `form:"projectId"`
	SiteID           string `form:"siteId"`
	ID               string `form:"id"`
	Mode             string `form:"mode"`
	Title            string `form:"title" binding:"max=100"`
	Slug             string `form:"slug" binding:"max=120"`
	Description      string `form:"description" binding:"max=500"`
	FeaturedImage    string `form:"featuredImage"`
	FeaturedImageAlt string `form:"featuredImageAlt" binding:"max=500"`
	SortOrder        string `form:"sortOrder"`

	// ParentID 是上级分类 id：空串表示顶级分类，非空由 service 校验存在性与防环。
	ParentID string `form:"parentId"`

	// SEO 两字段留空时回退标题与简介，与文章表单同一套兜底。
	SEOTitle       string `form:"seoTitle" binding:"max=200"`
	SEODescription string `form:"seoDescription" binding:"max=500"`
}

func (r *ArticleCategoryFormReq) Normalize() {
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.SiteID = strings.TrimSpace(r.SiteID)
	r.ID = strings.TrimSpace(r.ID)
	r.Mode = strings.TrimSpace(r.Mode)
	r.Title = strings.TrimSpace(r.Title)
	r.Slug = strings.Trim(strings.TrimSpace(r.Slug), "/")
	if r.Slug == "" && r.Title != "" {
		r.Slug = DefaultSlugFromTitle(r.Title)
	}
	r.Description = strings.TrimSpace(r.Description)
	r.FeaturedImage = strings.TrimSpace(r.FeaturedImage)
	r.FeaturedImageAlt = strings.TrimSpace(r.FeaturedImageAlt)
	r.SortOrder = strings.TrimSpace(r.SortOrder)
	r.ParentID = strings.TrimSpace(r.ParentID)
	r.SEOTitle = strings.TrimSpace(r.SEOTitle)
	r.SEODescription = strings.TrimSpace(r.SEODescription)
}

// Validate 归一化表单字段并校验必填标题。
func (r *ArticleCategoryFormReq) Validate() error {
	r.Normalize()
	if r.Title == "" {
		return contentenums.Err(contentenums.ErrMissingTitle)
	}
	return nil
}

// Data 将分类表单字段投影为内容实体数据字典。
func (r *ArticleCategoryFormReq) Data() map[string]any {
	order := 0
	if r.SortOrder != "" {
		if n, err := strconv.Atoi(r.SortOrder); err == nil {
			order = n
		}
	}
	return map[string]any{
		"title":            r.Title,
		"description":      r.Description,
		"featuredImage":    r.FeaturedImage,
		"featuredImageAlt": r.FeaturedImageAlt,
		"sortOrder":        order,
		"parentId":         r.ParentID,
		"seoTitle":         firstNonEmpty(r.SEOTitle, r.Title),
		"seoDescription":   firstNonEmpty(r.SEODescription, r.Description),
	}
}

// ArticleCategoryActionReq 是文章分类单条动作表单（删除 / 发布归档 / 可视化设计 / 应用模板 / 重置）。
type ArticleCategoryActionReq struct {
	ProjectID  string `form:"projectId"`
	SiteID     string `form:"siteId"`
	ID         string `form:"id"`
	TemplateID string `form:"templateId"`
}

// Validate 修剪必填标识字段。
func (r *ArticleCategoryActionReq) Validate() error {
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.SiteID = strings.TrimSpace(r.SiteID)
	r.ID = strings.TrimSpace(r.ID)
	r.TemplateID = strings.TrimSpace(r.TemplateID)
	if r.ProjectID == "" || r.ID == "" {
		return contentenums.Err(contentenums.ErrMissingID)
	}
	return nil
}

// ArticleCategoryBulkDeleteReq 是文章分类批量删除表单。
type ArticleCategoryBulkDeleteReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
}
