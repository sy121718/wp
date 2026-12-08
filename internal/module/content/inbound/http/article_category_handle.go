package contenthttp

import (
	"context"
	"net/http"
	"net/url"
	"sort"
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
		return "/blog"
	}
	return "/blog/" + s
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
		ProjectID:     projectID,
		EntityType:    contentcontract.EntityTypeArticleCategory,
		Name:          articleCategoryArchiveTplTitle,
		TemplateRole:  contenttemplatecontract.TemplateRoleArchive,
		FromFields:    false,
	})
	if err != nil {
		return err
	}
	_, err = h.tpl.Activate(ctx, &contenttemplatedto.ActivateReq{ID: created.ID})
	return err
}

func (h *Handle) ensureArticleCategoryInstance(ctx context.Context, projectID, catID, slug string) (*presentationdto.InstanceResp, error) {
	if h.publishInstances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	if err := h.ensureArticleCategoryArchiveTemplate(ctx, projectID); err != nil {
		return nil, err
	}
	if inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, InstanceRole: "archive",
	}); err == nil && inst != nil {
		return inst, nil
	}
	if ensurer, ok := h.publishInstances.(presentationcontract.ArchiveInstanceEnsurer); ok {
		resp, err := ensurer.EnsureArchiveInstance(ctx, &presentationdto.EnsureArchiveReq{
			ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, Slug: slug,
		})
		if err != nil {
			return nil, err
		}
		if resp != nil && resp.Skipped != "" {
			return nil, contentenums.ErrDetail(contentenums.ErrInvalidParam, resp.Skipped)
		}
	} else if err := h.createArticleCategoryArchiveInstance(ctx, projectID, catID, slug); err != nil {
		return nil, err
	}
	return h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, EntityID: catID, InstanceRole: "archive",
	})
}

func (h *Handle) createArticleCategoryArchiveInstance(ctx context.Context, projectID, catID, slug string) error {
	tpl, err := h.tpl.ResolveTemplateByRoleScoped(ctx, projectID, contentcontract.EntityTypeArticleCategory, contenttemplatecontract.TemplateRoleArchive)
	if err != nil {
		return err
	}
	_, err = h.publishInstances.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID:    projectID,
		EntityType:   contentcontract.EntityTypeArticleCategory,
		EntityID:     catID,
		URLPath:      articleCategoryArchivePath(slug),
		TemplateID:   tpl.TemplateID,
		InstanceRole: contenttemplatecontract.TemplateRoleArchive,
	})
	return err
}

func (h *Handle) countArticlesByCategory(ctx context.Context, projectID string) map[string]int {
	counts := map[string]int{}
	articles, err := h.svc.List(ctx, &contentdto.ListReq{ProjectID: projectID, EntityType: articleEntityType})
	if err != nil {
		return counts
	}
	for _, a := range articles {
		if a == nil {
			continue
		}
		if cids := articleStrSlice(a.Data, "categoryIds"); len(cids) > 0 {
			seen := make(map[string]struct{}, len(cids))
			for _, cid := range cids {
				if _, dup := seen[cid]; !dup {
					seen[cid] = struct{}{}
					counts[cid]++
				}
			}
			continue
		}
		if cid := articleStr(a.Data, "categoryId"); cid != "" {
			counts[cid]++
		} else if cname := articleStr(a.Data, "category"); cname != "" {
			counts["name:"+cname]++
		}
	}
	return counts
}

func (h *Handle) buildArticleCategoryRow(ctx context.Context, projectID string, cat *contentdto.ContentResp, counts map[string]int) contentdto.ArticleCategoryRowResp {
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
		ArticleCount:  counts[cat.ID] + counts["name:"+title],
		PreviewURL:    articleCategoryPreviewURL(projectID, cat.ID),
		EditPageURL:   articleCategoryEditPageURL(projectID, cat.ID),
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
	cats, err := h.svc.List(ctx, &contentdto.ListReq{
		ProjectID: projectID, EntityType: contentcontract.EntityTypeArticleCategory, Keyword: q.Keyword,
	})
	if err != nil {
		pageErr = articlePageErr(c, err)
	}
	counts := h.countArticlesByCategory(ctx, projectID)
	rows := make([]contentdto.ArticleCategoryRowResp, 0, len(cats))
	for _, cat := range cats {
		if cat != nil {
			rows = append(rows, h.buildArticleCategoryRow(ctx, projectID, cat, counts))
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder < rows[j].SortOrder
		}
		return rows[i].Title < rows[j].Title
	})
	var editItem *contentdto.ArticleCategoryDrawerForm
	if q.EditID != "" {
		if drawerResp, derr := h.loadArticleCategoryEditDrawer(ctx, &contentdto.ArticleCategoryIDQuery{ProjectID: projectID, ID: q.EditID}); derr == nil && drawerResp != nil {
			f := drawerResp.Form
			editItem = &f
		}
	}
	return &contentdto.ArticleCategoryListPageResp{
		ProjectID: projectID, Projects: projects, Keyword: q.Keyword, Rows: rows, Total: len(rows), Empty: len(rows) == 0,
		Err: pageErr, PublishAvailable: h.publishInstances != nil && h.tpl != nil,
		ClearFilterURL: reqparams.FilterBaseURL("/admin/article-categories", map[string]string{"projectId": projectID}),
		EditItem:       editItem,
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
		},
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
	if h.publishInstances != nil && h.tpl != nil {
		_, _ = h.ensureArticleCategoryInstance(ctx, form.ProjectID, created.ID, created.Slug)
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
	if _, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, cat.ID, cat.Slug); err != nil {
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
	inst, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, cat.ID, cat.Slug)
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
	inst, err := h.ensureArticleCategoryInstance(ctx, req.ProjectID, cat.ID, cat.Slug)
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
		ProjectID:  form.ProjectID,
		Form:       form,
		Landing:    h.buildArticleCategoryLanding(ctx, form.ProjectID, form.ID, form.Slug),
		CancelHref: reqparams.FilterBaseURL("/admin/article-categories", map[string]string{"projectId": form.ProjectID}),
	}, nil
}

func (h *Handle) previewArticleCategory(ctx context.Context, q *contentdto.ArticleCategoryIDQuery) (string, error) {
	q.Normalize()
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(ctx, h))
	cat, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: q.ID})
	if err != nil {
		return "", err
	}
	inst, err := h.ensureArticleCategoryInstance(ctx, projectID, cat.ID, cat.Slug)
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
	projectID := articleProjectOrDefault(q.ProjectID, articleProjectOptions(c.Request().Context(), h))
	pageview.RenderFragment(c, ArticleCategoryDrawerTemplate, &contentdto.ArticleCategoryDrawerResp{
		IsNew:        true,
		InlineSelect: q.Mode == "inline",
		Form:         contentdto.ArticleCategoryDrawerForm{ProjectID: projectID},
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
