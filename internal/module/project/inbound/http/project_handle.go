package projecthttp

import (
	"errors"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type Handle struct {
	svc projectcontract.ProjectService
}

func NewHandle(svc projectcontract.ProjectService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return nil, projectErr(err)
	}
	return web.OKMsg(projectenums.MsgProjectCreated, res), nil
}

func (h *Handle) List(c *web.Ctx) (web.Result, error) {
	res, err := h.svc.List(c.Request().Context())
	if err != nil {
		return nil, projectErr(err)
	}
	return web.OK(res), nil
}

func (h *Handle) Detail(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[projectdto.DetailReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Detail(c.Request().Context(), req)
	if err != nil {
		return nil, projectErr(err)
	}
	return web.OK(res), nil
}

func (h *Handle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		return nil, projectErr(err)
	}
	return web.OKMsg(projectenums.MsgProjectUpdated, res), nil
}

func projectErr(err error) error {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, projectservice.ErrProjectNotFound):
		status = http.StatusNotFound
	case errors.Is(err, projectservice.ErrInvalidName),
		errors.Is(err, projectservice.ErrInvalidSettings),
		errors.Is(err, projectservice.ErrInvalidParam):
		status = http.StatusBadRequest
	default:
		logger.Scene("project").Error(err, "工程操作失败")
		err = facing.New(projectenums.ErrProjectInternal)
	}
	return facing.WithStatus(err, status)
}

type ThemeHandle struct {
	svc *projectservice.Service
}

func themeErr(err error) error {
	status, key := projectErrStatusText(err, projectenums.ErrThemeInternal)
	if status == http.StatusInternalServerError {
		logger.Scene("theme").Error(err, "主题操作失败")
	}
	return facing.WithStatus(facing.New(key), status)
}

func (h *ThemeHandle) List(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[projectdto.ThemeProjectQuery](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(projectenums.ErrThemeProjectIDEmpty), http.StatusBadRequest)
	}
	res, err := h.svc.ListThemes(c.Request().Context(), query.ProjectID)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}

func (h *ThemeHandle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemeCreateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CreateTheme(c.Request().Context(), req)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}

func (h *ThemeHandle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemeUpdateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.UpdateTheme(c.Request().Context(), req)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}

func (h *ThemeHandle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemeActivateReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteTheme(c.Request().Context(), req.ID); err != nil {
		return nil, themeErr(err)
	}
	return web.OK(nil), nil
}

func projectErrStatusText(err error, fallbackKey string) (status int, key string) {
	switch {
	case err == nil:
		return http.StatusInternalServerError, fallbackKey

	case errors.Is(err, projectservice.ErrThemeNotFound):
		return http.StatusNotFound, projectenums.ErrThemeNotFound
	case errors.Is(err, projectservice.ErrThemeNameRequired):
		return http.StatusBadRequest, projectenums.ErrThemeNameRequired
	case errors.Is(err, projectservice.ErrThemeDuplicateName):
		return http.StatusBadRequest, projectenums.ErrThemeDuplicateName
	case errors.Is(err, projectservice.ErrThemeProjectIDEmpty):
		return http.StatusBadRequest, projectenums.ErrThemeProjectIDEmpty
	case errors.Is(err, projectservice.ErrInvalidThemeSettings):
		return http.StatusBadRequest, projectenums.ErrInvalidThemeSettings
	case errors.Is(err, projectservice.ErrThemeProjectRequired):
		return http.StatusBadRequest, projectenums.ErrProjectRequired

	case errors.Is(err, projectservice.ErrProjectNotFound):
		return http.StatusNotFound, projectenums.ErrProjectNotFound
	case errors.Is(err, projectservice.ErrInvalidName):
		return http.StatusBadRequest, projectenums.ErrInvalidName
	case errors.Is(err, projectservice.ErrInvalidSettings):
		return http.StatusBadRequest, projectenums.ErrInvalidSettings
	case errors.Is(err, projectservice.ErrInvalidParam):
		return http.StatusBadRequest, projectenums.ErrInvalidParam

	case errors.Is(err, projectservice.ErrLocaleNoTranslations):
		return http.StatusBadRequest, projectenums.ErrLocaleNoTranslations
	case errors.Is(err, projectservice.ErrLocaleInvalid):
		return http.StatusBadRequest, projectenums.ErrLocaleInvalid
	case errors.Is(err, projectservice.ErrLangURLModeInvalid):
		return http.StatusBadRequest, projectenums.ErrLangURLModeInvalid
	case errors.Is(err, projectservice.ErrLocaleRetireNeeded):
		return http.StatusConflict, projectenums.ErrLocaleRetireNeeded
	case errors.Is(err, projectservice.ErrLocaleRetireFailed):
		return http.StatusInternalServerError, projectenums.ErrLocaleRetireFailed

	default:

		return http.StatusInternalServerError, fallbackKey
	}
}

