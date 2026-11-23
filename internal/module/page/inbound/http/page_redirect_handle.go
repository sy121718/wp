package pagehttp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
)

const (
	// RedirectPageTemplate 是重定向管理整页模板。
	RedirectPageTemplate = "admin/page/page_redirects.html"
	// RedirectFormPageTemplate 是重定向新建页模板。
	RedirectFormPageTemplate = "admin/page/page_redirect_form.html"

	redirectPagePath = "/admin/page-redirects"

	redirectFormWriteResultTemplate = "admin/partials/form_write_result.html"
)

func (h *Handle) RedirectPage(c *gin.Context) {
	filter, err := binding.ParseQuery[pagedto.RedirectListReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListRedirects(c.Request.Context(), filter)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	pageview.RenderPage(c, RedirectPageTemplate, redirectPageData(c, res, ""))
}

// RedirectNewPage 渲染重定向新建页：工程上下文来自列表筛选。
func (h *Handle) RedirectNewPage(c *gin.Context) {
	req, err := binding.ParseQuery[pagedto.RedirectListReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListRedirects(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	if res == nil || strings.TrimSpace(res.ProjectID) == "" {
		c.Redirect(http.StatusFound, redirectPagePath)
		return
	}
	projectID := strings.TrimSpace(res.ProjectID)
	pageview.RenderPage(c, RedirectFormPageTemplate, &pagedto.RedirectNewPageResp{
		Projects:        res.Projects,
		SelectedProject: projectID,
		CancelHref:      redirectPagePath + "?project=" + projectID,
	})
}

// RedirectCreatePage 是重定向新建页的写入口：成功回列表并保留工程。
func (h *Handle) RedirectCreatePage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[pagedto.RedirectCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.CreateRedirect(c.Request.Context(), req); err != nil {
		msg := redirectErrMsg(redirectErrKey(err))
		pageview.FailMessage(c, pageErrScene, msg.Key, msg.Fallback)
		return
	}
	pageview.RenderFragment(c, redirectFormWriteResultTemplate, &pageview.FormWriteResultView{
		Next: "redirects", Project: req.ProjectID,
	})
}

func (h *Handle) RedirectCreate(c *gin.Context) {
	req, bindErr := binding.ParseForm[pagedto.RedirectCreateReq](c)
	if bindErr != nil {
		h.redirectCreateFailure(c, req, pageenums.RedirectErrInvalid)
		return
	}
	if _, err := h.svc.CreateRedirect(c.Request.Context(), req); err != nil {
		h.redirectCreateFailure(c, req, redirectErrKey(err))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultCreated))
}

func (h *Handle) redirectCreateFailure(c *gin.Context, req *pagedto.RedirectCreateReq, errKey string) {
	res, err := h.svc.ListRedirects(c.Request.Context(), &pagedto.RedirectListReq{ProjectID: req.ProjectID})
	if err != nil {
		logger.Scene("page").Error(err, "重定向创建失败后列表读取失败")
	}
	view := redirectPageData(c, res, errKey)
	if res == nil && req.ProjectID != "" {
		view.SelectedProject = req.ProjectID
	}
	view.CreateSource = req.SourcePath
	view.CreateTarget = req.TargetPath
	view.CreateFailed = true
	pageview.RenderPage(c, RedirectPageTemplate, view)
}

func (h *Handle) RedirectDelete(c *gin.Context) {
	req, bindErr := binding.ParseForm[pagedto.RedirectDeleteReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if err := h.svc.DeleteRedirect(c.Request.Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultDeleted))
}

func (h *Handle) RedirectMerge(c *gin.Context) {
	req, bindErr := binding.ParseForm[pagedto.RedirectMergeReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if _, err := h.svc.MergeRedirectChain(c.Request.Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultMerged))
}

func (h *Handle) RedirectBulkDelete(c *gin.Context) {
	req, err := binding.ParseForm[pagedto.RedirectBulkDeleteFormReq](c)
	if err != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	// 原始路径原样交给 service：规范化、去重、归属复核都归 service，
	// 要么全成，要么整批拒绝，控制器不统计跳过数。
	if err := h.svc.BulkDeleteRedirect(c.Request.Context(), &pagedto.RedirectBulkDeleteReq{
		ProjectID: req.ProjectID, Paths: req.Paths,
	}); err != nil {
		// 交原始错误事实：拒绝状态码与逐条明细都在它上面。
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	redirectJump(c, true, outcomeMsg(pageenums.RedirectBulkDeleteOutcome(len(req.Paths), 0)))
}

func redirectPageData(c *gin.Context, res *pagedto.RedirectListResp, errKey string) *pagedto.RedirectPageResp {
	token, err := builtin.GetCSRFToken(c)
	if err != nil {

		token = ""
	}

	_ = token
	view := &pagedto.RedirectPageResp{
		ErrKey:          errKey,
		Projects:        []pagedto.RedirectProjectOptionResp{},
		Items:           []pagedto.RedirectItemResp{},
		SelectedProject: "",
	}
	if res != nil {
		view.Projects = res.Projects
		view.SelectedProject = res.ProjectID
		view.Items = res.Items
		view.Total = res.Total
		view.EffectiveCount = res.EffectiveCount
		view.MultiHopCount = res.MultiHopCount
		view.LoopCount = res.LoopCount
	}
	return view
}

func redirectErrKey(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, pageservice.ErrRedirectOccupied), errors.Is(err, pageservice.ErrPathOccupied):
		return pageenums.RedirectErrOccupied
	case errors.Is(err, pageservice.ErrRedirectTargetMiss):
		return pageenums.RedirectErrTargetMissing
	case errors.Is(err, pageservice.ErrRedirectLoop):
		return pageenums.RedirectErrLoop
	case errors.Is(err, pageservice.ErrRedirectNotFound):
		return pageenums.RedirectErrNotFound
	case errors.Is(err, pageservice.ErrRedirectUnavailable):
		return pageenums.RedirectErrUnavailable
	case errors.Is(err, pageservice.ErrInvalidParam), errors.Is(err, pageservice.ErrInvalidPath):
		return pageenums.RedirectErrInvalid
	default:
		logger.Scene("page").Error(err, "重定向操作失败")
		return pageenums.RedirectErrInternal
	}
}

var redirectBackKeys = []string{"project"}

func redirectBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), redirectPagePath, "/admin", "page", redirectBackKeys...)
}

var redirectBackMsg = pageMsg{Key: pageenums.RedirectTitle, Fallback: "重定向管理"}

func redirectJump(c *gin.Context, ok bool, msg pageMsg) {
	pageJump(c, ok, msg, redirectBack(c), redirectBackMsg)
}

func redirectOkMsg(code string) pageMsg {
	key, fallback := pageenums.RedirectResultLabel(strings.TrimSpace(code))
	return pageMsg{Key: key, Fallback: fallback}
}

func redirectErrMsg(key string) pageMsg {
	if strings.TrimSpace(key) == "" {
		return pageMsg{}
	}
	return pageMsg{Key: strings.TrimSpace(key), Fallback: "操作未完成"}
}
