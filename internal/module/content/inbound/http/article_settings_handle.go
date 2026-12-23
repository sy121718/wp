package contenthttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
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
func (h *Handle) ArticleSettingsPage(c *web.Ctx) {
	ctx := c.Request().Context()
	q, err := binding.ParseQuery[contentdto.ArticleSettingsQuery](c)
	if err != nil {
		q = &contentdto.ArticleSettingsQuery{}
	}
	data, derr := h.articleSettingsPageData(ctx, q.ProjectID)
	if derr != nil {
		pageview.FailScene(c, articleSettingsErrScene, derr)
		return
	}
	pageview.RenderPage(c, ArticleSettingsPageTemplate, data)
}

// ArticleSettingsTemplateBind 把选中的文章类云模板设为该角色的默认模板。
func (h *Handle) ArticleSettingsTemplateBind(c *web.Ctx) {
	form, err := binding.ParseForm[contentdto.ArticleTemplateBindFormReq](c)
	if err != nil || (form.Role != contenttemplatecontract.TemplateRoleDetail &&
		form.Role != contenttemplatecontract.TemplateRoleArchive) {
		pageview.FailStatus(c, http.StatusBadRequest, articleSettingsErrScene,
			contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if h.tpl == nil {
		pageview.FailStatus(c, http.StatusBadRequest, articleSettingsErrScene,
			contentenums.Err(contentenums.ErrInvalidParam))
		return
	}
	if _, aerr := h.tpl.Activate(c.Request().Context(),
		&contenttemplatedto.ActivateReq{ID: form.TemplateID}); aerr != nil {
		pageview.FailScene(c, articleSettingsErrScene, aerr)
		return
	}
	pageview.Success(c)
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

// articleSettingsPageData 组装文章设置页事实：工程选择 + 按角色分组的云模板。
func (h *Handle) articleSettingsPageData(ctx context.Context, rawProject string) (*contentdto.ArticleSettingsPageResp, error) {
	projects := articleProjectOptions(ctx, h)
	selected := articleProjectOrDefault(rawProject, projects)
	out := &contentdto.ArticleSettingsPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Binding:         &contentdto.ArticleTemplateBindingResp{},
	}
	if h.svc != nil {
		if settings, serr := h.svc.GetContentSettings(ctx, selected); serr == nil {
			out.Settings = settings
		}
	}
	if h.tpl == nil {
		return out, nil
	}
	list, err := h.tpl.List(ctx, &contenttemplatedto.ListReq{
		ProjectID: selected, EntityType: articleEntityType,
	})
	if err != nil {
		return nil, err
	}
	out.Binding = buildArticleTemplateBindingResp(list)
	return out, nil
}

// buildArticleTemplateBindingResp 按角色拆分文章类模板并标出默认项。
func buildArticleTemplateBindingResp(list []*contenttemplatedto.TemplateResp) *contentdto.ArticleTemplateBindingResp {
	out := &contentdto.ArticleTemplateBindingResp{
		DetailOptions:  []*contenttemplatedto.TemplateResp{},
		ArchiveOptions: []*contenttemplatedto.TemplateResp{},
	}
	for _, tpl := range list {
		if tpl == nil {
			continue
		}
		switch tpl.TemplateRole {
		case contenttemplatecontract.TemplateRoleDetail:
			out.DetailOptions = append(out.DetailOptions, tpl)
			if tpl.IsDefault {
				out.DetailDefault = tpl
			}
		case contenttemplatecontract.TemplateRoleArchive:
			out.ArchiveOptions = append(out.ArchiveOptions, tpl)
			if tpl.IsDefault {
				out.ArchiveDefault = tpl
			}
		}
	}
	return out
}
