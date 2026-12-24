package projecthttp

import (
	"context"
	"net/http"
	"strings"
	"time"

	blockcontract "go_wp/internal/module/block/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

// ThemeManagePageTemplate 是主题管理页的模板。
const ThemeManagePageTemplate = "admin/project/theme"

// PageThemePort 是工程主题管理对页面模块的最小端口。
type PageThemePort interface {
	AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error
	MarkStaleForTheme(ctx context.Context, themeID string) (ids []string, err error)
	RebuildStale(ctx context.Context, ids []string) error
}

// PresentationThemePort 是工程主题变更后触发自动发布实例重建的最小端口。
type PresentationThemePort interface {
	RebuildForThemeChange(ctx context.Context, projectID string) error
}

type themeAdminHandle struct {
	projects      projectcontract.ProjectService
	pages         PageThemePort
	presentations PresentationThemePort
	blocks        blockcontract.BlockService
}

func (h *themeAdminHandle) renderThemeManage(c *web.Ctx, data *projectdto.ThemeManagePageResp) web.Result {
	data.NoProjectEmpty = len(data.Projects) == 0 && data.Err.Empty()
	return c.View(ThemeManagePageTemplate, data)
}

func NewThemeAdminHandle(projects projectcontract.ProjectService, pages PageThemePort,
	blocks blockcontract.BlockService) *themeAdminHandle {
	return &themeAdminHandle{projects: projects, pages: pages, blocks: blocks}
}

func (h *themeAdminHandle) ThemeManage(c *web.Ctx) (web.Result, error) {
	data := &projectdto.ThemeManagePageResp{}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err)
		return h.renderThemeManage(c, data), nil
	}
	query, qerr := binding.Query[projectdto.ThemeManageQuery](c)
	if qerr != nil {
		data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, qerr)
		return h.renderThemeManage(c, data), nil
	}
	data.Projects = projects
	data.SelectedProjectID = projectcontract.PickSelected(query.Project, projects)
	if data.SelectedProjectID != "" {
		themes, terr := h.projects.ListThemes(c.Request().Context(), data.SelectedProjectID)
		if terr != nil {
			data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, terr)
			return h.renderThemeManage(c, data), nil
		}
		data.Themes = make([]projectdto.ThemeRowResp, 0, len(themes))
		for _, t := range themes {
			data.Themes = append(data.Themes, projectdto.ThemeRowResp{
				ID: t.ID, ProjectID: t.ProjectID, Name: t.Name,
				CreatedAt: t.CreatedAt.Time().Format("2006-01-02 15:04"),
				UpdatedAt: t.UpdatedAt.Time().Format("2006-01-02 15:04"),
			})
		}
	}
	return h.renderThemeManage(c, data), nil
}

func (h *themeAdminHandle) CreateTheme(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemeCreateReq](c)
	if err != nil {
		return nil, err
	}
	theme, err := h.projects.CreateTheme(c.Request().Context(), &projectcontract.ThemeCreateReq{
		ProjectID: form.ProjectID, Name: form.Name,
	})
	if err != nil {
		return nil, err
	}

	if err := h.pages.AttachThemeToUnassigned(c.Request().Context(), form.ProjectID, theme.ID); err != nil {
		logger.Scene("page").With("project", form.ProjectID).With("theme", theme.ID).Warn("回填未挂主题页面失败")
	}
	return web.SuccessMessage(themeCreatedMsg.Key, themeCreatedMsg.Fallback), nil
}

func (h *themeAdminHandle) triggerPresentationThemeRebuild(projectID string) {
	if h.presentations == nil || strings.TrimSpace(projectID) == "" {
		return
	}
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Scene("theme").With("project_id", projectID).With("panic", recovered).
					Error(nil, "主题变更后实例重建协程发生 panic，已忽略")
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := h.presentations.RebuildForThemeChange(ctx, projectID); err != nil {
			logger.Scene("theme").With("project_id", projectID).
				Error(err, "主题变更后内容发布实例重建失败（实例保持待重建，等下次触发）")
		}
	}()
}

func (h *themeAdminHandle) refreshThemePages(c *web.Ctx, themeID string, _ json.RawMessage) int {
	ctx := c.Request().Context()
	pageIDs, err := h.pages.MarkStaleForTheme(ctx, themeID)
	if err != nil {
		return http.StatusInternalServerError
	}

	if len(pageIDs) > 0 {
		batch := append([]string(nil), pageIDs...)
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Scene("theme").With("theme_id", themeID).With("panic", recovered).
						Error(nil, "主题变更后页面重建协程发生 panic，已忽略")
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := h.pages.RebuildStale(ctx, batch); err != nil {
				logger.Scene("theme").With("theme_id", themeID).With("count", len(batch)).
					Error(err, "主题变更后的自动重建失败（页面保持待重建，等下次触发）")
			}
		}()
	}
	return 0
}

