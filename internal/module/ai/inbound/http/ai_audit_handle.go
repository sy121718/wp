package aihttp

import (
	"net/url"
	"strconv"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	r "go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// AuditPageTemplate 是工具调用审计页的整页模板。
const AuditPageTemplate = "admin/ai/audit"

// AuditPage 渲染工具调用审计页（/admin/ai/audit）。
// Page 渲染全站工具调用审计页。
func (h *Handle) AuditPage(c *web.Ctx) {
	h.renderAudit(c, 0, "/admin/ai/audit", false)
}

// MyPage 渲染当前登录人的工具调用流水。
func (h *Handle) MyAuditPage(c *web.Ctx) {
	uid := userID(c)
	if uid <= 0 {
		auditPageFail(c, aienums.Err(aienums.ErrUserRequired))
		return
	}
	h.renderAudit(c, uid, "/admin/my/ai-audit", true)
}

func (h *Handle) renderAudit(c *web.Ctx, ownerID int64, basePath string, mineOnly bool) {
	req, err := binding.ParseQuery[aidto.ToolCallListReq](c)
	if err != nil {
		auditPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	view, err := h.auditViewOf(c, req, ownerID, basePath, mineOnly)
	if err != nil {
		auditPageFail(c, err)
		return
	}
	pageview.RenderPage(c, AuditPageTemplate, view)
}

// auditViewOf 把一次查询装配成模板契约：业务行 + 分页事实 + 请求事实。
func (h *Handle) auditViewOf(c *web.Ctx, req *aidto.ToolCallListReq,
	ownerID int64, basePath string, mineOnly bool) (*aidto.ToolCallAuditView, error) {
	// 页面与 JSON 出口共用同一份筛选转换。
	filter := toolCallQueryOf(req)
	rows, total, page, size, err := h.sessions.ToolCallsOf(c.Request().Context(), ownerID, filter, req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	facts := pageview.PageFacts(c)
	view := &aidto.ToolCallAuditView{
		MineOnly:  mineOnly,
		BasePath:  basePath,
		CSRFToken: facts.CSRFToken,
		PermSet:   facts.PermSet,
		Buttons:   facts.Buttons,
		Filter:    filter,
		HasFilter: filter.HasFilter(),
		Rows:      rows,
		Total:     total,
		TotalText: strconv.FormatInt(total, 10),
		Page:      page,
		PageSize:  size,
	}
	// 分页链接保留当前筛选：换页不该悄悄换掉用户设定的条件。
	query := url.Values{}
	if filter.Tool != "" {
		query.Set("tool", filter.Tool)
	}
	for _, st := range filter.Statuses {
		query.Add("status", st)
	}
	if sess := toolCallSessionText(filter.Session); sess != "" {
		query.Set("session", sess)
	}
	if filter.From != "" {
		query.Set("from", filter.From)
	}
	if filter.To != "" {
		query.Set("to", filter.To)
	}
	if !pageview.AttachPaginationViewValues(view, basePath, query, pagination.Page{Total: total, Page: page, Limit: size}) {
		// 视图缺 Pagination 字段属装配错误：按归口 500，不把字段名交给前端。
		return nil, aienums.Err(aienums.ErrInternal)
	}
	return view, nil
}

// toolCallSessionText 把会话筛选回填成查询串值：0 表示不筛，空串才是不出现在 URL 里。
func toolCallSessionText(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

// auditPageFail 是审计页唯一的失败出口：错误事实走 pkg/view 的 HTML 写出器。
func auditPageFail(c *web.Ctx, err error) {
	fact := aiErrFact(err)
	pageview.FailStatus(c, r.ErrorStatus(fact), aiErrScene, fact)
}
