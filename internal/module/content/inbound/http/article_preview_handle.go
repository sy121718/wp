package contenthttp

import (
	"net/http"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/seo/scoreview"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

const (
	SeoScoreFragmentTemplate      = "fragments/seo_score"
	ArticleImportFragmentTemplate = "fragments/article_import"

	ArticleSeoDrawerTemplate = "admin/content/drawers/article_seo_drawer.html"

	ContentPreviewNoticeTemplate = "admin/preview_notice.html"

	ArticleImportedTemplate = "admin/content/components/article_imported.html"
)

type scoreView = scoreview.View

func (h *Handle) ArticleScorePanel(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleFormReq](c)
	if err != nil {
		return nil, err
	}
	form.Normalize()
	return c.Fragment(SeoScoreFragmentTemplate, &contentdto.SeoScoreFragmentView{
		Score: contentservice.ArticleScore(form.Data(), form.URL, response.RequestLanguage(c)),
	}), nil
}

func (h *Handle) ArticleSeoDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	q, err := binding.Query[contentdto.ArticleIDQuery](c)
	if err != nil {
		return nil, err
	}
	q.Normalize()
	if q.ID == "" || h == nil || h.svc == nil {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrInvalidParam), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	if q.ProjectID == "" {
		q.ProjectID, _, err = contentservice.ArticleProjects(ctx, h.projects, "")
		if err != nil {
			return nil, err
		}
	}
	item, err := contentservice.ArticleByID(ctx, h.svc, q.ProjectID, q.ID)
	if err != nil {
		return nil, err
	}
	data := item.Data
	return c.Fragment(ArticleSeoDrawerTemplate, &contentdto.ArticleSeoDrawerResp{
		Score: contentservice.ArticleScore(data, contentservice.ArticlePreviewURL("", item.Slug), response.RequestLanguage(c)),
		IsNew: false,
	}), nil
}

func (h *Handle) ArticlePreviewFrame(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")

	q, err := binding.Query[contentdto.ArticleIDQuery](c)
	if err != nil {
		return nil, err
	}
	q.Normalize()
	id := q.ID
	if id == "" {
		return c.BareView(ContentPreviewNoticeTemplate, contentdto.PreviewNoticeResp{Key: contentenums.PreviewNeedSave, Lang: response.RequestLanguage(c)}), nil
	}
	if h == nil || h.publishInstances == nil {
		return c.BareView(ContentPreviewNoticeTemplate, contentdto.PreviewNoticeResp{Key: contentenums.PreviewUnavailable, Lang: response.RequestLanguage(c)}), nil
	}
	res, err := h.publishInstances.PreviewInstance(c.Request().Context(), &presentationdto.PreviewInstanceReq{
		EntityType: articleEntityType, EntityID: id, ProjectID: q.ProjectID,
	})
	if err != nil {
		logger.Scene("content").With("article_id", id).Error(err, "文章详情页预览渲染失败")
		return c.BareView(ContentPreviewNoticeTemplate, contentdto.PreviewNoticeResp{Key: contentenums.PreviewFailed, Lang: response.RequestLanguage(c)}), nil
	}
	if res == nil || strings.TrimSpace(res.HTML) == "" {
		return c.BareView(ContentPreviewNoticeTemplate, contentdto.PreviewNoticeResp{Key: contentenums.PreviewEmpty, Lang: response.RequestLanguage(c)}), nil
	}

	return web.Bytes("text/html; charset=utf-8", []byte(utils.StripHTMLRuntimeTags(res.HTML))), nil
}

func (h *Handle) ArticleImportPreview(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	item, err := contentservice.ArticleByID(c.Request().Context(), h.svc, form.ProjectID, form.ID)
	if err != nil {
		return nil, err
	}
	preview, err := contentservice.ArticleImportPreview(item.Data)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleImportFragmentTemplate, preview), nil
}

func (h *Handle) ArticleImportCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleImportReq](c)
	if err != nil {
		return nil, err
	}
	if h.pages == nil || h.sites == nil {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ImportErrDepsMissing), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	item, err := contentservice.ArticleByID(ctx, h.svc, form.ProjectID, form.ID)
	if err != nil {
		return nil, err
	}
	draft, err := contentservice.ArticlePageDraft(ctx, h.sites, item, form)
	if err != nil {
		return nil, err
	}
	page, err := h.pages.Create(ctx, draft)
	if err != nil {
		return nil, err
	}
	c.SetHeader("Cache-Control", "no-store")
	return c.Fragment(ArticleImportedTemplate, contentdto.ArticleImportedView{PageID: page.ID}), nil
}
