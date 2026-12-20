package contenthttp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

const (
	ArticleCategoriesPageTemplate   = "admin/content/article_categories.html"
	ArticleCategoryEditPageTemplate = "admin/content/article_category_edit.html"
	ArticleCategoryDrawerTemplate   = "admin/content/drawers/article_category_form.html"
	ArticleCategoryVisualTemplate   = "admin/content/components/article_category_visual.html"
	ArticleCategorySelectTemplate   = "admin/content/components/article_category_select.html"
	articleCategoryArchiveTplTitle  = "文章分类默认归档模板"
)

func articleCategoryArchivePath(slug string) string {
	s := strings.Trim(strings.TrimSpace(slug), "/")
	if s == "" {
		return "/blog/category"
	}
	return "/blog/category/" + s
}

func articleCategoryPreviewURL(projectID, catID string) string {
	q := url.Values{}
	q.Set("projectId", projectID)
	q.Set("id", catID)
	return "/admin/article-categories/preview?" + q.Encode()
}

func articleCategoryEditPageURL(projectID, catID string) string {
	q := url.Values{}
	q.Set("projectId", projectID)
	q.Set("id", catID)
	return "/admin/article-categories/detail?" + q.Encode()
}

func articleCategoryWorkbenchURL(instanceID, catID, projectID string) string {
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return ""
	}
	q := url.Values{}
	q.Set("instance", instanceID)
	q.Set("entityType", contentcontract.EntityTypeArticleCategory)
	q.Set("entityId", catID)
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	return "/workbench?" + q.Encode()
}

func (h *Handle) ensureArticleCategoryArchiveTemplate(ctx context.Context, projectID string) error {
	if h.tpl == nil {
		return contentenums.Err(contentenums.PublishErrDepsMissing)
	}
	if _, err := h.tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive); err == nil {
		return nil
	}
	created, err := h.tpl.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID:    projectID,
		EntityType:   contentcontract.EntityTypeArticleCategory,
		Name:         articleCategoryArchiveTplTitle,
		TemplateRole: contenttemplatecontract.TemplateRoleArchive,
		FromFields:   false,
	})
	if err != nil {
		return err
	}
	_, err = h.tpl.Activate(ctx, &contenttemplatedto.ActivateReq{ID: created.ID})
	return err
}

func (h *Handle) ensureArticleCategoryInstance(ctx context.Context, projectID, siteID, catID, slug string) (*presentationdto.InstanceResp, error) {
	if h.publishInstances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	if err := h.ensureArticleCategoryArchiveTemplate(ctx, projectID); err != nil {
		return nil, err
	}
	if inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, InstanceRole: "archive",
	}); err == nil && inst != nil {
		return inst, nil
	}
	if ensurer, ok := h.publishInstances.(presentationcontract.ArchiveInstanceEnsurer); ok {
		resp, err := ensurer.EnsureArchiveInstance(ctx, &presentationdto.EnsureArchiveReq{
			ProjectID: projectID, SiteID: siteID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, Slug: slug,
		})
		if err != nil {
			return nil, err
		}
		if resp != nil && resp.Skipped != "" {
			return nil, contentenums.ErrDetail(contentenums.ErrInvalidParam, resp.Skipped)
		}
	} else if err := h.createArticleCategoryArchiveInstance(ctx, projectID, siteID, catID, slug); err != nil {
		return nil, err
	}
	return h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, InstanceRole: "archive",
	})
}

func (h *Handle) createArticleCategoryArchiveInstance(ctx context.Context, projectID, siteID, catID, slug string) error {
	tpl, err := h.tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID:    projectID,
		SiteID:       siteID,
		EntityType:   contentcontract.EntityTypeArticleCategory,
		EntityID:     catID,
		URLPath:      articleCategoryArchivePath(slug),
		TemplateID:   tpl.TemplateID,
		InstanceRole: contenttemplatecontract.TemplateRoleArchive,
	})
	return err
}