func projectErrMsg(c *web.Ctx, scene, fallbackKey string, err error) facing.Msg {
	status, key := projectErrStatusText(err, fallbackKey)
	if err != nil && status == http.StatusInternalServerError {
		logger.Scene(scene).With("user_id", builtin.CurrentUserID(c)).
			With("path", c.Request().URL.Path).Error(err, "项目域页面操作失败")
	}
	return facing.Msg{Key: key, Fallback: key}
}

var projectWriteTextKeys = []string{

	projectenums.ErrThemeNotFound,
	projectenums.ErrThemeIsActive,
	projectenums.ErrThemeNameRequired,
	projectenums.ErrThemeDuplicateName,
	projectenums.ErrThemeProjectIDEmpty,
	projectenums.ErrInvalidThemeSettings,
	projectenums.ErrProjectRequired,
	projectenums.ErrProjectNotFound,
	projectenums.ErrLocaleNoTranslations,
	projectenums.ErrLocaleInvalid,
	projectenums.ErrLocaleRetireNeeded,
	projectenums.ErrLocaleRetireFailed,
	projectenums.ErrInvalidName,
	projectenums.ErrInvalidSettings,
	projectenums.ErrInvalidParam,

	projectenums.ErrThemeInternal,
	projectenums.ErrProjectInternal,

	projectenums.ErrThemeIDRequired,
	projectenums.MsgThemeSettingsInvalid,
	projectenums.MsgThemeSettingsRefreshFailed,
	projectenums.ErrSiteSettingsNameRequired,
	projectenums.ErrGA4IDInvalid,
	projectenums.ErrGSCVerificationInvalid,
	projectenums.ErrNotFoundHTMLTooLong,
	projectenums.ErrLangURLModeInvalid,

	projectenums.ErrShippingBaseFeeInvalid,
	projectenums.ErrShippingFreeThresholdInvalid,

	projectenums.MsgSiteSettingsSaved,
	projectenums.ThemeOKCreated,
	projectenums.ThemeOKActivated,
	projectenums.ThemeOKDeleted,
	projectenums.SiteLocalesSaved,
	projectenums.ThemeSettingsOKSaved,
}

// projectErrScene 只进日志与失败事件归类；对用户可见的是消息事实本身。
const projectErrScene = "project"

func projectMsgOf(key, fallback string) facing.Msg {
	return facing.Msg{Key: key, Fallback: fallback}
}

func projectTr(c *web.Ctx) func(key, fallback string) string {
	return func(key, fallback string) string { return response.ArgsText(c, key, fallback, nil) }
}

func projectParamErr() error {
	return facing.WithStatus(facing.New(projectenums.ErrInvalidParam), http.StatusBadRequest)
}

func (h *ThemeHandle) Preset(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemePresetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ApplyThemePreset(c.Request().Context(), req.ID, req.Preset)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}

func (h *ThemeHandle) Export(c *web.Ctx) (web.Result, error) {
	id := strings.TrimSpace(c.QueryValue("id"))
	if id == "" {
		return nil, projectParamErr()
	}
	name, settings, err := h.svc.ExportTheme(c.Request().Context(), id)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(map[string]any{"name": name, "settings": settings}), nil
}

func (h *ThemeHandle) Import(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemeImportReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ImportTheme(c.Request().Context(), req.ID, req.Settings)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}

func (h *ThemeHandle) Copy(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.ThemeCopyReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CopyTheme(c.Request().Context(), req)
	if err != nil {
		return nil, themeErr(err)
	}
	return web.OK(res), nil
}
