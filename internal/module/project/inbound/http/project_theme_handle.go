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
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// ThemeManagePageTemplate 是主题管理页的模板。
const ThemeManagePageTemplate = "admin/project/theme"

// PageThemePort 是工程主题管理对页面模块的最小端口。
type PageThemePort interface {
	AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error
	ReskinProjectForTheme(ctx context.Context, projectID, themeID string, theme, structure json.RawMessage) error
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

func (h *themeAdminHandle) renderThemeManage(c *web.Ctx, data *projectdto.ThemeManagePageResp) {
	data.NoProjectEmpty = len(data.Projects) == 0 && data.Err.Empty()
	pageview.RenderPage(c, ThemeManagePageTemplate, data)
}

func NewThemeAdminHandle(projects projectcontract.ProjectService, pages PageThemePort,
	blocks blockcontract.BlockService) *themeAdminHandle {
	return &themeAdminHandle{projects: projects, pages: pages, blocks: blocks}
}

func (h *themeAdminHandle) ThemeManage(c *web.Ctx) {
	data := &projectdto.ThemeManagePageResp{}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {

		data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err)
		h.renderThemeManage(c, data)
		return
	}
	query, qerr := binding.ParseQuery[projectdto.ThemeManageQuery](c)
	if qerr != nil {
		data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, qerr)
		h.renderThemeManage(c, data)
		return
	}
	data.Projects = projects
	data.SelectedProjectID = projectcontract.PickSelected(query.Project, projects)
	if data.SelectedProjectID != "" {
		themes, terr := h.projects.ListThemes(c.Request().Context(), data.SelectedProjectID)
		if terr != nil {

			data.Err = projectErrMsg(c, "theme", projectenums.ErrThemeInternal, terr)
			h.renderThemeManage(c, data)
			return
		}
		data.Themes = make([]projectdto.ThemeRowResp, 0, len(themes))
		for _, t := range themes {
			data.Themes = append(data.Themes, projectdto.ThemeRowResp{
				ID: t.ID, ProjectID: t.ProjectID, Name: t.Name, IsActive: t.IsActive,
				CreatedAt: t.CreatedAt.Time().Format("2006-01-02 15:04"),
				UpdatedAt: t.UpdatedAt.Time().Format("2006-01-02 15:04"),
			})
		}
	}
	h.renderThemeManage(c, data)
}

func (h *themeAdminHandle) CreateTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID, name := form.ProjectID, form.Name

	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeProjectIDEmpty, "工程 ID 不能为空"))
		return
	}
	if name == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNameRequired, "主题名称不能为空"))
		return
	}
	theme, err := h.projects.CreateTheme(c.Request().Context(), &projectcontract.ThemeCreateReq{
		ProjectID: projectID, Name: name,
	})
	if err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}

	if err := h.pages.AttachThemeToUnassigned(c.Request().Context(), projectID, theme.ID); err != nil {
		logger.Scene("page").With("project", projectID).With("theme", theme.ID).Warn("回填未挂主题页面失败")
	}
	projectJump(c, true, themeCreatedMsg)
}

func (h *themeAdminHandle) ActivateTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeActivateReq](c)
	if err != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	if form.ID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	id := form.ID
	if err := h.projects.ActivateTheme(c.Request().Context(), &projectcontract.ThemeActivateReq{ID: id}); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}

	theme, err := h.projects.GetTheme(c.Request().Context(), id)
	if err != nil || theme == nil {
		logger.Scene("theme").With("theme_id", id).Error(err, "激活后取主题失败，整站换皮未执行")
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}
	themeJSON, structureJSON, err := themeSnapshots(theme.Settings)
	if err != nil {
		logger.Scene("theme").With("theme_id", theme.ID).Error(err, "序列化主题快照失败")
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}
	if err := h.pages.ReskinProjectForTheme(c.Request().Context(), theme.ProjectID, theme.ID, themeJSON, structureJSON); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}
	h.triggerPresentationThemeRebuild(theme.ProjectID)
	projectJump(c, true, themeActivatedMsg)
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
	if h.presentations != nil {
		if theme, gerr := h.projects.GetTheme(ctx, themeID); gerr == nil && theme != nil && theme.IsActive {
			h.triggerPresentationThemeRebuild(theme.ProjectID)
		}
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

func (h *themeAdminHandle) DeleteTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeActivateReq](c)
	if err != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	if form.ID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	id := form.ID
	projectID := ""
	if theme, err := h.projects.GetTheme(c.Request().Context(), id); err == nil && theme != nil {
		projectID = theme.ProjectID
	}
	if err := h.projects.DeleteTheme(c.Request().Context(), id); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}
	if projectID != "" {
		if active, err := h.projects.GetActiveTheme(c.Request().Context(), projectID); err == nil && active != nil {
			if err := h.pages.AttachThemeToUnassigned(c.Request().Context(), projectID, active.ID); err != nil {
				logger.Scene("page").With("project", projectID).With("theme", active.ID).Warn("删除主题后转挂页面失败")
			}
		}
	}
	projectJump(c, true, themeDeletedMsg)
}

func (h *themeAdminHandle) ThemeRedirect(c *web.Ctx) {
	c.Redirect(http.StatusMovedPermanently, "/admin/themes")
}

var (
	themeCreatedMsg   = projectMsgOf(projectenums.ThemeOKCreated, "主题已创建")
	themeActivatedMsg = projectMsgOf(projectenums.ThemeOKActivated, "主题已激活，该主题下页面已标记待重建")
	themeDeletedMsg   = projectMsgOf(projectenums.ThemeOKDeleted, "主题已删除")
)

func (h *themeAdminHandle) ExportTheme(c *web.Ctx) {
	id := strings.TrimSpace(c.QueryValue("id"))
	if id == "" {
		themeExportError(c, facing.New(projectenums.ErrThemeIDRequired))
		return
	}
	name, settings, err := h.projects.ExportTheme(c.Request().Context(), id)
	if err != nil {
		themeExportError(c, err)
		return
	}
	writeThemeExportFile(c, name, settings)
}

func themeExportError(c *web.Ctx, err error) {
	pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
}

func writeThemeExportFile(c *web.Ctx, name string, settings json.RawMessage) {
	filename := strings.TrimSpace(name)
	if filename == "" {
		filename = "theme"
	}
	filename = strings.NewReplacer("/", "-", "\\", "-", "\"", "", "\n", "", "\r", "").Replace(filename)
	c.SetHeader("Content-Disposition", `attachment; filename="theme-`+filename+`.json"`)
	c.Bytes(http.StatusOK, "application/json; charset=utf-8", settings)
}

func (h *themeAdminHandle) ImportTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeImportReq](c)
	if err != nil || strings.TrimSpace(form.ID) == "" {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, facing.New(projectenums.MsgThemeSettingsInvalid))
		return
	}
	if _, err := h.projects.ImportTheme(c.Request().Context(), form.ID, form.Settings); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	h.refreshThemePages(c, form.ID, nil)
	projectJump(c, true, themeSettingsSavedMsg)
}

func (h *themeAdminHandle) CopyTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeCopyReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	if _, err := h.projects.CopyTheme(c.Request().Context(), form); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err))
		return
	}
	projectJump(c, true, themeCreatedMsg)
}

func (h *themeAdminHandle) PresetTheme(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemePresetReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	if _, err := h.projects.ApplyThemePreset(c.Request().Context(), form.ID, form.Preset); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	theme, _ := h.projects.GetTheme(c.Request().Context(), form.ID)
	if theme != nil {
		h.refreshThemePages(c, theme.ID, theme.Settings)
	}
	projectJump(c, true, themeSettingsSavedMsg)
}
