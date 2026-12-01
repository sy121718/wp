package projecthttp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	blockcontract "go_wp/internal/module/block/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
)

// ThemeManagePageTemplate 是主题管理页的模板。
const ThemeManagePageTemplate = "admin/project/theme"

const (
	themePageMsgTitle = "MsgThemesTitle"
)

// PageThemePort 是工程主题管理对页面模块的最小端口。
type PageThemePort interface {
	AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error
	ReskinProjectForTheme(ctx context.Context, projectID, themeID string, theme, structure json.RawMessage) error
	RefreshThemeForTheme(ctx context.Context, themeID string, theme json.RawMessage) error
	RefreshStructureForTheme(ctx context.Context, themeID string, structure json.RawMessage) error
	MarkStaleForTheme(ctx context.Context, themeID string) (ids []string, err error)
	RebuildStale(ctx context.Context, ids []string) error
}

type themeAdminHandle struct {
	projects projectcontract.ProjectService
	pages    PageThemePort
	blocks   blockcontract.BlockService
}

func (h *themeAdminHandle) renderThemeManage(c *gin.Context, data *projectdto.ThemeManagePageResp) {
	data.NoProjectEmpty = len(data.Projects) == 0 && data.Err.Empty()
	pageview.RenderPage(c, ThemeManagePageTemplate, data)
}

func NewThemeAdminHandle(projects projectcontract.ProjectService, pages PageThemePort,
	blocks blockcontract.BlockService) *themeAdminHandle {
	return &themeAdminHandle{projects: projects, pages: pages, blocks: blocks}
}

func (h *themeAdminHandle) ThemeManage(c *gin.Context) {
	data := &projectdto.ThemeManagePageResp{
		Title: themePageMsgTitle,
	}
	projects, err := h.projects.List(c.Request.Context())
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
		themes, terr := h.projects.ListThemes(c.Request.Context(), data.SelectedProjectID)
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

func (h *themeAdminHandle) CreateTheme(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.ThemeCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID, name := form.ProjectID, form.Name
	back := themesBack(c)

	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeProjectIDEmpty, "工程 ID 不能为空"),
			back, themesBackMsg)
		return
	}
	if name == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNameRequired, "主题名称不能为空"),
			back, themesBackMsg)
		return
	}
	theme, err := h.projects.CreateTheme(c.Request.Context(), &projectcontract.ThemeCreateReq{
		ProjectID: projectID, Name: name,
	})
	if err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}

	if err := h.pages.AttachThemeToUnassigned(c.Request.Context(), projectID, theme.ID); err != nil {
		logger.Scene("page").With("project", projectID).With("theme", theme.ID).Warn("回填未挂主题页面失败")
	}
	projectJump(c, true, themeCreatedMsg, back, themesBackMsg)
}

func (h *themeAdminHandle) ActivateTheme(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.ThemeActivateReq](c)
	if err != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	if form.ID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	id := form.ID
	back := themesBack(c)
	if err := h.projects.ActivateTheme(c.Request.Context(), &projectcontract.ThemeActivateReq{ID: id}); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}

	theme, err := h.projects.GetTheme(c.Request.Context(), id)
	if err != nil || theme == nil {
		logger.Scene("theme").With("theme_id", id).Error(err, "激活后取主题失败，整站换皮未执行")
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}
	themeJSON, structureJSON, err := themeSnapshots(theme.Settings)
	if err != nil {
		logger.Scene("theme").With("theme_id", theme.ID).Error(err, "序列化主题快照失败")
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}
	if err := h.pages.ReskinProjectForTheme(c.Request.Context(), theme.ProjectID, theme.ID, themeJSON, structureJSON); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}
	projectJump(c, true, themeActivatedMsg, back, themesBackMsg)
}

func (h *themeAdminHandle) refreshThemePages(c *gin.Context, themeID string, settingsJSON json.RawMessage) int {
	ctx := c.Request.Context()
	themeJSON, structureJSON, err := themeSnapshots(settingsJSON)
	if err != nil {
		logger.Scene("theme").With("theme_id", themeID).Error(err, "序列化主题快照失败")
		return http.StatusInternalServerError
	}

	if err := h.pages.RefreshThemeForTheme(ctx, themeID, themeJSON); err != nil {
		return http.StatusInternalServerError
	}
	if err := h.pages.RefreshStructureForTheme(ctx, themeID, structureJSON); err != nil {
		return http.StatusInternalServerError
	}
	pageIDs, err := h.pages.MarkStaleForTheme(ctx, themeID)
	if err != nil {
		return http.StatusInternalServerError
	}

	if len(pageIDs) > 0 {
		batch := append([]string(nil), pageIDs...)
		go func() {

			if err := h.pages.RebuildStale(context.Background(), batch); err != nil {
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

func (h *themeAdminHandle) DeleteTheme(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.ThemeActivateReq](c)
	if err != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	if form.ID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	id := form.ID
	back := themesBack(c)
	projectID := ""
	if theme, err := h.projects.GetTheme(c.Request.Context(), id); err == nil && theme != nil {
		projectID = theme.ProjectID
	}
	if err := h.projects.DeleteTheme(c.Request.Context(), id); err != nil {
		projectJump(c, false, projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err),
			back, themesBackMsg)
		return
	}
	if projectID != "" {
		if active, err := h.projects.GetActiveTheme(c.Request.Context(), projectID); err == nil && active != nil {
			if err := h.pages.AttachThemeToUnassigned(c.Request.Context(), projectID, active.ID); err != nil {
				logger.Scene("page").With("project", projectID).With("theme", active.ID).Warn("删除主题后转挂页面失败")
			}
		}
	}
	projectJump(c, true, themeDeletedMsg, back, themesBackMsg)
}

func (h *themeAdminHandle) ThemeRedirect(c *gin.Context) {
	c.Redirect(http.StatusMovedPermanently, "/admin/themes")
}

func themesBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), "/admin/themes", "/admin", "project", themesBackKeys...)
}

func themeSettingsBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), "/admin/themes/settings", "/admin", "project", themeSettingsBackKeys...)
}

var (
	themesBackKeys        = []string{"project"}
	themeSettingsBackKeys = []string{"id"}
)

var (
	themesBackMsg        = projectMsg{Key: themePageMsgTitle, Fallback: "主题管理"}
	themeSettingsBackMsg = projectMsg{Key: themeSettingsMsgTitle, Fallback: "主题设置"}

	themeCreatedMsg   = projectMsg{Key: projectenums.ThemeOKCreated, Fallback: "主题已创建"}
	themeActivatedMsg = projectMsg{Key: projectenums.ThemeOKActivated, Fallback: "主题已激活，该主题下页面已标记待重建"}
	themeDeletedMsg   = projectMsg{Key: projectenums.ThemeOKDeleted, Fallback: "主题已删除"}
)
