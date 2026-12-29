package contenthttp

import (
	"context"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const (
	ArticleCategorySelectTemplate = "admin/content/components/article_category_select.html"
)

func (h *Handle) ArticleCategoriesPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.ArticleCategoryListQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

	projectID, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}

	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, projectID, q.SiteID)
	if err != nil {
		return nil, err
	}

	rows, err := contentservice.ArticleCategoryRows(ctx, h.service, h.publishInstances, projectID, siteID, q.Keyword)
	if err != nil {
		return nil, err
	}

	return &contentdto.ArticleCategoryListPageResp{
		ProjectID: projectID, SiteID: siteID, Projects: projects, Keyword: q.Keyword, Rows: rows,
	}, nil
}

func (h *Handle) ArticleCategoryNewDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}

	parents, err := h.service.ArticleCategoryParentOptions(ctx, projectID, "")
	if err != nil {
		return nil, err
	}

	return &contentdto.ArticleCategoryDrawerResp{
		IsNew: true, InlineSelect: q.Mode == "inline", Form: contentdto.ArticleCategoryDrawerForm{ProjectID: projectID}, ParentOptions: parents,
	}, nil
}

func (h *Handle) articleCategoryEdit(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (*contentdto.ArticleCategoryDrawerResp, error) {
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	form, err := contentservice.ArticleCategoryForm(ctx, h.editor, projectID, q.ID)
	if err != nil {
		return nil, err
	}
	parents, err := h.service.ArticleCategoryParentOptions(ctx, projectID, form.ID)
	if err != nil {
		return nil, err
	}
	return &contentdto.ArticleCategoryDrawerResp{Form: form, ParentOptions: parents}, nil
}

func (h *Handle) ArticleCategoryEditDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}

	return h.articleCategoryEdit(c.Context(), q)
}

func (h *Handle) ArticleCategoryEditPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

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

	return &contentdto.ArticleCategoryEditPageResp{
		ProjectID: data.Form.ProjectID, Form: data.Form, ParentOptions: data.ParentOptions, Landing: landing,
	}, nil
}

func (h *Handle) ArticleCategoryCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	if form.ProjectID == "" {
		form.ProjectID, _, err = contentservice.ArticleProjects(ctx, h.projects, "")
		if err != nil {
			return nil, err
		}
	}
	created, err := h.editor.Create(ctx, &contentdto.CreateReq{ProjectID: form.ProjectID, EntityType: contentcontract.EntityTypeArticleCategory, Slug: form.Slug, Data: contentservice.ArticleCategoryData(form)})
	if err != nil {
		return nil, err
	}
	if form.Mode != "inline" {
		return web.SuccessMessage(contentenums.OkCreated, "已创建。"), nil
	}
	options, err := contentservice.ArticleCategoryOptions(ctx, h.editor, form.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(ArticleCategorySelectTemplate, &contentdto.ArticleCategorySelectResp{CategoryOptions: options, SelectedID: created.ID, SelectedIDs: []string{created.ID}}), nil
}

func (h *Handle) ArticleCategoryUpdate(c *web.Ctx) error {
	form, err := binding.Form[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		return err
	}
	if form.ID == "" {
		return contentenums.Err(contentenums.ErrMissingID)
	}
	ctx := c.Context()
	if form.ProjectID == "" {
		form.ProjectID, _, err = contentservice.ArticleProjects(ctx, h.projects, "")
		if err != nil {
			return err
		}
	}
	_, err = h.editor.Update(ctx, &contentdto.UpdateReq{ProjectID: form.ProjectID, ID: form.ID, Data: contentservice.ArticleCategoryData(form)})
	return err
}

func (h *Handle) ArticleCategoryDelete(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return err
	}
	return h.delete(c.Context(), &contentdto.DeleteReq{ProjectID: req.ProjectID, ID: req.ID})
}

func (h *Handle) ArticleCategoriesBulkDelete(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleCategoryBulkDeleteReq](c)
	if err != nil {
		return err
	}
	return h.bulkDeleteArticleCategories(c.Context(), req.ProjectID, req.IDs)
}

func (h *Handle) ensureArticleCategoryArchive(ctx context.Context, req *contentdto.ArticleCategoryActionReq) (string, string, error) {
	siteID, err := contentservice.ArticleWriteSiteID(ctx, h.sites, req.ProjectID, req.SiteID)
	if err != nil {
		return "", "", err
	}
	cat, err := contentservice.ArticleCategory(ctx, h.editor, req.ProjectID, req.ID)
	if err != nil {
		return "", "", err
	}
	id, err := contentservice.EnsureArticleCategoryArchive(ctx, h.tpl, h.publishInstances, req.ProjectID, siteID, cat.ID, cat.Slug)
	return siteID, id, err
}

func (h *Handle) ArticleCategoryPublish(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	siteID, _, err := h.ensureArticleCategoryArchive(ctx, req)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: req.ProjectID, SiteID: siteID, EntityID: req.ID, EntityType: contentcontract.EntityTypeArticleCategory, InstanceRole: contenttemplatecontract.TemplateRoleArchive})
	return err
}

func (h *Handle) ArticleCategoryVisualOpen(c *web.Ctx) (any, error) {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return nil, err
	}
	_, id, err := h.ensureArticleCategoryArchive(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return contentdto.ArticleCategoryVisualView{InstanceID: id, EntityID: req.ID, ProjectID: req.ProjectID}, nil
}

func (h *Handle) ArticleCategoryResetArchive(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	siteID, err := contentservice.ArticleWriteSiteID(ctx, h.sites, req.ProjectID, req.SiteID)
	if err != nil {
		return err
	}
	inst, err := contentservice.ArticleCategoryArchive(ctx, h.publishInstances, req.ProjectID, siteID, req.ID)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{InstanceID: inst.ID, ProjectID: req.ProjectID})
	return err
}

func (h *Handle) ArticleCategoryPreview(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projectID, _, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	siteID, err := contentservice.ArticleSiteID(ctx, h.sites, projectID, q.SiteID)
	if err != nil {
		return nil, err
	}
	cat, err := contentservice.ArticleCategory(ctx, h.editor, projectID, q.ID)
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

func (h *Handle) ArticleCategoryApplyTemplate(c *web.Ctx) error {
	req, err := binding.Form[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	_, id, err := h.ensureArticleCategoryArchive(ctx, req)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{InstanceID: id, ProjectID: req.ProjectID, TemplateID: req.TemplateID})
	return err
}
