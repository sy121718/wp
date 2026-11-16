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

// toolCallAuditView 是审计页的装配形状：请求事实 + 一页业务事实 + 分页事实。
//
// 页面形状不进 dto：dto 只放请求校验与被 JSON 调用方消费的响应对象，
// 这里的 CSRF/PermSet/Buttons/Pagination 只有模板消费者。
type toolCallAuditView struct {
	CSRFToken string `view:"csrf_token"`
	PermSet   any    `view:"PermSet"`
	Buttons   any    `view:"Buttons"`

	Filter aidto.ToolCallQuery
	Rows   []aidto.ToolCallRow
	Total  int64
	// TotalText 是 total 的展示文本：Jet 没有整型→字符串的全局函数，
	// 模板又要把它拼进徽标文案，所以在装配层备好，模板只做插值。
	TotalText string
	Page      int
	PageSize  int

	Pagination pagination.Page
}

// AuditPageHandle 渲染工具调用审计页（/admin/ai/audit）。
type AuditPageHandle struct{ svc *aiservice.SessionService }

func NewAuditPageHandle(svc *aiservice.SessionService) *AuditPageHandle {
	return &AuditPageHandle{svc: svc}
}

// Page 只做绑定 → 取一页事实 → 选真实模板三件事；视图装配在 auditViewOf 里。
//
// 失败回**整页 HTML 错误形状**（路由注册处带 view.HTMLPage 标记，pkg/view 交给共享
// HTML 失败写出器渲染 admin/errors/page.html）：这是一次页面导航，把 JSON 塞回去
// 会让浏览器拿到一段没有人渲染的正文。状态码与词条取自 ai 域声明（aiErrFact），
// 非业务错误归口 500，内部原文只进日志。
func (h *AuditPageHandle) Page(c *gin.Context) {
	req, err := binding.ParseQuery[aidto.ToolCallListReq](c)
	if err != nil {
		// 查询串里的页码、状态、日期都是用户可改的输入；静默回退成「全部」会让
		// 页面显示的条件与实际查询不一致，所以按参数错出口。
		auditPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	view, err := h.auditViewOf(c, req)
	if err != nil {
		auditPageFail(c, err)
		return
	}
	pageview.RenderTemplate(c, AuditPageTemplate, view)
}

// auditViewOf 把一次查询装配成模板契约：业务行 + 分页事实 + 请求事实。
func (h *AuditPageHandle) auditViewOf(c *gin.Context, req *aidto.ToolCallListReq) (*toolCallAuditView, error) {
	// 页面与 JSON 出口共用同一份筛选转换，controller 不再重复归一。
	filter := toolCallQueryOf(req)
	rows, total, page, size, err := h.svc.ToolCallsOf(c.Request.Context(), userID(c), filter, req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	facts := pageview.PageFacts(c)
	view := &toolCallAuditView{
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
	if !pageview.AttachPaginationView(view, "/admin/ai/audit", query, pagination.Page{Total: total, Page: page, Limit: size}) {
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
//
// 状态码不在这里按场景猜：aiErrFact 把任意错误归一成「带声明状态的可出口错误」，
// r.ErrorStatus 读回声明状态（未声明即 500）。
func auditPageFail(c *gin.Context, err error) {
	fact := aiErrFact(err)
	pageview.FailStatus(c, r.ErrorStatus(fact), aiErrScene, fact)
}
