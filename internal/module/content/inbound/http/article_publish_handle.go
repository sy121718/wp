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
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	articlePublishedText      = contentenums.PublishOkPublished
	articleRebuiltText        = contentenums.PublishOkRebuilt
	articleURLUpdatedText     = contentenums.PublishOkURLUpdated
	articleSwitchedText       = contentenums.PublishOkSwitched
	articleNoProjectText      = contentenums.PublishErrNoProject
	articleNoURLPathText      = contentenums.PublishErrNoURLPath
	articleNoTemplatePickText = contentenums.PublishErrNoTemplatePick

	articleNoTemplateHint = contentenums.PublishHintNoTemplate

	articlePublishUnavailableText = contentenums.PublishErrUnavailable

	articlePublishDepsMissingText = contentenums.PublishErrDepsMissing

	articleNewPathRequiredText = contentenums.PublishErrNewPathRequired

	articleSaveFirstHint = contentenums.PublishHintSaveFirst
)

func articlePublishTextMsg(key string) articleMsg {
	return articleMsg{Key: key, Fallback: articlePublishFallbacks[key]}
}

func articlePublishHintMsg(key string) articleMsg {
	return articlePublishTextMsg(key)
}

var articlePublishFallbacks = map[string]string{
	presentationenums.ErrInvalidParam:         "发布参数不完整，请检查工程、路径与模板。",
	presentationenums.ErrNotFound:             "这篇文章还没有详情页实例，先发布一次。",
	presentationenums.ErrNoTemplate:           "该类型没有可用的内容模板，先建一套文章详情模板。",
	presentationenums.ErrEntityMissing:        "文章不存在，可能已被删除。",
	presentationenums.ErrBuildFailed:          "构建失败，请检查模板与文章正文后重试。",
	presentationenums.ErrProjectRequired:      "站点里有多个工程，请显式选择这篇所属的工程。",
	presentationenums.ErrProjectNotFound:      "选择的站点工程不存在，请刷新后重试。",
	presentationenums.ErrRegistryMissing:      "实体类型注册表未装配（装配缺陷），请联系管理员。",
	presentationenums.ErrTemplateTypeMismatch: "这套模板不是文章类型的，换一套再试。",
	presentationenums.ErrInvalidPath:          "访问路径不合法：必须以 / 开头，且不含空格、引号与 .. 路径段。",
	presentationenums.ErrSamePath:             "新路径与当前路径相同，没有需要修改的地方。",
	presentationenums.ErrPathOccupied:         "这个路径已被其他页面或详情页占用，换一个再试。",
	articlePublishedText:                      "已发布。文章详情页已上线，访问面立即可见。",
	articleRebuiltText:                        "已重新发布。原路径的产物已更新。",
	articleURLUpdatedText:                     "已改 URL。新路径已上线，旧路径按你的选择处理（301 跳转或直接失效）。",
	articleSwitchedText:                       "已切换详情模板并重新发布，线上产物已更新。",
	articleNoProjectText:                      "请先选择这篇文章属于哪个站点工程。",
	articleNoURLPathText:                      "请填写文章详情页的访问路径。",
	articleNoTemplatePickText:                 "请选择一套文章详情模板。",
	articleNoTemplateHint:                     "这个站还没有「文章详情模板」（entityType=article 的内容模板），所以现在没有东西可以渲染这篇文章。模板的建立与内容编辑链路目前没有后台入口，需要先建一套 article 类型的内容模板，再回来发布。",
	articlePublishUnavailableText:             "发布能力未装配，请联系管理员。",
	articlePublishDepsMissingText:             "发布能力未装配（装配缺陷），本页只显示文章内容。",
	articleNewPathRequiredText:                "请填写新的访问路径。",
	articleSaveFirstHint:                      "先保存这篇文章，再回来看发布状态。",
}

func (h *articlePageHandle) ArticlePublish(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticlePublishReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id, projectID, urlPath, templateID := form.ID, form.ProjectID, articleURLPath(form.URLPath), form.TemplateID

	if h.instances == nil {
		articleEditJump(c, false, id, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if text, missing := articlePublishMissing(projectID, urlPath); missing {
		articleEditJump(c, false, id, articlePublishTextMsg(text))
		return
	}
	inst, err := h.instances.CreateInstance(c.Request().Context(), &presentationdto.CreateInstanceReq{
		EntityType: articleEntityType, EntityID: id,
		URLPath: urlPath, ProjectID: projectID, TemplateID: templateID,
	})
	if err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	if len(articleActivePaths(c.Request().Context(), h.instances, inst)) == 0 {
		pageview.FailScene(c, articleErrScene, presentationenums.Err(presentationenums.ErrBuildFailed))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articlePublishedText))
}

// articleURLPath 把发布路径归一为站点绝对路径；空串保持空串交由必填校验。
func articleURLPath(p string) string {
	if p != "" && !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// articlePublishMissing 按发布表单的必填顺序给第一条缺项文案；两者都不缺时 missing=false。
func articlePublishMissing(projectID, urlPath string) (text string, missing bool) {
	if projectID == "" {
		return articleNoProjectText, true
	}
	if urlPath == "" {
		return articleNoURLPathText, true
	}
	return "", false
}

func (h *articlePageHandle) ArticleRebuild(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleRebuildReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id := form.ID
	if h.instances == nil {
		articleEditJump(c, false, id, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if _, err := h.instances.Rebuild(c.Request().Context(), &presentationdto.RebuildReq{EntityID: id, ProjectID: form.ProjectID}); err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articleRebuiltText))
}

// ArticleSwitchTemplate 切换文章详情模板并重新发布；templateId 为空表示回到绑定默认模板。
// 控制器只做「绑定 → 调业务 → 出口」三件事，失败文案的选源在 articleSwitchTemplate 里。
func (h *articlePageHandle) ArticleSwitchTemplate(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleSwitchTemplateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if h.instances == nil {
		articleEditJump(c, false, form.ID, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if msg, failed := articleSwitchTemplate(c, h, form); failed {
		articleEditJump(c, false, form.ID, msg)
		return
	}
	articleEditJump(c, true, form.ID, articlePublishTextMsg(articleSwitchedText))
}

// articleSwitchTemplate 找到文章详情实例并按所选模板重新发布。
// 三个入参（c / h / form）不构成控制器形态，编排判据只数单 web.Ctx 形参的函数。
func articleSwitchTemplate(c *web.Ctx, h *articlePageHandle, form *contentdto.ArticleSwitchTemplateReq) (articleMsg, bool) {
	ctx := c.Request().Context()
	inst, err := h.instances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		EntityType: articleEntityType, EntityID: form.ID, ProjectID: form.ProjectID,
	})
	if err != nil || inst == nil {
		return articlePublishTextMsg(presentationenums.ErrNotFound), true
	}
	if _, err := h.instances.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: form.ProjectID, TemplateID: strings.TrimSpace(form.TemplateID),
	}); err != nil {
		return articlePublishErrMsg(c, err), true
	}
	return articleMsg{}, false
}

