package contenthttp

import (
	"context"
	"net/http"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// resolveSiteID 返回显式传入的 siteId；留空时回退为当前工程的默认站点。
func (h *Handle) resolveSiteID(ctx context.Context, projectID, siteID string) string {
	if s := strings.TrimSpace(siteID); s != "" {
		return s
	}
	if h == nil || h.sites == nil || strings.TrimSpace(projectID) == "" {
		return ""
	}
	defSite, err := h.sites.GetDefaultSite(ctx, projectID)
	if err != nil || defSite == nil {
		return ""
	}
	return strings.TrimSpace(defSite.ID)
}

func (h *Handle) ArticlePublish(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticlePublishReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id, projectID, siteID, urlPath, templateID := form.ID, form.ProjectID, h.resolveSiteID(c.Request().Context(), form.ProjectID, form.SiteID), articleURLPath(form.URLPath), form.TemplateID

	if h.publishInstances == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrUnavailable))
		return
	}
	if key, missing := articlePublishMissing(projectID, siteID, urlPath); missing {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(key))
		return
	}
	inst, err := h.publishInstances.CreateInstance(c.Request().Context(), &presentationdto.CreateInstanceReq{
		EntityType: articleEntityType, EntityID: id,
		URLPath: urlPath, ProjectID: projectID, SiteID: siteID, TemplateID: templateID,
	})
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	var paths []presentationdto.ActiveInstancePath
	if inst != nil && len(inst.Publications) != 0 {
		paths, err = h.publishInstances.ActiveInstancePaths(siteID, inst.Publications)
		if err != nil {
			pageview.FailScene(c, articleErrScene, err)
			return
		}
	}
	if len(paths) == 0 {
		pageview.FailScene(c, articleErrScene, presentationenums.Err(presentationenums.ErrBuildFailed))
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkPublished, "已发布。")
}

func (h *Handle) ArticlesBulkPublish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return nil, err
	}
	targets, err := contentservice.ArticlePublishTargets(ctx, h.projects, h.sites, req.ProjectID, articles)
	if err != nil {
		return nil, err
	}
	if err := h.publishInstances.PublishDetails(ctx, req.ProjectID, articleEntityType, targets); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.PublishOkPublished, "已发布。"), nil
}

func (h *Handle) ArticlesBulkUnpublish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := h.publishInstances.UnpublishDetails(ctx, req.ProjectID, articleEntityType, contentservice.ArticleIDs(articles)); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.PublishOkUnpublished, "已转为草稿并下线。"), nil
}

func (h *Handle) bulkArticleInputs(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error) {
	if h.svc == nil || h.publishInstances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	return h.svc.ArticlePublishInputs(ctx, req)
}

// articleURLPath 把发布路径归一为站点绝对路径；空串保持空串交由必填校验。
func articleURLPath(p string) string {
	if p != "" && !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// articlePublishMissing 按发布表单的必填顺序给第一条缺项 key；都不缺时 missing=false。
func articlePublishMissing(projectID, siteID, urlPath string) (key string, missing bool) {
	if projectID == "" {
		return contentenums.PublishErrNoProject, true
	}
	if siteID == "" {
		return contentenums.ErrInvalidParam, true
	}
	if urlPath == "" {
		return contentenums.PublishErrNoURLPath, true
	}
	return "", false
}

func (h *Handle) ArticleRebuild(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleRebuildReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if h.publishInstances == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrUnavailable))
		return
	}
	if _, err := h.publishInstances.Rebuild(c.Request().Context(), &presentationdto.RebuildReq{
		EntityID: form.ID, ProjectID: form.ProjectID, SiteID: form.SiteID,
	}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkRebuilt, "已重新发布。")
}

// ArticleSwitchTemplate 切换文章详情模板并重新发布；templateId 为空表示回到绑定默认模板。
func (h *Handle) ArticleSwitchTemplate(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleSwitchTemplateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if h.publishInstances == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrUnavailable))
		return
	}
	if err := articleSwitchTemplate(c.Request().Context(), h, form); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkSwitched, "已切换详情模板并重新发布。")
}

// articleSwitchTemplate 找到文章详情实例并按所选模板重新发布。
func articleSwitchTemplate(ctx context.Context, h *Handle, form *contentdto.ArticleSwitchTemplateReq) error {
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		EntityType: articleEntityType, EntityID: form.ID, ProjectID: form.ProjectID, SiteID: h.resolveSiteID(ctx, form.ProjectID, form.SiteID),
	})
	if err != nil || inst == nil {
		return presentationenums.Err(presentationenums.ErrNotFound)
	}
	_, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: form.ProjectID, TemplateID: strings.TrimSpace(form.TemplateID),
	})
	return err
}

func (h *Handle) ArticleUpdateURL(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleURLReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if h.publishInstances == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrUnavailable))
		return
	}
	if form.NewPath == "" {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrNewPathRequired))
		return
	}
	if _, err := h.publishInstances.UpdateURL(c.Request().Context(), &presentationdto.UpdateURLReq{
		EntityType:   articleEntityType,
		EntityID:     form.ID,
		ProjectID:    form.ProjectID,
		SiteID:       form.SiteID,
		NewPath:      form.NewPath,
		WithRedirect: form.WithRedirect,
	}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkURLUpdated, "已改 URL。")
}

func articlePublishUnavailable(hint facing.Msg) contentdto.ArticlePublishBlockResp {
	return contentdto.ArticlePublishBlockResp{
		PublishHint: hint,
	}
}
