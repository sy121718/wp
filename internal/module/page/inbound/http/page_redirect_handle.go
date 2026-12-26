package pagehttp

import (
	"strings"

	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"

	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *Handle) RedirectPage(c *web.Ctx) (any, error) {
	filter, err := binding.Query[pagedto.RedirectListReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}

	ctx := c.Request().Context()

	filter, hasFilter := pageservice.RedirectFilter(*filter)
	res, err := h.svc.ListRedirects(ctx, filter)
	if err != nil {
		return nil, err
	}

	return redirectPageData(res, filter, hasFilter), nil
}

// RedirectNewPage 渲染重定向新建页：工程上下文来自列表筛选。
func (h *Handle) RedirectNewPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.RedirectListReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}

	ctx := c.Request().Context()

	res, err := h.svc.ListRedirects(ctx, req)
	if err != nil {
		return nil, err
	}

	return redirectNewResp(res), nil
}

func redirectFormSite(res *pagedto.RedirectListResp) string {
	if res.SelectedSiteID != "" {
		return res.SelectedSiteID
	}
	return res.DefaultSiteID
}

func redirectNewResp(res *pagedto.RedirectListResp) *pagedto.RedirectNewPageResp {
	if res == nil {
		return &pagedto.RedirectNewPageResp{}
	}
	return &pagedto.RedirectNewPageResp{
		Projects: res.Projects,
		Sites:    res.Sites, SelectedSiteID: redirectFormSite(res),
		SelectedProject: strings.TrimSpace(res.ProjectID),
	}
}

// RedirectFormDrawer 渲染重定向新建/编辑右侧抽屉表单。
func (h *Handle) RedirectFormDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[pagedto.RedirectFormQueryReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}

	ctx := c.Request().Context()

	res, err := h.svc.ListRedirects(ctx, &pagedto.RedirectListReq{ProjectID: q.ProjectID, SiteID: q.SiteID})
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(q.Path) != "" && res != nil && len(res.Sites) > 1 && res.SelectedSiteID == "" {
		return nil, pageservice.ErrInvalidParam
	}
	out := buildRedirectFormDrawer(res, q.Path)
	if strings.TrimSpace(q.Path) != "" && out.IsNew {
		return nil, pageservice.ErrRedirectNotFound
	}
	return out, nil
}

func buildRedirectFormDrawer(res *pagedto.RedirectListResp, rawPath string) *pagedto.RedirectFormDrawerResp {
	out := &pagedto.RedirectFormDrawerResp{IsNew: true, StatusCode: 301, Enabled: true}
	if res == nil {
		return out
	}
	out.Projects = res.Projects
	out.Sites, out.SelectedSiteID = res.Sites, redirectFormSite(res)
	out.SelectedProject = strings.TrimSpace(res.ProjectID)
	want := strings.TrimSpace(rawPath)
	if want == "" {
		return out
	}
	for _, it := range res.Items {
		if it.SourcePath == want {
			out.IsNew = false
			out.SelectedSiteID = it.SiteID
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

// RedirectCreatePage 是重定向新建页/抽屉的写入口：走统一 Action 成功/失败出口。
func (h *Handle) RedirectCreatePage(c *web.Ctx) error {
	req, err := binding.Form[pagedto.RedirectCreateReq](c)
	if err != nil {
		return pageInvalidParamErr()
	}

	_, err = h.svc.CreateRedirect(c.Request().Context(), req)
	return err
}

func (h *Handle) RedirectCreate(c *web.Ctx) (web.Result, error) {
	req, bindErr := binding.Form[pagedto.RedirectCreateReq](c)
	if bindErr != nil {
		return nil, pageInvalidParamErr()
	}
	if _, err := h.svc.CreateRedirect(c.Request().Context(), req); err != nil {
		return nil, err
	}
	msg := redirectOkMsg(pageenums.RedirectResultCreated)
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

// RedirectUpdate 更新既有重定向规则。
func (h *Handle) RedirectUpdate(c *web.Ctx) (web.Result, error) {
	req, bindErr := binding.Form[pagedto.RedirectUpdateReq](c)
	if bindErr != nil {
		return nil, pageInvalidParamErr()
	}
	if _, err := h.svc.UpdateRedirect(c.Request().Context(), req); err != nil {
		return nil, err
	}
	msg := redirectOkMsg(pageenums.RedirectResultCreated)
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

// RedirectToggle 切换单条重定向启用或停用状态。
func (h *Handle) RedirectToggle(c *web.Ctx) error {
	req, bindErr := binding.Form[pagedto.RedirectToggleReq](c)
	if bindErr != nil {
		return pageInvalidParamErr()
	}

	ctx := c.Request().Context()

	_, err := h.svc.ToggleRedirect(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) RedirectDelete(c *web.Ctx) (web.Result, error) {
	req, bindErr := binding.Form[pagedto.RedirectDeleteReq](c)
	if bindErr != nil {
		return nil, pageInvalidParamErr()
	}
	if err := h.svc.DeleteRedirect(c.Request().Context(), req); err != nil {
		return nil, err
	}
	msg := redirectOkMsg(pageenums.RedirectResultDeleted)
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

func (h *Handle) RedirectMerge(c *web.Ctx) (web.Result, error) {
	req, bindErr := binding.Form[pagedto.RedirectMergeReq](c)
	if bindErr != nil {
		return nil, pageInvalidParamErr()
	}
	if _, err := h.svc.MergeRedirectChain(c.Request().Context(), req); err != nil {
		return nil, err
	}
	msg := redirectOkMsg(pageenums.RedirectResultMerged)
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

func (h *Handle) RedirectBulkDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[pagedto.RedirectBulkDeleteFormReq](c)
	if err != nil {
		return nil, pageInvalidParamErr()
	}
	// 原始路径原样交给 service：规范化、去重、归属复核都归 service，
	// 要么全成，要么整批拒绝，控制器不统计跳过数。
	if err := h.svc.BulkDeleteRedirect(c.Request().Context(), &pagedto.RedirectBulkDeleteReq{
		ProjectID: req.ProjectID, SiteID: req.SiteID, Paths: req.Paths,
	}); err != nil {
		// 交原始错误事实：拒绝状态码与逐条明细都在它上面。
		return nil, err
	}
	msg := outcomeMsg(pageenums.RedirectBulkDeleteOutcome(len(req.Paths), 0))
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

func redirectPageData(res *pagedto.RedirectListResp, filter *pagedto.RedirectListReq, hasFilter bool) *pagedto.RedirectPageResp {
	view := &pagedto.RedirectPageResp{
		Projects: res.Projects, Sites: res.Sites, SelectedSiteID: res.SelectedSiteID, SelectedProject: res.ProjectID,
		Items: res.Items, Total: res.Total, EffectiveCount: res.EffectiveCount, MultiHopCount: res.MultiHopCount, LoopCount: res.LoopCount,
		FilterKeyword: filter.Keyword, FilterStatus: filter.Status, FilterEnabled: filter.Enabled,
	}
	view.HasFilter = hasFilter
	return view
}

func redirectOkMsg(code string) pageMsg {
	key, fallback := pageenums.RedirectResultLabel(strings.TrimSpace(code))
	return pageMsg{Key: key, Fallback: fallback}
}