// buildArticleCategoryRow 把一条分类事实投影成列表行；depth/parentTitle 来自树序。
func (h *Handle) buildArticleCategoryRow(ctx context.Context, projectID string, cat *contentdto.ContentResp,
	counts map[string]int, parentTitle string, depth int) contentdto.ArticleCategoryRowResp {
	title := articleStr(cat.Data, "title")
	row := contentdto.ArticleCategoryRowResp{
		ID:            cat.ID,
		ProjectID:     projectID,
		Title:         title,
		Slug:          cat.Slug,
		ArchivePath:   articleCategoryArchivePath(cat.Slug),
		Description:   articleStr(cat.Data, "description"),
		FeaturedImage: articleStr(cat.Data, "featuredImage"),
		SortOrder:     articleInt(cat.Data, "sortOrder"),
		ArticleCount:  counts[cat.ID],
		PreviewURL:    articleCategoryPreviewURL(projectID, cat.ID),
		EditPageURL:   articleCategoryEditPageURL(projectID, cat.ID),
		ParentID:      articleStr(cat.Data, "parentId"),
		ParentTitle:   parentTitle,
		Depth:         depth,
	}
	if h.publishInstances == nil {
		return row
	}
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: cat.ID, InstanceRole: "archive",
	})
	if err != nil || inst == nil {
		return row
	}
	row.InstanceID = inst.ID
	row.HasCustomLanding = inst.RenderMode == presentationdto.RenderModeDocument
	row.WorkbenchURL = articleCategoryWorkbenchURL(inst.ID, cat.ID, projectID)
	if paths := articleActivePaths(ctx, h.publishInstances, inst); len(paths) > 0 {
		row.Published = true
		row.PublicURL = paths[0].Path
	}
	return row
}

func (h *Handle) buildArticleCategoriesPageResp(c *web.Ctx, q *contentdto.ArticleCategoryListQuery) *contentdto.ArticleCategoryListPageResp {
	ctx := c.Request().Context()
	q.Normalize()
	projects := articleProjectOptions(ctx, h)
	projectID := articleProjectOrDefault(q.ProjectID, projects)
	var pageErr facing.Msg
	// 分类页是树：全量取行 + 服务端树序，两者都不受列表页每页 20 条影响。
	cats, err := h.svc.ListAllArticleCategories(ctx, projectID)
	if err != nil {
		pageErr = articlePageErr(c, err)
	}
	counts, cerr := h.svc.ArticleCategoryCounts(ctx, projectID)
	if cerr != nil {
		pageErr = firstNonEmptyMsg(pageErr, articlePageErr(c, cerr))
	}
	tree, terr := h.svc.ArticleCategoryTreeOrder(ctx, projectID, q.Keyword)
	if terr != nil {
		pageErr = firstNonEmptyMsg(pageErr, articlePageErr(c, terr))
	}
	byID := make(map[string]*contentdto.ContentResp, len(cats))
	titles := make(map[string]string, len(cats))
	for _, cat := range cats {
		if cat != nil {
			byID[cat.ID] = cat
			titles[cat.ID] = articleStr(cat.Data, "title")
		}
	}
	rows := make([]contentdto.ArticleCategoryRowResp, 0, len(tree))
	for _, node := range tree {
		cat := byID[node.ID]
		if cat == nil {
			continue
		}
		rows = append(rows, h.buildArticleCategoryRow(ctx, projectID, cat, counts, titles[node.ParentID], node.Depth))
	}
	return &contentdto.ArticleCategoryListPageResp{
		ProjectID: projectID, Projects: projects, Keyword: q.Keyword, Rows: rows, Total: len(rows), Empty: len(rows) == 0,
		Err: pageErr, PublishAvailable: h.publishInstances != nil && h.tpl != nil,
		ClearFilterURL: reqparams.FilterBaseURL("/admin/article-categories", map[string]string{"projectId": projectID}),
	}
}

func (h *Handle) loadArticleCategoryEditDrawer(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (*contentdto.ArticleCategoryDrawerResp, error) {
	q.Normalize()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	if q.ID == "" || projectID == "" {
		return nil, contentenums.Err(contentenums.ErrMissingID)
	}
	got, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: q.ID})
	if err != nil {
		return nil, err
	}
	parents, perr := h.svc.ArticleCategoryParentOptions(ctx, projectID, got.ID)
	if perr != nil {
		parents = nil
	}
	return &contentdto.ArticleCategoryDrawerResp{
		IsNew: false,
		Form: contentdto.ArticleCategoryDrawerForm{
			ProjectID:        projectID,
			ID:               got.ID,
			Title:            articleStr(got.Data, "title"),
			Slug:             got.Slug,
			Description:      articleStr(got.Data, "description"),
			FeaturedImage:    articleStr(got.Data, "featuredImage"),
			FeaturedImageAlt: articleStr(got.Data, "featuredImageAlt"),
			SortOrder:        articleInt(got.Data, "sortOrder"),
			ParentID:         articleStr(got.Data, "parentId"),
			SEOTitle:         articleStr(got.Data, "seoTitle"),
			SEODescription:   articleStr(got.Data, "seoDescription"),
		},
		ParentOptions: parents,
	}, nil
}

