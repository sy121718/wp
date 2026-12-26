package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"

	"go_wp/pkg/web"
)

// ToolCallAuditHandle 是工具调用审计的只读出口：列表接口与页面共用同一个 service 查询。
type ToolCallAuditHandle struct{ svc *aiservice.SessionService }

// NewToolCallAuditHandle 构造审计列表控制器。
func NewToolCallAuditHandle(svc *aiservice.SessionService) *ToolCallAuditHandle {
	return &ToolCallAuditHandle{svc: svc}
}

// List 返回当前登录用户的工具调用流水（JSON）。
//
// 绑定失败一律按参数错（400）出口：查询串里的页码、状态、日期区间都是用户可改的输入，
// 静默回退成「全部」会让界面显示的条件与实际查询不一致。
func (h *ToolCallAuditHandle) List(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	req, err := binding.Query[aidto.ToolCallListReq](c)
	if err != nil {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}

	ctx := c.Request().Context()

	filter, _ := aiservice.ToolCallFilter(req)
	result, err := h.svc.ToolCallsOf(ctx, ownerID, filter, req.Page, req.Size)
	if err != nil {
		return nil, err
	}

	// 强类型响应：JSON 出口的键是协议，不进模板契约，也不走 map[string]any。
	return aidto.ToolCallListResp{Items: result.Items, Total: result.Total, Page: result.Page, Size: result.Limit}, nil
}
