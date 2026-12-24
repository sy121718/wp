package aihttp

import (
	"strconv"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// AuditPageTemplate 是工具调用审计页的整页模板。
const AuditPageTemplate = "admin/ai/audit.html"

// AuditPage 渲染工具调用审计页（/admin/ai/audit）。
func (h *Handle) AuditPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	view, err := h.loadAudit(c, ownerID, "/admin/ai/audit", false)
	if err != nil {
		return nil, err
	}

	return view, nil
}

// MyAuditPage 渲染当前登录人的工具调用流水。
func (h *Handle) MyAuditPage(c *web.Ctx) (any, error) {
	uid := userID(c)
	if uid <= 0 {
		return nil, aiErrFact(aienums.Err(aienums.ErrUserRequired))
	}

	view, err := h.loadAudit(c, uid, "/admin/my/ai-audit", true)
	if err != nil {
		return nil, err
	}

	return view, nil
}

func (h *Handle) loadAudit(c *web.Ctx, ownerID int64, basePath string, mineOnly bool) (*aidto.ToolCallAuditView, error) {
	req, err := binding.Query[aidto.ToolCallListReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}
	view, err := h.auditViewOf(c, req, ownerID, basePath, mineOnly)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return view, nil
}

// auditViewOf 把一次查询装配成模板契约：业务行 + 分页事实 + 请求事实。
func (h *Handle) auditViewOf(c *web.Ctx, req *aidto.ToolCallListReq,
	ownerID int64, basePath string, mineOnly bool) (*aidto.ToolCallAuditView, error) {
	// 页面与 JSON 出口共用同一份筛选转换。
	filter := toolCallQueryOf(req)
	result, err := h.sessions.ToolCallsOf(c.Request().Context(), ownerID, filter, req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	facts := pageview.PageFacts(c)
	view := &aidto.ToolCallAuditView{
		MineOnly:  mineOnly,
		BasePath:  basePath,
		CSRFToken: facts.CSRFToken,
		Filter:    filter,
		HasFilter: filter.HasFilter(),
		Rows:      result.Items, Pagination: result.Paging(),
		Total:     result.Total,
		TotalText: strconv.FormatInt(result.Total, 10),
		Page:      result.Page,
		PageSize:  result.Limit,
	}
	return view, nil
}
