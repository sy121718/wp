package pagehttp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// RedirectPageTemplate 是重定向管理整页模板。
	RedirectPageTemplate = "admin/page/page_redirects.html"
	// RedirectFormPageTemplate 是重定向新建页模板。
	RedirectFormPageTemplate = "admin/page/page_redirect_form.html"
	// RedirectFormDrawerTemplate 是重定向新建/编辑抽屉片段模板。
	RedirectFormDrawerTemplate = "admin/page/drawers/page_redirect_form.html"
)

func (h *Handle) RedirectPage(c *web.Ctx) {
	filter, err := binding.ParseQuery[pagedto.RedirectListReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListRedirects(c.Request().Context(), filter)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	view := redirectPageDataWithFilter(c, res, filter, "")
	view.Sites, _ = h.redirectSitesAndSelected(c.Request().Context(), view.SelectedProject, filter.SiteID)
	view.SelectedSiteID = strings.TrimSpace(filter.SiteID)
	pageview.RenderPage(c, RedirectPageTemplate, view)
}

func (h *Handle) redirectSitesAndSelected(ctx context.Context, projectID, want string) ([]projectcontract.SiteResp, string) {
	want = strings.TrimSpace(want)
	if h.sites == nil || strings.TrimSpace(projectID) == "" {
		return nil, want
	}
	sites, err := h.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, want
	}
	if want != "" {
		for i := range sites {
			if sites[i].ID == want {
				return sites, sites[i].ID
			}
		}
	}
	return sites, defaultSiteIDFromList(sites)
}

// RedirectNewPage 渲染重定向新建页：工程上下文来自列表筛选。
func (h *Handle) RedirectNewPage(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.RedirectListReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListRedirects(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	out := redirectNewResp(res)
	out.Sites, out.SelectedSiteID = h.redirectSitesAndSelected(c.Request().Context(), out.SelectedProject, req.SiteID)
	pageview.RenderPage(c, RedirectFormPageTemplate, out)
}

func redirectNewResp(res *pagedto.RedirectListResp) *pagedto.RedirectNewPageResp {
	if res == nil {
		return &pagedto.RedirectNewPageResp{}
	}
	return &pagedto.RedirectNewPageResp{
		Projects:        res.Projects,
		SelectedProject: strings.TrimSpace(res.ProjectID),
	}
}

// RedirectFormDrawer 渲染重定向新建/编辑右侧抽屉表单。
func (h *Handle) RedirectFormDrawer(c *web.Ctx) {
	q, err := binding.ParseQuery[pagedto.RedirectFormQueryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListRedirects(c.Request().Context(), &pagedto.RedirectListReq{ProjectID: q.ProjectID})
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	out := buildRedirectFormDrawer(res, q.Path)
	out.Sites, out.SelectedSiteID = h.redirectSitesAndSelected(c.Request().Context(), out.SelectedProject, q.SiteID)
	pageview.RenderFragment(c, RedirectFormDrawerTemplate, out)
}

func buildRedirectFormDrawer(res *pagedto.RedirectListResp, rawPath string) *pagedto.RedirectFormDrawerResp {
	out := &pagedto.RedirectFormDrawerResp{IsNew: true, StatusCode: 301, Enabled: true}
	if res == nil {
		return out
	}
	out.Projects = res.Projects
	out.SelectedProject = strings.TrimSpace(res.ProjectID)
	want := strings.TrimSpace(rawPath)
	if want == "" {
		return out
	}
	for _, it := range res.Items {
		if it.SourcePath == want {
			out.IsNew = false
			out.SourcePath = it.SourcePath
			out.TargetPath = it.TargetPath
			out.StatusCode = it.StatusCode
			if out.StatusCode != 301 && out.StatusCode != 302 {
				out.StatusCode = 301
			}
			out.Enabled = it.Enabled
			return out
		}
	}
	return out
}

// RedirectCreatePage 是重定向新建页/抽屉的写入口：返回共享成功或失败片段。
func (h *Handle) RedirectCreatePage(c *web.Ctx) {
	req, err := binding.ParseForm[pagedto.RedirectCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.CreateRedirect(c.Request().Context(), req); err != nil {
		msg := redirectErrMsg(redirectErrKey(err))
		pageview.FailMessage(c, pageErrScene, msg.Key, msg.Fallback)
		return
	}
	pageview.Success(c)
}

func (h *Handle) RedirectCreate(c *web.Ctx) {
	req, bindErr := binding.ParseForm[pagedto.RedirectCreateReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if _, err := h.svc.CreateRedirect(c.Request().Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultCreated))
}

// RedirectUpdate 更新既有重定向规则。
func (h *Handle) RedirectUpdate(c *web.Ctx) {
	req, bindErr := binding.ParseForm[pagedto.RedirectUpdateReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if _, err := h.svc.UpdateRedirect(c.Request().Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultCreated))
}

// RedirectToggle 切换单条重定向启用或停用状态。
func (h *Handle) RedirectToggle(c *web.Ctx) {
	req, bindErr := binding.ParseForm[pagedto.RedirectToggleReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if _, err := h.svc.ToggleRedirect(c.Request().Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	pageview.Success(c)
}

func (h *Handle) RedirectDelete(c *web.Ctx) {
	req, bindErr := binding.ParseForm[pagedto.RedirectDeleteReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if err := h.svc.DeleteRedirect(c.Request().Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultDeleted))
}

func (h *Handle) RedirectMerge(c *web.Ctx) {
	req, bindErr := binding.ParseForm[pagedto.RedirectMergeReq](c)
	if bindErr != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	if _, err := h.svc.MergeRedirectChain(c.Request().Context(), req); err != nil {
		redirectJump(c, false, redirectErrMsg(redirectErrKey(err)))
		return
	}
	redirectJump(c, true, redirectOkMsg(pageenums.RedirectResultMerged))
}

func (h *Handle) RedirectBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[pagedto.RedirectBulkDeleteFormReq](c)
	if err != nil {
		redirectJump(c, false, redirectErrMsg(pageenums.RedirectErrInvalid))
		return
	}
	// 原始路径原样交给 service：规范化、去重、归属复核都归 service，
	// 要么全成，要么整批拒绝，控制器不统计跳过数。
	if err := h.svc.BulkDeleteRedirect(c.Request().Context(), &pagedto.RedirectBulkDeleteReq{
		ProjectID: req.ProjectID, SiteID: req.SiteID, Paths: req.Paths,
	}); err != nil {
		// 交原始错误事实：拒绝状态码与逐条明细都在它上面。
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	redirectJump(c, true, outcomeMsg(pageenums.RedirectBulkDeleteOutcome(len(req.Paths), 0)))
}

func redirectPageDataWithFilter(c *web.Ctx, res *pagedto.RedirectListResp, filter *pagedto.RedirectListReq, errKey string) *pagedto.RedirectPageResp {
	view := redirectPageData(c, res, errKey)
	if filter != nil {
		view.FilterKeyword = strings.TrimSpace(filter.Keyword)
		view.FilterStatus = strings.TrimSpace(filter.Status)
		view.FilterEnabled = strings.TrimSpace(filter.Enabled)
	}
	view.HasFilter = view.ComputeHasFilter()
	return view
}

func redirectPageData(c *web.Ctx, res *pagedto.RedirectListResp, errKey string) *pagedto.RedirectPageResp {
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

func redirectJump(c *web.Ctx, ok bool, msg pageMsg) {
	pageJump(c, ok, msg)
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
