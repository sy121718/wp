package aihttp

import (
	"strconv"

	"github.com/gin-gonic/gin"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	r "go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// AuditPageTemplate 是工具调用审计页的整页模板。
const AuditPageTemplate = "admin/ai/audit"

// AuditPageHandle 渲染工具调用审计页（/admin/ai/audit）。
type AuditPageHandle struct{ svc *aiservice.SessionService }

// NewAuditPageHandle 构造审计页句柄。
func NewAuditPageHandle(svc *aiservice.SessionService) *AuditPageHandle {
	return &AuditPageHandle{svc: svc}
}

// Page 渲染全站工具调用审计页。
func (h *AuditPageHandle) Page(c *gin.Context) {
	h.render(c, 0, "/admin/ai/audit", false)
}

// MyPage 渲染当前登录人的工具调用流水。
func (h *AuditPageHandle) MyPage(c *gin.Context) {
	uid := userID(c)
	if uid <= 0 {
		auditPageFail(c, aienums.Err(aienums.ErrUserRequired))
		return
	}
	h.render(c, uid, "/admin/my/ai-audit", true)
}

func (h *AuditPageHandle) render(c *gin.Context, ownerID int64, basePath string, mineOnly bool) {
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
func (h *AuditPageHandle) auditViewOf(c *gin.Context, req *aidto.ToolCallListReq,
	ownerID int64, basePath string, mineOnly bool) (*aidto.ToolCallAuditView, error) {
	// 页面与 JSON 出口共用同一份筛选转换。
	filter := toolCallQueryOf(req)
	rows, total, page, size, err := h.svc.ToolCallsOf(c.Request.Context(), ownerID, filter, req.Page, req.Size)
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
		Rows:      rows,
		Total:     total,
		TotalText: strconv.FormatInt(total, 10),
		Page:      page,
		PageSize:  size,
	}
	// 分页链接保留当前筛选：换页不该悄悄换掉用户设定的条件。
	query := map[string]string{
		"tool":    filter.Tool,
		"status":  filter.Status,
		"session": toolCallSessionText(filter.Session),
		"from":    filter.From,
		"to":      filter.To,
	}
	if !pageview.AttachPaginationView(view, basePath, query, pagination.Page{Total: total, Page: page, Limit: size}) {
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
func auditPageFail(c *gin.Context, err error) {
	fact := aiErrFact(err)
	pageview.FailStatus(c, r.ErrorStatus(fact), aiErrScene, fact)
}
