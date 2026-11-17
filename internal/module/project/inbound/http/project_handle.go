package projecthttp

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

type Handle struct {
	svc projectcontract.ProjectService
}

func NewHandle(svc projectcontract.ProjectService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.CreateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		projectError(c, err)
		return
	}
	response.SuccessWithMessage(c, projectenums.MsgProjectCreated, res)
}

func (h *Handle) List(c *gin.Context) {
	res, err := h.svc.List(c.Request.Context())
	if err != nil {
		projectError(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Detail(c *gin.Context) {
	req, err := binding.ParseQuery[projectdto.DetailReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	res, err := h.svc.Detail(c.Request.Context(), req)
	if err != nil {
		projectError(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.UpdateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), req)
	if err != nil {
		projectError(c, err)
		return
	}
	response.SuccessWithMessage(c, projectenums.MsgProjectUpdated, res)
}

func projectError(c *gin.Context, err error) {
	status, message := http.StatusInternalServerError, projectenums.ErrProjectInternal
	switch {
	case errors.Is(err, projectservice.ErrProjectNotFound):
		status, message = http.StatusNotFound, projectenums.ErrProjectNotFound
	case errors.Is(err, projectservice.ErrInvalidName),
		errors.Is(err, projectservice.ErrInvalidSettings),
		errors.Is(err, projectservice.ErrInvalidParam):
		status, message = http.StatusBadRequest, err.Error()
	default:
		logger.Scene("project").Error(err, "工程操作失败")
	}
	if facing.IsBusinessKey(message) {
		view.FailStatus(c, status, projectErrScene, facing.New(message))
		return
	}
	view.FailStatus(c, status, projectErrScene, facing.NewText(message))
}

type ThemeHandle struct {
	svc *projectservice.Service
}

func themeError(c *gin.Context, err error) {
	status, key := projectErrStatusText(err, projectenums.ErrThemeInternal)
	if status == http.StatusInternalServerError {
		logger.Scene("theme").Error(err, "主题操作失败")
	}
	view.FailStatus(c, status, projectErrScene, facing.New(key))
}

func (h *ThemeHandle) List(c *gin.Context) {
	query, err := binding.ParseQuery[projectdto.ThemeProjectQuery](c)
	if err != nil {
		view.FailMessage(c, projectErrScene, projectenums.ErrThemeProjectIDEmpty, "")
		return
	}
	res, err := h.svc.ListThemes(c.Request.Context(), query.ProjectID)
	if err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, res)
}

func (h *ThemeHandle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.ThemeCreateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	res, err := h.svc.CreateTheme(c.Request.Context(), req)
	if err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, res)
}

func (h *ThemeHandle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.ThemeUpdateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	res, err := h.svc.UpdateTheme(c.Request.Context(), req)
	if err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, res)
}

func (h *ThemeHandle) Activate(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.ThemeActivateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.ActivateTheme(c.Request.Context(), req); err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *ThemeHandle) Delete(c *gin.Context) {
	req, err := binding.ParseJSON[projectdto.ThemeActivateReq](c)
	if err != nil {
		view.FailParam(c, projectErrScene)
		return
	}
	if err := h.svc.DeleteTheme(c.Request.Context(), req.ID); err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *ThemeHandle) Active(c *gin.Context) {
	query, err := binding.ParseQuery[projectdto.ThemeProjectQuery](c)
	if err != nil {
		view.FailMessage(c, projectErrScene, projectenums.ErrThemeProjectIDEmpty, "")
		return
	}
	res, err := h.svc.GetActiveTheme(c.Request.Context(), query.ProjectID)
	if err != nil {
		themeError(c, err)
		return
	}
	response.Success(c, res)
}

func paramBindFail(c *gin.Context, err error) {
	if err != nil {

		logger.Scene("project").With("path", c.Request.URL.Path).
			With("detail", err.Error()).Warn("theme 接口请求绑定失败")
	}
	view.FailParam(c, projectErrScene)
}

func projectErrStatusText(err error, fallbackKey string) (status int, key string) {
	switch {
	case err == nil:
		return http.StatusInternalServerError, fallbackKey

	case errors.Is(err, projectservice.ErrThemeNotFound):
		return http.StatusNotFound, projectenums.ErrThemeNotFound
	case errors.Is(err, projectservice.ErrThemeIsActive):
		return http.StatusBadRequest, projectenums.ErrThemeIsActive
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

	default:

		return http.StatusInternalServerError, fallbackKey
	}
}

func projectErrMsg(c *gin.Context, scene, fallbackKey string, err error) projectMsg {
	status, key := projectErrStatusText(err, fallbackKey)
	if err != nil && status == http.StatusInternalServerError {
		logger.Scene(scene).With("user_id", builtin.CurrentUserID(c)).
			With("path", c.Request.URL.Path).Error(err, "项目域页面操作失败")
	}
	return projectMsg{Key: key, Fallback: key}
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

type projectMsg = facing.Msg

func projectMsgOf(key, fallback string) projectMsg {
	return projectMsg{Key: key, Fallback: fallback}
}

func projectTr(c *gin.Context) func(key, fallback string) string {
	return func(key, fallback string) string { return response.ArgsText(c, key, fallback, nil) }
}

func projectJump(c *gin.Context, ok bool, msg projectMsg, _ string, _ projectMsg) {
	if ok {
		view.SuccessWith(c, view.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	view.FailMessage(c, projectErrScene, msg.Key, msg.Fallback, msg.Args...)
}
