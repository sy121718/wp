package contenthttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/internal/siteurl"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

const (
	articlePublishedText      = contentenums.PublishOkPublished
	articleRebuiltText        = contentenums.PublishOkRebuilt
	articleURLUpdatedText     = contentenums.PublishOkURLUpdated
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

func articlePublishTr(trs []func(key, fallback string) string) func(key, fallback string) string {
	if len(trs) > 0 && trs[0] != nil {
		return trs[0]
	}
	return func(_, fallback string) string { return fallback }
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
	articleNoProjectText:                      "请先选择这篇文章属于哪个站点工程。",
	articleNoURLPathText:                      "请填写文章详情页的访问路径。",
	articleNoTemplatePickText:                 "请选择一套文章详情模板。",
	articleNoTemplateHint:                     "这个站还没有「文章详情模板」（entityType=article 的内容模板），所以现在没有东西可以渲染这篇文章。模板的建立与内容编辑链路目前没有后台入口，需要先建一套 article 类型的内容模板，再回来发布。",
	articlePublishUnavailableText:             "发布能力未装配，请联系管理员。",
	articlePublishDepsMissingText:             "发布能力未装配（装配缺陷），本页只显示文章内容。",
	articleNewPathRequiredText:                "请填写新的访问路径。",
	articleSaveFirstHint:                      "先保存这篇文章，再回来看发布状态。",
}

func (h *articlePageHandle) ArticlePublish(c *gin.Context) {
	form, err := binding.ParseForm[contentdto.ArticlePublishReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id, projectID, urlPath, templateID := form.ID, form.ProjectID, form.URLPath, form.TemplateID

	if h.instances == nil {
		articleEditJump(c, false, id, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if projectID == "" {
		articleEditJump(c, false, id, articlePublishTextMsg(articleNoProjectText))
		return
	}
	if urlPath == "" {
		articleEditJump(c, false, id, articlePublishTextMsg(articleNoURLPathText))
		return
	}
	if !strings.HasPrefix(urlPath, "/") {

		urlPath = "/" + urlPath
	}
	if _, err := h.instances.CreateInstance(c.Request.Context(), &presentationdto.CreateInstanceReq{
		EntityType: articleEntityType, EntityID: id,
		URLPath: urlPath, ProjectID: projectID, TemplateID: templateID,
	}); err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articlePublishedText))
}

func (h *articlePageHandle) ArticleRebuild(c *gin.Context) {
	form, err := binding.ParseForm[contentdto.ArticleDeleteReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleErrScene, contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	id := form.ID
	if h.instances == nil {
		articleEditJump(c, false, id, articlePublishTextMsg(articlePublishUnavailableText))
		return
	}
	if _, err := h.instances.Rebuild(c.Request.Context(), &presentationdto.RebuildReq{EntityID: id}); err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articleRebuiltText))
}

func (h *articlePageHandle) ArticleUpdateURL(c *gin.Context) {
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
	if _, err := h.instances.UpdateURL(c.Request.Context(), &presentationdto.UpdateURLReq{
		EntityType:   articleEntityType,
		EntityID:     id,
		NewPath:      form.NewPath,
		WithRedirect: form.WithRedirect,
	}); err != nil {
		articleEditJump(c, false, id, articlePublishErrMsg(c, err))
		return
	}
	articleEditJump(c, true, id, articlePublishTextMsg(articleURLUpdatedText))
}

func articlePublishView(ctx context.Context, h *articlePageHandle, id, slug string, projectOptions []OptionResp) ArticlePublishBlockResp {
	if strings.TrimSpace(id) == "" {
		return articlePublishUnavailable(articlePublishHintMsg(articleSaveFirstHint))
	}
	if h.instances == nil {
		return articlePublishUnavailable(articlePublishHintMsg(articlePublishDepsMissingText))
	}

	out := ArticlePublishBlockResp{PublishConfigured: true}
	inst, err := h.instances.GetByEntity(ctx, &presentationdto.GetByEntityReq{
		EntityType: articleEntityType, EntityID: id,
	})
	if err == nil && inst != nil && strings.TrimSpace(inst.URLPath) != "" {
		out.Published = true
		out.URLPath = inst.URLPath
		out.PublicURL = articlePublicURL(inst.URLPath)
		out.Stale = inst.Stale
		out.Status = inst.Status
		return out
	}

	out.DefaultURLPath = articleDetailDefaultPath(ctx, h, projectOptions, slug, id)
	out.Projects = projectOptions
	templates := articleTemplateOptions(ctx, h)
	out.Templates = templates
	out.HasTemplates = len(templates) > 0
	out.NoTemplateHint = articlePublishHintMsg(articleNoTemplateHint)
	return out
}

func articlePublishUnavailable(hint articleMsg) ArticlePublishBlockResp {

	return ArticlePublishBlockResp{
		PublishHint: hint,

		NoTemplateHint: articlePublishHintMsg(""),
	}
}

func articleDetailDefaultPath(ctx context.Context, h *articlePageHandle,
	projectOptions []OptionResp, slug, id string) string {
	if len(projectOptions) > 0 {
		if pid := projectOptions[0].ID; pid != "" {
			if p := siteurl.DetailPathForProject(ctx, h.projects, pid, siteurl.KindArticle, slug, id); p != "" {
				return p
			}
		}
	}
	if slug == "" {
		return articleImportPathPrefix + "new"
	}
	return articleImportPathPrefix + slug
}

func articleTemplateOptions(ctx context.Context, h *articlePageHandle) []TemplateOptionResp {
	out := []TemplateOptionResp{}
	if h.templates == nil {
		return out
	}
	list, err := h.templates.List(ctx, &contenttemplatedto.ListReq{EntityType: articleEntityType})
	if err != nil {
		return out
	}
	for _, t := range list {
		out = append(out, TemplateOptionResp{ID: t.ID, Name: t.Name, Version: t.DraftVersion})
	}
	return out
}

func articlePublishErrMsg(c *gin.Context, err error) articleMsg {
	return articleErrMsgOf(c, articlePublishFallbacks, err)
}

const (
	articlePublishPath  = "/admin/articles/publish"
	articleRebuildPath  = "/admin/articles/rebuild"
	articleListPath     = "/admin/articles"
	articleEditPagePath = "/admin/articles/edit"
)

type ArticlePublishBlockResp struct {
	PublishConfigured bool
	PublishHint       any
	Published         bool
	URLPath           string
	PublicURL         string
	Stale             bool
	Status            string
	DefaultURLPath    string

	Projects       []OptionResp
	Templates      []TemplateOptionResp
	HasTemplates   bool
	NoTemplateHint any
}
