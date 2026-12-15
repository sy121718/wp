package aihttp

import (
	"strings"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/web"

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
	// aiTokenPanelTemplate 是整块令牌面板：清理已撤销后按同一个片段换回，行数与提示自然同步。
	aiTokenPanelTemplate = "admin/ai/components/mcp_tokens.html"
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

// isSuperAdmin 仅超管拥有全站令牌查看、签发默认全站回显与全站清理权限。
func (h *TokenHandle) isSuperAdmin(c *web.Ctx) bool {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return false
	}
	session, err := auth.GetUserSession(c.Request().Context(), uid)
	return err == nil && session != nil && session.IsAdmin == 1
}

// List 返回当前登录人可读的令牌列表。
func (h *TokenHandle) List(c *web.Ctx) {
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
	if !h.isSuperAdmin(c) {
		req.All = false
	}
	rows, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, map[string]any{"list": rows})
}

// Create 签发一把令牌，并把一次性明文连同最新令牌列表回成片段。
func (h *TokenHandle) Create(c *web.Ctx) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.SetHeader("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.TokenCreateReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	body.UserID = userID(c)
	data, err := h.createFragmentData(c, body)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiTokenCreatedTemplate, data)
}

// createFragmentData 签发令牌并把片段要用的键一次性备齐（handler 只留绑定与出口）。
func (h *TokenHandle) createFragmentData(c *web.Ctx, body *aidto.TokenCreateReq) (map[string]any, error) {
	mineOnly := body.Mine
	if !h.isSuperAdmin(c) {
		mineOnly = true
	}
	res, rows, err := h.createWithRows(c, body, mineOnly)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"Token":       res.Token,
		"Tokens":      tokenRows(rows),
		"MineOnly":    mineOnly,
		"PanelURL":    c.Request().URL.Path,
		"HasRevoked":  hasRevokedToken(rows),
		"HideRevoked": false,
	}, nil
}

// createWithRows 签发令牌后立刻回读列表，让片段里的一次性明文与行事实同源。
// mineOnly 来自发起表单的 ?mine=1：在「我的令牌」页生成后要留在本人视图，
// 否则片段会把全站令牌列表换回来，看起来像是权限被放开了。
func (h *TokenHandle) createWithRows(c *web.Ctx, body *aidto.TokenCreateReq, mineOnly bool) (*aidto.TokenCreateResp, []aidto.TokenItem, error) {
	res, err := h.svc.Create(c.Request().Context(), body)
	if err != nil {
		return nil, nil, err
	}
	rows, err := h.svc.List(c.Request().Context(), &aidto.TokenListReq{All: !mineOnly, UserID: userID(c)})
	if err != nil {
		return nil, nil, err
	}
	return res, rows, nil
}

// Revoke 撤销一把令牌并回换过状态的行片段。
//
// 普通管理员只能撤销自己的令牌；超管可撤销任意令牌。共享页能看到全站令牌，
// 但撤销权仍按「本人 / 超管」收口，避免把查看页变成越权入口。
func (h *TokenHandle) Revoke(c *web.Ctx) {
	ownerID := int64(userID(c))
	if h.isSuperAdmin(c) {
		ownerID = 0
	}
	h.revokeWithOwner(c, ownerID)
}

func (h *TokenHandle) revokeWithOwner(c *web.Ctx, ownerID int64) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.SetHeader("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.TokenRevokeReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	item, err := h.svc.RevokeWithFact(c.Request().Context(), body.ID, ownerID)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiTokenRowTemplate, map[string]any{
		"Token": tokenRows([]aidto.TokenItem{item})[0],
	})
}

// PurgeRevoked 物理清理已撤销令牌并把整块令牌面板换回来。
// 权限复用 revoke 策略：能撤销就能清理自己撤销出来的垃圾行，不需要新权限码。
func (h *TokenHandle) PurgeRevoked(c *web.Ctx) {
	if h.svc == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.SetHeader("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.TokenPurgeReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	data, err := h.purgeFragmentData(c, body)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiTokenPanelTemplate, data)
}

// purgeFragmentData 清理已撤销令牌并回读整块面板所需的事实。
func (h *TokenHandle) purgeFragmentData(c *web.Ctx, body *aidto.TokenPurgeReq) (map[string]any, error) {
	body.UserID = int64(userID(c))
	// 只有超管能清全站：普通管理员进来时 All 一律按 false 处理。
	if body.All && !h.isSuperAdmin(c) {
		body.All = false
	}
	if _, err := h.svc.PurgeRevoked(c.Request().Context(), body); err != nil {
		return nil, err
	}
	rows, err := h.svc.List(c.Request().Context(), &aidto.TokenListReq{All: body.All, UserID: userID(c)})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"Tokens":      tokenRows(rows),
		"oob":         false,
		"HasRevoked":  hasRevokedToken(rows),
		"HideRevoked": body.HideRevoked,
		"MineOnly":    !body.All,
		"PanelURL":    panelPath(c, body.All),
	}, nil
}

// hasRevokedToken 判断列表里还有没有已撤销行：没有就不必渲染「隐藏 / 清理」两个动作。
func hasRevokedToken(rows []aidto.TokenItem) bool {
	for _, r := range rows {
		if r.Status == 0 {
			return true
		}
	}
	return false
}

// panelPath 是面板自身地址：本人视图回自己的页，全站视图回接入页。
func panelPath(c *web.Ctx, all bool) string {
	if all {
		return "/admin/ai/mcp"
	}
	return "/admin/my/ai-tokens"
}

// SetMcpEnabled 开关对外接入点，并把开关后的状态回成片段。
func (h *TokenHandle) SetMcpEnabled(c *web.Ctx) {
	if h.svc == nil || h.config == nil {
		aiErrExit(c, aienums.Err(aienums.ErrInternal))
		return
	}
	c.SetHeader("Cache-Control", "no-store")
	body, err := binding.ParseForm[aidto.McpToggleReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	enabled := strings.TrimSpace(body.Enabled) == "1"
	if err := h.svc.SetMcpEnabled(c.Request().Context(), h.config, enabled, userID(c)); err != nil {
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
