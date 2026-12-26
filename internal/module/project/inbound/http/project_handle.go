package projecthttp

import (
	"errors"
	"net/http"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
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
		return nil, projectFailure(err, projectenums.ErrProjectInternal)
	}
	return web.OKMsg(projectenums.MsgProjectCreated, res), nil
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	res, err := h.svc.List(ctx)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrProjectInternal)
	}

	return res, nil
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[projectdto.DetailReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.Detail(ctx, req)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrProjectInternal)
	}

	return res, nil
}

func (h *Handle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[projectdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrProjectInternal)
	}
	return web.OKMsg(projectenums.MsgProjectUpdated, res), nil
}

// 只有底层未知故障需要按领域选择提示。保留显式错误、字段与请求体限制。
func projectFailure(err error, fallback string) error {
	var limit *http.MaxBytesError
	if _, ok := facing.StatusOf(err); ok || errors.As(err, &limit) {
		return err
	}
	if fallback == projectenums.ErrThemeInternal {
		logger.Scene("theme").Error(err, "主题操作失败")
	} else {
		logger.Scene("project").Error(err, "工程操作失败")
	}
	return projectenums.Err(fallback)
}

type ThemeHandle struct {
	svc *projectservice.Service
}

func (h *ThemeHandle) List(c *web.Ctx) (any, error) {
	query, err := binding.Query[projectdto.ThemeProjectQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.ListThemes(ctx, query.ProjectID)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}

func (h *ThemeHandle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeCreateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.CreateTheme(ctx, req)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}

func (h *ThemeHandle) Update(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeUpdateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.UpdateTheme(ctx, req)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}

func (h *ThemeHandle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeActivateReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	err = h.svc.DeleteTheme(ctx, req.ID)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return nil, nil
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

func projectParamErr() error {
	return projectenums.Err(projectenums.ErrInvalidParam)
}

func (h *ThemeHandle) Preset(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemePresetReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.ApplyThemePreset(ctx, req.ID, req.Preset)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}

func (h *ThemeHandle) Export(c *web.Ctx) (any, error) {
	id := strings.TrimSpace(c.QueryValue("id"))
	if id == "" {
		return nil, projectParamErr()
	}

	ctx := c.Request().Context()

	name, settings, err := h.svc.ExportTheme(ctx, id)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return map[string]any{"name": name, "settings": settings}, nil
}

func (h *ThemeHandle) Import(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeImportReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.ImportTheme(ctx, req.ID, req.Settings)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}

func (h *ThemeHandle) Copy(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeCopyReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	res, err := h.svc.CopyTheme(ctx, req)
	if err != nil {
		return nil, projectFailure(err, projectenums.ErrThemeInternal)
	}

	return res, nil
}
