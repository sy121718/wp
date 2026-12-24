package contenthttp

import (
	"context"
	"net/http"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	ArticleCategoriesPageTemplate   = "admin/content/article_categories.html"
	ArticleCategoryEditPageTemplate = "admin/content/article_category_edit.html"
	ArticleCategoryDrawerTemplate   = "admin/content/drawers/article_category_form.html"
	ArticleCategoryVisualTemplate   = "admin/content/components/article_category_visual.html"
	ArticleCategorySelectTemplate   = "admin/content/components/article_category_select.html"
)

func (h *Handle) ArticleCategoriesPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleCategoryListQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projectID, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, projectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	rows, err := contentservice.ArticleCategoryRows(ctx, h.svc, h.publishInstances, projectID, siteID, q.Keyword)
	if err != nil {
		return nil, err
	}
	return c.View(ArticleCategoriesPageTemplate, &contentdto.ArticleCategoryListPageResp{ProjectID: projectID, SiteID: siteID, Projects: projects, Keyword: q.Keyword, Rows: rows}), nil
}

func (h *Handle) ArticleCategoryNewDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	parents, err := h.svc.ArticleCategoryParentOptions(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCategoryDrawerTemplate, &contentdto.ArticleCategoryDrawerResp{IsNew: true, InlineSelect: q.Mode == "inline", Form: contentdto.ArticleCategoryDrawerForm{ProjectID: projectID}, ParentOptions: parents}), nil
}

func (h *Handle) articleCategoryEdit(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (*contentdto.ArticleCategoryDrawerResp, error) {
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	form, err := contentservice.ArticleCategoryForm(ctx, h.svc, projectID, q.ID)
	if err != nil {
		return nil, err
	}
	parents, err := h.svc.ArticleCategoryParentOptions(ctx, projectID, form.ID)
	if err != nil {
		return nil, err
	}
	return &contentdto.ArticleCategoryDrawerResp{Form: form, ParentOptions: parents}, nil
}

func (h *Handle) ArticleCategoryEditDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.articleCategoryEdit(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCategoryDrawerTemplate, data), nil
}

func (h *Handle) ArticleCategoryEditPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	data, err := h.articleCategoryEdit(ctx, q)
	if err != nil {
		return nil, err
	}
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, data.Form.ProjectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	landing, err := contentservice.ArticleCategoryLanding(ctx, h.tpl, h.publishInstances, data.Form.ProjectID, siteID, data.Form.ID)
	if err != nil {
		return nil, err
	}
	return c.View(ArticleCategoryEditPageTemplate, &contentdto.ArticleCategoryEditPageResp{ProjectID: data.Form.ProjectID, Form: data.Form, ParentOptions: data.ParentOptions, Landing: landing}), nil
}

func (h *Handle) ArticleCategoryCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	if form.ProjectID == "" {
		form.ProjectID, _, err = contentservice.ArticleProjects(ctx, h.projects, "")
		if err != nil {
			return nil, err
		}
	}
	created, err := h.svc.Create(ctx, &contentdto.CreateReq{ProjectID: form.ProjectID, EntityType: contentcontract.EntityTypeArticleCategory, Slug: form.Slug, Data: contentservice.ArticleCategoryData(form)})
	if err != nil {
		return nil, err
	}
	if form.Mode != "inline" {
		return web.SuccessMessage(contentenums.OkCreated, "已创建。"), nil
	}
	options, err := contentservice.ArticleCategoryOptions(ctx, h.svc, form.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCategorySelectTemplate, &contentdto.ArticleCategorySelectResp{CategoryOptions: options, SelectedID: created.ID, SelectedIDs: []string{created.ID}}), nil
}

func (h *Handle) ArticleCategoryUpdate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		return nil, err
	}
	if form.ID == "" {
		return nil, facing.WithStatus(contentenums.Err(contentenums.ErrMissingID), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	if form.ProjectID == "" {
		form.ProjectID, _, err = contentservice.ArticleProjects(ctx, h.projects, "")
		if err != nil {
			return nil, err
		}
	}
	if _, err = h.svc.Update(ctx, &contentdto.UpdateReq{ProjectID: form.ProjectID, ID: form.ID, Data: contentservice.ArticleCategoryData(form)}); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.OkSaved, "已保存。"), nil
}

func (h *Handle) ArticleCategoryDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.svc.Delete(c.Request().Context(), &contentdto.DeleteReq{ProjectID: req.ProjectID, ID: req.ID}); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkDeleted, "已删除。")
}

func (h *Handle) ArticleCategoriesBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.svc.BulkDeleteArticleCategories(c.Request().Context(), req.ProjectID, req.IDs); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkDeleted, "已删除。")
}

func (h *Handle) ensureArticleCategoryArchive(ctx context.Context, req *contentdto.ArticleCategoryActionReq) (string, string, error) {
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, req.ProjectID, req.SiteID)
	if err != nil {
		return "", "", err
	}
	cat, err := contentservice.ArticleCategory(ctx, h.svc, req.ProjectID, req.ID)
	if err != nil {
		return "", "", err
	}
	id, err := contentservice.EnsureArticleCategoryArchive(ctx, h.tpl, h.publishInstances, req.ProjectID, siteID, cat.ID, cat.Slug)
	return siteID, id, err
}

func (h *Handle) ArticleCategoryPublish(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	siteID, _, err := h.ensureArticleCategoryArchive(ctx, req)
	if err != nil {
		return nil, err
	}
	if _, err = h.publishInstances.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: req.ProjectID, SiteID: siteID, EntityID: req.ID}); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.PublishOkPublished, "已发布。"), nil
}

func (h *Handle) ArticleCategoryVisualOpen(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return nil, err
	}
	_, id, err := h.ensureArticleCategoryArchive(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCategoryVisualTemplate, contentdto.ArticleCategoryVisualView{InstanceID: id, EntityID: req.ID, ProjectID: req.ProjectID}), nil
}

func (h *Handle) ArticleCategoryResetArchive(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, req.ProjectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	inst, err := contentservice.ArticleCategoryArchive(ctx, h.publishInstances, req.ProjectID, siteID, req.ID)
	if err != nil {
		return nil, err
	}
	if _, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{InstanceID: inst.ID, ProjectID: req.ProjectID}); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.OkSaved, "已恢复默认归档筛选。"), nil
}

func (h *Handle) ArticleCategoryPreview(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, projectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	cat, err := contentservice.ArticleCategory(ctx, h.svc, projectID, q.ID)
	if err != nil {
		return nil, err
	}
	inst, err := contentservice.ArticleCategoryArchive(ctx, h.publishInstances, projectID, siteID, cat.ID)
	if err != nil {
		return nil, err
	}
	res, err := h.publishInstances.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{ProjectID: projectID, InstanceID: inst.ID})
	if err != nil {
		return nil, err
	}
	return web.Bytes("text/html; charset=utf-8", []byte(res.HTML)), nil
}

func (h *Handle) ArticleCategoryApplyTemplate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	_, id, err := h.ensureArticleCategoryArchive(ctx, req)
	if err != nil {
		return nil, err
	}
	if _, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{InstanceID: id, ProjectID: req.ProjectID, TemplateID: req.TemplateID}); err != nil {
		return nil, err
	}
	return web.SuccessMessage(contentenums.OkSaved, "已切换落地页模板。"), nil
}