func (h *Handle) createArticleCategory(ctx context.Context, form *contentdto.ArticleCategoryFormReq) (*contentdto.ArticleCategorySelectResp, error) {
	if form.ProjectID == "" {
		form.ProjectID = articleProjectOrDefault("", articleProjectOptions(ctx, h))
	}
	created, err := h.svc.Create(ctx, &contentdto.CreateReq{
		ProjectID:  form.ProjectID,
		EntityType: contentcontract.EntityTypeArticleCategory,
		Slug:       form.Slug,
		Data:       form.Data(),
	})
	if err != nil {
		return nil, err
	}
	if h.publishInstances != nil && h.tpl != nil && strings.TrimSpace(form.SiteID) != "" {
		_, _ = h.ensureArticleCategoryInstance(ctx, form.ProjectID, form.SiteID, created.ID, created.Slug)
	}
	if form.Mode != "inline" {
		return nil, nil
	}
	return &contentdto.ArticleCategorySelectResp{
		CategoryOptions: articleCategoryOptionsOf(ctx, h, form.ProjectID),
		SelectedID:      created.ID,
		SelectedIDs:     []string{created.ID},
	}, nil
}

func (h *Handle) updateArticleCategory(ctx context.Context, form *contentdto.ArticleCategoryFormReq) error {
	if form.ID == "" {
		return contentenums.Err(contentenums.ErrMissingID)
	}
	if form.ProjectID == "" {
		form.ProjectID = articleProjectOrDefault("", articleProjectOptions(ctx, h))
	}
	_, err := h.svc.Update(ctx, &contentdto.UpdateReq{
		ProjectID: form.ProjectID,
		ID:        form.ID,
		Data:      form.Data(),
	})
	return err
}

func (h *Handle) publishArticleCategory(ctx context.Context, req *contentdto.ArticleCategoryActionReq) error {
	cat, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: req.ID})
	if err != nil {
		return err
	}
	if _, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, req.SiteID, cat.ID, cat.Slug); err != nil {
		return err
	}
	_, err = h.publishInstances.Rebuild(ctx, &presentationdto.RebuildReq{
		EntityID:  cat.ID,
		ProjectID: req.ProjectID,
	})
	return err
}

func (h *Handle) openArticleCategoryVisual(ctx context.Context, req *contentdto.ArticleCategoryActionReq) (string, error) {
	cat, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: req.ID})
	if err != nil {
		return "", err
	}
	inst, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, req.SiteID, cat.ID, cat.Slug)
	if err != nil || inst == nil {
		return "", err
	}
	return articleCategoryWorkbenchURL(inst.ID, cat.ID, req.ProjectID), nil
}

func (h *Handle) resetArticleCategoryArchive(ctx context.Context, req *contentdto.ArticleCategoryActionReq) error {
	if h.publishInstances == nil {
		return contentenums.Err(contentenums.PublishErrUnavailable)
	}
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID:    req.ProjectID,
		SiteID:       req.SiteID,
		EntityType:   contentcontract.EntityTypeArticleCategory,
		EntityID:     req.ID,
		InstanceRole: "archive",
	})
	if err != nil || inst == nil {
		return err
	}
	_, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID,
		ProjectID:  req.ProjectID,
		TemplateID: "",
	})
	return err
}

func (h *Handle) applyArticleCategoryTemplate(ctx context.Context, req *contentdto.ArticleCategoryActionReq) error {
	cat, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: req.ID})
	if err != nil {
		return err
	}
	inst, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, req.SiteID, cat.ID, cat.Slug)
	if err != nil || inst == nil {
		return err
	}
	_, err = h.publishInstances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID,
		ProjectID:  req.ProjectID,
		TemplateID: req.TemplateID,
	})
	return err
}

func (h *Handle) buildArticleCategoryLanding(ctx context.Context, projectID, catID, slug string) contentdto.ArticleCategoryLandingView {
	view := contentdto.ArticleCategoryLandingView{
		EntityType:  contentcontract.EntityTypeArticleCategory,
		EntityID:    catID,
		Kind:        "article_category",
		ArchivePath: articleCategoryArchivePath(slug),
		PreviewURL:  articleCategoryPreviewURL(projectID, catID),
		ApplyURL:    "/admin/article-categories/apply-template",
		PublishURL:  "/admin/article-categories/publish",
		VisualURL:   "/admin/article-categories/visual",
		ResetURL:    "/admin/article-categories/reset-archive",
	}
	if h.publishInstances == nil || h.tpl == nil || catID == "" {
		return view
	}
	view.Available = true
	if rows, err := h.tpl.List(ctx, &contenttemplatedto.ListReq{EntityType: contentcontract.EntityTypeArticleCategory, ProjectID: projectID}); err == nil {
		opts := make([]contentdto.ArticleCategoryTemplateOption, 0, len(rows))
		for _, r := range rows {
			if r == nil {
				continue
			}
			opts = append(opts, contentdto.ArticleCategoryTemplateOption{
				ID: r.ID, Name: r.Name, DraftVersion: int(r.DraftVersion), UpdatedAt: r.UpdatedAt.TimeOrZero(),
			})
		}
		view.Templates = opts
	}
	if defTpl, err := h.tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive); err == nil && defTpl != nil {
		view.DefaultTemplateID = defTpl.TemplateID
	}
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, InstanceRole: "archive",
	})
	if err != nil || inst == nil {
		return view
	}
	view.InstanceID = inst.ID
	view.TemplateID = inst.TemplateID
	view.HasCustomLanding = inst.RenderMode == presentationdto.RenderModeDocument
	view.WorkbenchURL = articleCategoryWorkbenchURL(inst.ID, catID, projectID)
	if inst.URLPath != "" {
		view.ArchivePath = inst.URLPath
	}
	if paths := articleActivePaths(ctx, h.publishInstances, inst); len(paths) > 0 {
		view.Published = true
		view.PublicURL = paths[0].Path
	}
	return view
}

