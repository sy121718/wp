package contenthttp

import (
	"context"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

func (h *Handle) ArticlePublish(c *web.Ctx) error {
	form, err := binding.Form[contentdto.ArticlePublishReq](c)
	if err != nil {
		return err
	}
	return contentservice.PublishArticle(c.Context(), h.sites, h.publishInstances, form)
}

func (h *Handle) ArticlesBulkPublish(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return err
	}
	targets, err := contentservice.ArticlePublishTargets(ctx, h.projects, h.sites, req.ProjectID, articles)
	if err != nil {
		return err
	}
	return h.publishInstances.PublishDetails(ctx, req.ProjectID, articleEntityType, targets)
}

func (h *Handle) ArticlesBulkUnpublish(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return err
	}
	return h.publishInstances.UnpublishDetails(ctx, req.ProjectID, articleEntityType, contentservice.ArticleIDs(articles))
}

func (h *Handle) bulkArticleInputs(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error) {
	if h.articlePublishInputs == nil || h.publishInstances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	return h.articlePublishInputs(ctx, req)
}

func (h *Handle) ArticleRebuild(c *web.Ctx) error {
	form, err := binding.Form[contentdto.ArticleRebuildReq](c)
	if err != nil {
		return err
	}
	if h.publishInstances == nil {
		return contentenums.Err(contentenums.PublishErrUnavailable)
	}
	siteID, err := contentservice.ArticleWriteSiteID(c.Context(), h.sites, form.ProjectID, form.SiteID)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.Rebuild(c.Context(), &presentationdto.RebuildReq{
		EntityID: form.ID, ProjectID: form.ProjectID, SiteID: siteID, EntityType: articleEntityType, InstanceRole: contenttemplatecontract.TemplateRoleDetail,
	})
	return err
}

// ArticleSwitchTemplate 切换文章详情模板并重新发布；templateId 为空表示回到绑定默认模板。
func (h *Handle) ArticleSwitchTemplate(c *web.Ctx) error {
	form, err := binding.Form[contentdto.ArticleSwitchTemplateReq](c)
	if err != nil {
		return err
	}
	if h.publishInstances == nil {
		return contentenums.Err(contentenums.PublishErrUnavailable)
	}
	return contentservice.SwitchArticleTemplate(c.Context(), h.sites, h.publishInstances, form)
}

func (h *Handle) ArticleUpdateURL(c *web.Ctx) error {
	form, err := binding.Form[contentdto.ArticleURLReq](c)
	if err != nil {
		return err
	}
	if h.publishInstances == nil {
		return contentenums.Err(contentenums.PublishErrUnavailable)
	}
	if form.NewPath == "" {
		return contentenums.Err(contentenums.PublishErrNewPathRequired)
	}
	siteID, err := contentservice.ArticleWriteSiteID(c.Context(), h.sites, form.ProjectID, form.SiteID)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.UpdateURL(c.Context(), &presentationdto.UpdateURLReq{
		EntityType:   articleEntityType,
		EntityID:     form.ID,
		ProjectID:    form.ProjectID,
		SiteID:       siteID,
		NewPath:      form.NewPath,
		WithRedirect: form.WithRedirect,
	})
	return err
}

func articlePublishUnavailable(hint facing.Msg) contentdto.ArticlePublishBlockResp {
	return contentdto.ArticlePublishBlockResp{
		PublishHint: hint,
	}
}
