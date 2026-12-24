package contenthttp

import (
	"context"
	"net/http"
	"strings"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	projectcontract "go_wp/internal/module/project/contract"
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
	if len(articleActivePaths(c.Request().Context(), h.publishInstances, inst)) == 0 {
		pageview.FailScene(c, articleErrScene, presentationenums.Err(presentationenums.ErrBuildFailed))
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkPublished, "已发布。")
}

func (h *Handle) ArticlesBulkPublish(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.execBulkPublish(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkPublished, "已发布。")
}

func (h *Handle) execBulkPublish(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) error {
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return err
	}
	patterns := projectcontract.URLPatternsOf(ctx, h.projects, req.ProjectID)
	targets := make([]presentationcontract.DetailTarget, 0, len(articles))
	for _, article := range articles {
		path := articleDetailPath(patterns, article.Slug, article.ID, articleStr(article.Data, "categorySlug"))
		targets = append(targets, presentationcontract.DetailTarget{EntityID: article.ID, DefaultPath: path})
	}
	return h.publishInstances.PublishDetails(ctx, req.ProjectID, articleEntityType, targets)
}

func (h *Handle) ArticlesBulkUnpublish(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.ArticleBulkDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if err := h.execBulkUnpublish(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, articleErrScene, err)
		return
	}
	pageview.SuccessMessage(c, contentenums.PublishOkUnpublished, "已转为草稿并下线。")
}

func (h *Handle) execBulkUnpublish(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) error {
	articles, err := h.bulkArticleInputs(ctx, req)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(articles))
	for _, article := range articles {
		ids = append(ids, article.ID)
	}
	return h.publishInstances.UnpublishDetails(ctx, req.ProjectID, articleEntityType, ids)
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

func articlePublishView(ctx context.Context, h *Handle, id, slug, projectID string, projectOptions []contentdto.OptionResp) contentdto.ArticlePublishBlockResp {
	if strings.TrimSpace(id) == "" {
		return articlePublishUnavailable(facing.Msg{Key: contentenums.PublishHintSaveFirst, Fallback: "先保存这篇文章，再回来看发布状态。"})
	}
	if h.publishInstances == nil {
		return articlePublishUnavailable(facing.Msg{Key: contentenums.PublishErrDepsMissing, Fallback: "发布能力未装配（装配缺陷），本页只显示文章内容。"})
	}

	out := contentdto.ArticlePublishBlockResp{PublishConfigured: true, Projects: projectOptions}
	for _, p := range projectOptions {
		if p.ID == projectID {
			out.ProjectID = p.ID
			break
		}
	}
	if out.ProjectID == "" {
		return out
	}
	defSiteID := h.resolveSiteID(ctx, out.ProjectID, "")
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: articleEntityType, EntityID: id, ProjectID: out.ProjectID, SiteID: defSiteID})
	if err == nil && inst != nil {
		out.InstanceExists = true
		out.URLPath, out.Stale, out.Status = inst.URLPath, inst.Stale, inst.Status
		out.RenderMode = inst.RenderMode
		out.CurrentTemplateID = inst.TemplateID
		out.Publications = articleActivePaths(ctx, h.publishInstances, inst)
		out.Published = len(out.Publications) != 0
		// 已发布态同样要能切换模板：模板下拉与「独立文档/跟随模板」事实放在同一分支里给。
		templates := articleTemplateOptions(ctx, h, out.ProjectID)
		out.Templates = templates
		out.HasTemplates = len(templates) > 0
		return out
	}
	out.DefaultURLPath = articleDetailDefaultPathForItem(ctx, h, out.ProjectID, slug, id)
	templates := articleTemplateOptions(ctx, h, out.ProjectID)
	out.Templates = templates
	out.HasTemplates = len(templates) > 0
	return out
}

func articlePublishUnavailable(hint facing.Msg) contentdto.ArticlePublishBlockResp {
	return contentdto.ArticlePublishBlockResp{
		PublishHint: hint,
	}
}

// articleActivePaths 只认访问面仍在使用的具体语言产物，不以实例存在或建议路径代替发布成功。
func articleActivePaths(ctx context.Context, port articlePublishPort, inst *presentationdto.InstanceResp) []contentdto.ArticlePublicPath {
	locator, ok := port.(presentationcontract.PublishedInstanceLocator)
	if !ok || inst == nil {
		return nil
	}
	var paths []contentdto.ArticlePublicPath
	for _, pub := range inst.Publications {
		if pub.ArtifactID == nil || pub.ArtifactHash == "" || pub.ActivePath == "" {
			continue
		}
		if path, err := locator.PublishedInstancePath(ctx, inst.ProjectID, inst.ID, pub.Lang); err == nil && path != "" {
			paths = append(paths, contentdto.ArticlePublicPath{Lang: pub.Lang, Path: path})
		}
	}
	return paths
}

func articleDetailDefaultPathForItem(ctx context.Context, h *Handle, projectID, slug, id string) string {
	if h != nil && h.svc != nil && id != "" && projectID != "" {
		if got, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: id}); err == nil && got != nil {
			return articleDetailPath(projectcontract.URLPatternsOf(ctx, h.projects, projectID), slug, id, articleStr(got.Data, "categorySlug"))
		}
	}
	return articleDetailDefaultPath(ctx, h, projectID, slug, id)
}

func articleDetailDefaultPath(ctx context.Context, h *Handle, projectID, slug, id string) string {
	return articleDetailPath(projectcontract.URLPatternsOf(ctx, h.projects, projectID), slug, id, "")
}

func articleDetailPath(patterns map[string]string, slug, id, category string) string {
	if catSlug := strings.Trim(category, "/"); catSlug != "" && slug != "" {
		return articleImportPathPrefix + catSlug + "/" + strings.Trim(slug, "/")
	}
	if p := projectcontract.DetailPath(projectcontract.KindArticle, slug, id, patterns); p != "" {
		return p
	}
	if slug == "" {
		return articleImportPathPrefix + "new"
	}
	return articleImportPathPrefix + slug
}

func articleTemplateOptions(ctx context.Context, h *Handle, projectID string) []contentdto.TemplateOptionResp {
	out := []contentdto.TemplateOptionResp{}
	if h.tpl == nil {
		return out
	}
	list, err := h.tpl.List(ctx, &contenttemplatedto.ListReq{ProjectID: projectID, EntityType: articleEntityType})
	if err != nil {
		return out
	}
	for _, t := range list {
		if t.TemplateRole != contenttemplatecontract.TemplateRoleDetail {
			continue
		}
		if active, err := h.tpl.ResolveTemplateByIDScoped(ctx, projectID, t.ID); err == nil && active != nil {
			out = append(out, contentdto.TemplateOptionResp{ID: t.ID, Name: t.Name, Version: active.Version})
		}
	}
	return out
}