func (h *Handle) loadArticleCategoryEditPage(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (*contentdto.ArticleCategoryEditPageResp, error) {
	drawerResp, err := h.loadArticleCategoryEditDrawer(ctx, q)
	if err != nil {
		return nil, err
	}
	form := drawerResp.Form
	return &contentdto.ArticleCategoryEditPageResp{
		ProjectID:     form.ProjectID,
		Form:          form,
		Landing:       h.buildArticleCategoryLanding(ctx, form.ProjectID, form.ID, form.Slug),
		CancelHref:    reqparams.FilterBaseURL("/admin/article-categories", map[string]string{"projectId": form.ProjectID}),
		ParentOptions: drawerResp.ParentOptions,
	}, nil
}

func (h *Handle) previewArticleCategory(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (string, error) {
	q.Normalize()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	cat, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: q.ID})
	if err != nil {
		return "", err
	}
	inst, err := h.ensureArticleCategoryInstance(ctx, projectID, q.SiteID, cat.ID, cat.Slug)
	if err != nil || inst == nil {
		return "", err
	}
	res, err := h.publishInstances.PreviewInstance(ctx, &presentationdto.PreviewInstanceReq{
		ProjectID: inst.ProjectID, InstanceID: inst.ID,
	})
	if err != nil {
		return "", err
	}
	return res.HTML, nil
}

func (h *Handle) ArticleCategoriesPage(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleCategoryListQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	pageview.RenderPage(c, ArticleCategoriesPageTemplate, h.buildArticleCategoriesPageResp(c, q))
}

func (h *Handle) ArticleCategoryNewDrawer(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	q.Normalize()
	ctx := c.Request().Context()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	parents, err := h.svc.ArticleCategoryParentOptions(ctx, projectID, "")
	if err != nil {
		parents = nil
	}
	pageview.RenderFragment(c, ArticleCategoryDrawerTemplate, &contentdto.ArticleCategoryDrawerResp{
		IsNew:         true,
		InlineSelect:  q.Mode == "inline",
		Form:          contentdto.ArticleCategoryDrawerForm{ProjectID: projectID},
		ParentOptions: parents,
	})
}

func (h *Handle) ArticleCategoryEditDrawer(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	resp, err := h.loadArticleCategoryEditDrawer(c.Request().Context(), q)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.RenderFragment(c, ArticleCategoryDrawerTemplate, resp)
}

func (h *Handle) ArticleCategoryCreate(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	inlineResp, err := h.createArticleCategory(c.Request().Context(), form)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	if inlineResp != nil {
		pageview.RenderFragment(c, ArticleCategorySelectTemplate, inlineResp)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkCreated, "已创建。")
}

func (h *Handle) ArticleCategoryUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleCategoryFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.updateArticleCategory(c.Request().Context(), form); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已保存。")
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

func (h *Handle) ArticleCategoryPublish(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.publishArticleCategory(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkPublished, "已发布。")
}

func (h *Handle) ArticleCategoryVisualOpen(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	workbenchURL, err := h.openArticleCategoryVisual(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.RenderFragment(c, ArticleCategoryVisualTemplate, contentdto.ArticleCategoryVisualView{
		WorkbenchURL: workbenchURL,
	})
}

func (h *Handle) ArticleCategoryResetArchive(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.resetArticleCategoryArchive(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已恢复默认归档筛选。")
}

func (h *Handle) ArticleCategoryEditPage(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	resp, err := h.loadArticleCategoryEditPage(c.Request().Context(), q)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	resp.Landing.SelectedSiteID = strings.TrimSpace(c.QueryValue("siteId"))
	pageview.RenderPage(c, ArticleCategoryEditPageTemplate, resp)
}

func (h *Handle) ArticleCategoryPreview(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	q, err := binding.ParseQuery[contentdto.ArticleCategoryIDQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	html, err := h.previewArticleCategory(c.Request().Context(), q)
	if err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	c.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

func (h *Handle) ArticleCategoryApplyTemplate(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleCategoryActionReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.applyArticleCategoryTemplate(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.OkSaved, "已切换落地页模板。")
}