func themeSnapshots(settings json.RawMessage) (themeJSON, structureJSON json.RawMessage, err error) {

	ts, err := builder.ParseThemeSettings(settings)
	if err != nil {
		return nil, nil, err
	}
	themeJSON, err = json.Marshal(ts)
	if err != nil {
		return nil, nil, err
	}

	var s themeSettingsJSON
	if len(settings) > 0 {
		if err = json.Unmarshal(settings, &s); err != nil {
			return nil, nil, err
		}
	}
	fields := map[string]any{}
	if s.HeaderTemplateID != "" {
		fields["headerTemplateId"] = s.HeaderTemplateID
	}
	if s.FooterTemplateID != "" {
		fields["footerTemplateId"] = s.FooterTemplateID
	}
	if len(s.SlotTemplates) > 0 {
		fields["slotTemplates"] = s.SlotTemplates
	}
	structureJSON, err = json.Marshal(fields)
	if err != nil {
		return nil, nil, err
	}
	return themeJSON, structureJSON, nil
}

func (h *themeAdminHandle) DeleteTheme(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemeActivateReq](c)
	if err != nil || form.ID == "" {
		return nil, facing.WithStatus(facing.NewMessage(projectenums.ErrThemeIDRequired, "缺少主题 id"), http.StatusBadRequest)
	}
	if err := h.projects.DeleteTheme(c.Request().Context(), form.ID); err != nil {
		return nil, themeErr(err)
	}
	return web.SuccessMessage(themeDeletedMsg.Key, themeDeletedMsg.Fallback), nil
}

func (h *themeAdminHandle) ThemeRedirect(c *web.Ctx) {
	c.Redirect(http.StatusMovedPermanently, "/admin/themes")
}

var (
	themeCreatedMsg   = projectMsgOf(projectenums.ThemeOKCreated, "主题已创建")
	themeActivatedMsg = projectMsgOf(projectenums.ThemeOKActivated, "主题已激活，该主题下页面已标记待重建")
	themeDeletedMsg   = projectMsgOf(projectenums.ThemeOKDeleted, "主题已删除")
)

func (h *themeAdminHandle) ExportTheme(c *web.Ctx) (web.Result, error) {
	id := strings.TrimSpace(c.QueryValue("id"))
	if id == "" {
		return nil, facing.WithStatus(facing.New(projectenums.ErrThemeIDRequired), http.StatusBadRequest)
	}
	name, settings, err := h.projects.ExportTheme(c.Request().Context(), id)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	filename := strings.TrimSpace(name)
	if filename == "" {
		filename = "theme"
	}
	filename = strings.NewReplacer("/", "-", "\\", "-", "\"", "", "\n", "", "\r", "").Replace(filename)
	c.SetHeader("Content-Disposition", `attachment; filename="theme-`+filename+`.json"`)
	c.Bytes(http.StatusOK, "application/json; charset=utf-8", settings)
	return nil, nil
}

func (h *themeAdminHandle) ImportTheme(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemeImportFormReq](c)
	if err != nil {
		return nil, err
	}
	raw := json.RawMessage(strings.TrimSpace(form.Settings))
	if strings.TrimSpace(form.ID) == "" || !json.Valid(raw) {
		return nil, facing.WithStatus(facing.New(projectenums.MsgThemeSettingsInvalid), http.StatusBadRequest)
	}
	if _, err := h.projects.ImportTheme(c.Request().Context(), form.ID, raw); err != nil {
		return nil, err
	}
	h.refreshThemePages(c, form.ID, nil)
	return web.SuccessMessage(themeSettingsSavedMsg.Key, themeSettingsSavedMsg.Fallback), nil
}

func (h *themeAdminHandle) CopyTheme(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemeCopyReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.projects.CopyTheme(c.Request().Context(), form); err != nil {
		return nil, themeErr(err)
	}
	return web.SuccessMessage(themeCreatedMsg.Key, themeCreatedMsg.Fallback), nil
}

func (h *themeAdminHandle) PresetTheme(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemePresetReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.projects.ApplyThemePreset(c.Request().Context(), form.ID, form.Preset); err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	theme, _ := h.projects.GetTheme(c.Request().Context(), form.ID)
	if theme != nil {
		h.refreshThemePages(c, theme.ID, theme.Settings)
	}
	return web.SuccessMessage(themeSettingsSavedMsg.Key, themeSettingsSavedMsg.Fallback), nil
}
