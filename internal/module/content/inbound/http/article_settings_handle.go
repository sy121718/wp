package contenthttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// ArticleSettingsPageTemplate 是文章设置页：文章类云模板的前端绑定入口。
const ArticleSettingsPageTemplate = "admin/content/article_settings.html"

// articleSettingsErrScene 是文章设置页写操作的失败区标识。
const articleSettingsErrScene = "article-settings"

// ArticleSettingsPage 渲染文章设置页。
func (h *Handle) ArticleSettingsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[contentdto.ArticleSettingsQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	selected, projects, err := contentservice.ArticleProjects(ctx, h.projects, q.ProjectID)
	if err != nil {
		return nil, err
	}
	settings, err := h.svc.GetContentSettings(ctx, selected)
	if err != nil {
		return nil, err
	}
	var list []*contenttemplatedto.TemplateResp
	if h.tpl != nil {
		list, err = h.tpl.List(ctx, &contenttemplatedto.ListReq{ProjectID: selected, EntityType: articleEntityType})
		if err != nil {
			return nil, err
		}
	}
	return c.View(ArticleSettingsPageTemplate, &contentdto.ArticleSettingsPageResp{Projects: projects, SelectedProject: selected, Settings: settings, Binding: contentservice.ArticleTemplateBinding(list)}), nil
}

// ArticleSettingsTemplateBind 把选中的文章类云模板设为该角色的默认模板。
func (h *Handle) ArticleSettingsTemplateBind(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contentdto.ArticleTemplateBindFormReq](c)
	if err != nil {
		return nil, err
	}
	if h.tpl == nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	if _, err := h.tpl.Activate(c.Request().Context(), &contenttemplatedto.ActivateReq{
		ID: form.TemplateID, Scope: &contenttemplatedto.ActivationScope{
			ProjectID: form.ProjectID, EntityType: articleEntityType, TemplateRole: form.Role,
		},
	}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ArticleSettingsSave 保存文章设置（文章列表默认每页条数）。
func (h *Handle) ArticleSettingsSave(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ContentSettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleSettingsErrScene,
			contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	size, aerr := strconv.Atoi(strings.TrimSpace(form.ArticlePageSize))
	if aerr != nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleSettingsErrScene,
			contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if serr := h.svc.SaveContentSettings(c.Request().Context(), strings.TrimSpace(form.ProjectID),
		&contentdto.ContentSettingsResp{ArticlePageSize: size, AllowComments: form.AllowComments == "1"},
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, articleSettingsErrScene, serr)
		return
	}
	pageview.Success(c)
}
