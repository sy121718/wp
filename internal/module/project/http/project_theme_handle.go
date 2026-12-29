package projecthttp

import (
	"context"
	projectservice "go_wp/internal/module/project/service"
	"net/http"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

// PageThemePort 是工程主题管理对页面模块的最小端口。
type PageThemePort interface {
	AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error
}

type themeAdminHandle struct {
	projects         projectservice.ThemeFormWriter
	list             func(ctx context.Context) (res []projectdto.ProjectResp, err error)
	listThemes       func(ctx context.Context, projectID string) (res []projectdto.ThemeResp, err error)
	createTheme      func(ctx context.Context, req *projectdto.ThemeCreateReq) (res *projectdto.ThemeResp, err error)
	importTheme      func(ctx context.Context, id string, raw json.RawMessage) (*projectdto.ThemeResp, error)
	exportTheme      func(ctx context.Context, id string) (name string, settings json.RawMessage, err error)
	applyThemePreset func(ctx context.Context, themeID, presetKey string) (*projectdto.ThemeResp, error)
	service          *projectservice.Service
	pages            PageThemePort
}

func NewThemeAdminHandle(projects *projectservice.Service, pages PageThemePort) *themeAdminHandle {
	return &themeAdminHandle{
		list:             projects.List,
		listThemes:       projects.ListThemes,
		createTheme:      projects.CreateTheme,
		importTheme:      projects.ImportTheme,
		exportTheme:      projects.ExportTheme,
		applyThemePreset: projects.ApplyThemePreset,
		projects:         projects, service: projects, pages: pages}
}

func (h *themeAdminHandle) ThemeManage(c *web.Ctx) (any, error) {
	query, err := binding.Query[projectdto.ThemeManageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.list(ctx)
	if err != nil {
		return nil, err
	}
	data := &projectdto.ThemeManagePageResp{}
	data.Projects = projects
	data.SelectedProjectID = projectcontract.PickSelected(query.Project, projects)
	if data.SelectedProjectID != "" {
		themes, terr := h.listThemes(ctx, data.SelectedProjectID)
		if terr != nil {
			return nil, terr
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

	return data, nil
}

func (h *themeAdminHandle) CreateTheme(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemeCreateReq](c)
	if err != nil {
		return err
	}
	theme, err := h.createTheme(c.Context(), &projectcontract.ThemeCreateReq{
		ProjectID: form.ProjectID, Name: form.Name,
	})
	if err != nil {
		return err
	}

	if err := h.pages.AttachThemeToUnassigned(c.Context(), form.ProjectID, theme.ID); err != nil {
		logger.Scene("page").With("project", form.ProjectID).With("theme", theme.ID).Warn("回填未挂主题页面失败")
	}
	return nil
}

func (h *themeAdminHandle) DeleteTheme(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemeActivateReq](c)
	if err != nil {
		return err
	}
	if form.ID == "" {
		return facing.WithFallback(projectenums.Err(projectenums.ErrThemeIDRequired), "缺少主题 id")
	}
	if err := h.service.DeleteTheme(c.Context(), form.ID); err != nil {
		return projectFailure(err, projectenums.ErrThemeInternal)
	}
	return nil
}

func (h *themeAdminHandle) ThemeRedirect(c *web.Ctx) (web.Result, error) {
	return web.Redirect(http.StatusMovedPermanently, "/admin/themes"), nil
}

func (h *themeAdminHandle) ExportTheme(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[projectdto.DetailReq](c)
	if err != nil {
		return nil, err
	}
	name, settings, err := h.exportTheme(c.Context(), req.ID)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}
	filename := strings.TrimSpace(name)
	if filename == "" {
		filename = "theme"
	}
	filename = strings.NewReplacer("/", "-", "\\", "-", "\"", "", "\n", "", "\r", "").Replace(filename)
	return web.Attachment("theme-"+filename+".json", "application/json; charset=utf-8", settings), nil
}

func (h *themeAdminHandle) ImportTheme(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemeImportFormReq](c)
	if err != nil {
		return err
	}
	raw := json.RawMessage(strings.TrimSpace(form.Settings))
	if strings.TrimSpace(form.ID) == "" || !json.Valid(raw) {
		return projectenums.Err(projectenums.MsgThemeSettingsInvalid)
	}
	_, err = h.importTheme(c.Context(), form.ID, raw)
	return err
}

func (h *themeAdminHandle) CopyTheme(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemeCopyReq](c)
	if err != nil {
		return err
	}
	if _, err := h.service.CopyTheme(c.Context(), form); err != nil {
		return projectFailure(err, projectenums.ErrThemeInternal)
	}
	return nil
}

func (h *themeAdminHandle) PresetTheme(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemePresetReq](c)
	if err != nil {
		return err
	}
	_, err = h.applyThemePreset(c.Context(), form.ID, form.Preset)
	if err != nil {
		return projectFailure(err, projectenums.ErrThemeInternal)
	}
	return nil
}