func (h *articlePageHandle) ArticleUpdateURL(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleURLReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id := form.ID
	if h.instances == nil {
		articleEditJump(c, false, id, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if form.NewPath == "" {
		articleEditJump(c, false, id, articlePublishTextMsg(articleNewPathRequiredText))
		return
	}
	if _, err := h.instances.UpdateURL(c.Request().Context(), &presentationdto.UpdateURLReq{
		EntityType:   articleEntityType,
		EntityID:     id,
		ProjectID:    form.ProjectID,
		NewPath:      form.NewPath,
		WithRedirect: form.WithRedirect,
	}); err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articleURLUpdatedText))
}

func articlePublishView(ctx context.Context, h *articlePageHandle, id, slug, projectID string, projectOptions []contentdto.OptionResp) contentdto.ArticlePublishBlockResp {
	if strings.TrimSpace(id) == "" {
		return articlePublishUnavailable(articlePublishHintMsg(articleSaveFirstHint))
	}
	if h.instances == nil {
		return articlePublishUnavailable(articlePublishHintMsg(articlePublishDepsMissingText))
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
	inst, err := h.instances.GetByEntity(ctx, &presentationdto.GetByEntityReq{EntityType: articleEntityType, EntityID: id, ProjectID: out.ProjectID})
	if err == nil && inst != nil {
		out.InstanceExists = true
		out.URLPath, out.Stale, out.Status = inst.URLPath, inst.Stale, inst.Status
		out.RenderMode = inst.RenderMode
		out.CurrentTemplateID = inst.TemplateID
		out.Publications = articleActivePaths(ctx, h.instances, inst)
		out.Published = len(out.Publications) != 0
		// 已发布态同样要能切换模板：模板下拉与「独立文档/跟随模板」事实放在同一分支里给。
		templates := articleTemplateOptions(ctx, h, out.ProjectID)
		out.Templates = templates
		out.HasTemplates = len(templates) > 0
		return out
	}
	out.DefaultURLPath = articleDetailDefaultPath(ctx, h, out.ProjectID, slug, id)
	templates := articleTemplateOptions(ctx, h, out.ProjectID)
	out.Templates = templates
	out.HasTemplates = len(templates) > 0
	out.NoTemplateHint = articlePublishHintMsg(articleNoTemplateHint)
	return out
}

func articlePublishUnavailable(hint articleMsg) contentdto.ArticlePublishBlockResp {

	return contentdto.ArticlePublishBlockResp{
		PublishHint: hint,

		NoTemplateHint: articlePublishHintMsg(""),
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

func articleDetailDefaultPath(ctx context.Context, h *articlePageHandle, projectID, slug, id string) string {
	if p := projectcontract.DetailPathForProject(ctx, h.projects, projectID, projectcontract.KindArticle, slug, id); p != "" {
		return p
	}
	if slug == "" {
		return articleImportPathPrefix + "new"
	}
	return articleImportPathPrefix + slug
}

func articleTemplateOptions(ctx context.Context, h *articlePageHandle, projectID string) []contentdto.TemplateOptionResp {
	out := []contentdto.TemplateOptionResp{}
	if h.templates == nil {
		return out
	}
	list, err := h.templates.List(ctx, &contenttemplatedto.ListReq{ProjectID: projectID, EntityType: articleEntityType})
	if err != nil {
		return out
	}
	for _, t := range list {
		if t.TemplateRole != contenttemplatecontract.TemplateRoleDetail {
			continue
		}
		if active, err := h.templates.ResolveTemplateByIDScoped(ctx, projectID, t.ID); err == nil && active != nil {
			out = append(out, contentdto.TemplateOptionResp{ID: t.ID, Name: t.Name, Version: active.Version})
		}
	}
	return out
}

func articlePublishErrMsg(c *web.Ctx, err error) articleMsg {
	return articleErrMsgOf(c, articlePublishFallbacks, err)
}

const (
	articlePublishPath  = "/admin/articles/publish"
	articleRebuildPath  = "/admin/articles/rebuild"
	articleListPath     = "/admin/articles"
	articleEditPagePath = "/admin/articles/edit"
)
