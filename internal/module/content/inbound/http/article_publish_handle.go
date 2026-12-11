package contenthttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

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

func (h *Handle) ArticlePublish(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticlePublishReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id, projectID, urlPath, templateID := form.ID, form.ProjectID, articleURLPath(form.URLPath), form.TemplateID

	if h.publishInstances == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.PublishErrUnavailable))
		return
	}
	if key, missing := articlePublishMissing(projectID, urlPath); missing {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(key))
		return
	}
	inst, err := h.publishInstances.CreateInstance(c.Request().Context(), &presentationdto.CreateInstanceReq{
		EntityType: articleEntityType, EntityID: id,
		URLPath: urlPath, ProjectID: projectID, TemplateID: templateID,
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
	ids, err := h.prepareBulkArticlePublishIDs(req)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if perr := h.publishOneArticle(ctx, req.ProjectID, id); perr != nil {
			return perr
		}
	}
	return nil
}

func (h *Handle) publishOneArticle(ctx context.Context, projectID, id string) error {
	var slug string
	if h.svc != nil {
		got, gerr := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: id})
		if gerr != nil {
			return gerr
		}
		if got != nil {
			slug = got.Slug
		}
	}
	inst, gerr := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		EntityType: articleEntityType, EntityID: id, ProjectID: projectID,
	})
	if gerr == nil && inst != nil && inst.ID != "" {
		_, rerr := h.publishInstances.Rebuild(ctx, &presentationdto.RebuildReq{
			EntityID: id, ProjectID: projectID,
		})
		return rerr
	}
	urlPath := articleDetailDefaultPathForItem(ctx, h, projectID, slug, id)
	if urlPath == "" {
		return contentenums.Err(contentenums.PublishErrNoURLPath)
	}
	_, cerr := h.publishInstances.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		EntityType: articleEntityType, EntityID: id, URLPath: urlPath, ProjectID: projectID,
	})
	return cerr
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
	ids, err := h.prepareBulkArticlePublishIDs(req)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if h.svc != nil {
			if _, gerr := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: id}); gerr != nil {
				return gerr
			}
		}
		inst, gerr := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
			EntityType: articleEntityType, EntityID: id, ProjectID: req.ProjectID,
		})
		if gerr == nil && inst != nil && inst.ID != "" {
			if derr := h.publishInstances.Delete(ctx, &presentationdto.DeleteReq{
				ID: inst.ID, ProjectID: req.ProjectID,
			}); derr != nil {
				return derr
			}
		}
	}
	return nil
}

func (h *Handle) prepareBulkArticlePublishIDs(req *contentdto.ArticleBulkDeleteReq) ([]string, error) {
	if h.publishInstances == nil {
		return nil, contentenums.Err(contentenums.PublishErrUnavailable)
	}
	if uuid.Validate(req.ProjectID) != nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	ids, err := req.NormalizeIDs()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	return ids, nil
}

// articleURLPath 把发布路径归一为站点绝对路径；空串保持空串交由必填校验。
func articleURLPath(p string) string {
	if p != "" && !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// articlePublishMissing 按发布表单的必填顺序给第一条缺项 key；两者都不缺时 missing=false。
func articlePublishMissing(projectID, urlPath string) (key string, missing bool) {
	if projectID == "" {
		return contentenums.PublishErrNoProject, true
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
	if _, err := h.publishInstances.Rebuild(c.Request().Context(), &presentationdto.RebuildReq{EntityID: form.ID, ProjectID: form.ProjectID}); err != nil {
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
		EntityType: articleEntityType, EntityID: form.ID, ProjectID: form.ProjectID,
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
	inst, err := h.publishInstances.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: articleEntityType, EntityID: id, ProjectID: out.ProjectID})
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
			catSlug := strings.Trim(articleStr(got.Data, "categorySlug"), "/")
			if catSlug != "" && slug != "" {
				return articleImportPathPrefix + catSlug + "/" + strings.Trim(slug, "/")
			}
		}
	}
	return articleDetailDefaultPath(ctx, h, projectID, slug, id)
}

func articleDetailDefaultPath(ctx context.Context, h *Handle, projectID, slug, id string) string {
	if p := projectcontract.DetailPathForProject(ctx, h.projects, projectID, projectcontract.KindArticle, slug, id); p != "" {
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
