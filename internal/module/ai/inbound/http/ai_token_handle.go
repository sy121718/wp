package aihttp

import (
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	aiTokenCreatedTemplate = "admin/ai/components/mcp_token_created.html"
	aiTokenRowTemplate     = "admin/ai/components/mcp_token_row.html"
	aiMcpSwitchTemplate    = "admin/ai/components/mcp_switch_result.html"
)

// TokenHandle 是访问令牌与对外接入点开关的读写入口。
type TokenHandle struct {
	svc    *aiservice.AccessTokenService
	config sysconfigcontract.Service
}

// NewTokenHandle 构造令牌句柄：配置端口是构造型依赖（对外接入点开关存在 AI 配置组里）。
func NewTokenHandle(svc *aiservice.AccessTokenService, cfg sysconfigcontract.Service) *TokenHandle {
	return &TokenHandle{svc: svc, config: cfg}
}

// List 返回当前登录人可读的令牌列表。
func (h *TokenHandle) List(c *gin.Context) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	req, err := binding.ParseQuery[aidto.TokenListReq](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	req.UserID = userID(c)
	rows, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, gin.H{"list": rows})
}

// Create 签发一把令牌，并把一次性明文连同最新令牌列表回成片段。
func (h *TokenHandle) Create(c *gin.Context) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.Header("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.TokenCreateReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	body.UserID = userID(c)
	res, rows, err := h.createWithRows(c, body)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiTokenCreatedTemplate, map[string]any{
		"Token":  res.Token,
		"Tokens": tokenRows(rows),
	})
}

// createWithRows 签发令牌后立刻回读列表，让片段里的一次性明文与行事实同源。
func (h *TokenHandle) createWithRows(c *gin.Context, body *aidto.TokenCreateReq) (*aidto.TokenCreateResp, []aidto.TokenItem, error) {
	res, err := h.svc.Create(c.Request.Context(), body)
	if err != nil {
		return nil, nil, err
	}
	rows, err := h.svc.List(c.Request.Context(), &aidto.TokenListReq{All: true, UserID: userID(c)})
	if err != nil {
		return nil, nil, err
	}
	return res, rows, nil
}

// Revoke 撤销一把令牌并回换过状态的行片段。
//
// 普通管理员只能撤销自己的令牌；超管可撤销任意令牌。共享页能看到全站令牌，
// 但撤销权仍按「本人 / 超管」收口，避免把查看页变成越权入口。
func (h *TokenHandle) Revoke(c *gin.Context) {
	ownerID := int64(userID(c))
	if session, err := auth.GetUserSession(c.Request.Context(), builtin.CurrentUserID(c)); err == nil && session != nil && session.IsAdmin == 1 {
		ownerID = 0
	}
	h.revokeWithOwner(c, ownerID)
}

func (h *TokenHandle) revokeWithOwner(c *gin.Context, ownerID int64) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.Header("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.TokenRevokeReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	item, err := h.svc.RevokeWithFact(c.Request.Context(), body.ID, ownerID)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiTokenRowTemplate, map[string]any{
		"Token": tokenRows([]aidto.TokenItem{item})[0],
	})
}

// SetMcpEnabled 开关对外接入点，并把开关后的状态回成片段。
func (h *TokenHandle) SetMcpEnabled(c *gin.Context) {
	if h.svc == nil || h.config == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.Header("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.McpToggleReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	enabled := strings.TrimSpace(body.Enabled) == "1"
	if err := h.svc.SetMcpEnabled(c.Request.Context(), h.config, enabled, userID(c)); err != nil {
		aiErrExit(c, err)
		return
	}
	pageview.RenderFragment(c, aiMcpSwitchTemplate, map[string]any{
		"Key":     mcpSwitchKey(enabled),
		"Enabled": enabled,
	})
}

// mcpSwitchKey 按开关后的状态选结果词条。
func mcpSwitchKey(enabled bool) string {
	if enabled {
		return aienums.McpSwitchOnDone
	}
	return aienums.McpSwitchOffDone
}

func tokenRows(items []aidto.TokenItem) []aidto.TokenRow {
	out := make([]aidto.TokenRow, 0, len(items))
	for _, it := range items {
		scopes := it.Scopes
		if scopes == nil {
			scopes = []string{}
		}
		out = append(out, aidto.TokenRow{
			ID:        it.ID,
			Name:      it.Name,
			Prefix:    it.TokenPrefix,
			Scopes:    scopes,
			Status:    it.Status,
			Revoked:   it.Status == int16(aienums.TokenStatusRevoked),
			LastUsed:  it.LastUsedTime,
			ExpiresAt: it.ExpiresAt,
		})
	}
	return out
}
