package aihttp

import (
	"cmp"
	"context"
	"slices"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

// TokensPageTemplate 是开放 API 令牌页的整页模板。
const TokensPageTemplate = "admin/ai/mcp"

// TokensPage 渲染开放 API 令牌管理页（全站视图）。
func (h *Handle) TokensPage(c *web.Ctx) (web.Result, error) {
	return h.renderTokens(c, false)
}

// MyTokensPage 渲染当前登录人的令牌。
func (h *Handle) MyTokensPage(c *web.Ctx) (web.Result, error) {
	return h.renderTokens(c, true)
}

func (h *Handle) renderTokens(c *web.Ctx, mineOnly bool) (web.Result, error) {
	data, err := h.tokenPageData(c, mineOnly)
	if err != nil {
		return nil, aiErrFact(err)
	}
	if c.QueryValue("panel") == "1" {
		return c.Fragment(aiTokenPanelTemplate, map[string]any{
			"Tokens":      data.Tokens,
			"HasRevoked":  data.HasRevoked,
			"HideRevoked": data.HideRevoked,
			"MineOnly":    data.MineOnly,
			"PanelURL":    data.PanelURL,
			"csrf_token":  c.GetString("csrf_token"),
		}), nil
	}
	return c.View(TokensPageTemplate, data), nil
}

func (h *Handle) tokenPageData(c *web.Ctx, mineOnly bool) (*aidto.McpPageResp, error) {
	ctx := c.Request().Context()
	if h.tokens == nil {
		return nil, aienums.Err(aienums.ErrInternal)
	}
	tokens, err := h.tokens.List(ctx, &aidto.TokenListReq{All: !mineOnly, UserID: userID(c)})
	if err != nil {
		return nil, err
	}
	opts := h.scopeOptions(ctx)
	hideRevoked := c.QueryValue("hideRevoked") == "1"
	visible := make([]aidto.TokenItem, 0, len(tokens))
	for _, t := range tokens {
		if t.Status == 0 && hideRevoked {
			continue
		}
		visible = append(visible, t)
	}
	rows := tokenRows(visible)
	return &aidto.McpPageResp{
		Endpoint:     apiEndpointURL(c),
		Tokens:       utils.AnySlice(rows),
		HasRevoked:   hasRevokedToken(tokens),
		HideRevoked:  hideRevoked,
		PanelURL:     c.Request().URL.Path,
		ScopeOptions: utils.AnySlice(opts),
		ScopeGroups:  utils.AnySlice(scopeGroupsOf(opts)),
		MineOnly:     mineOnly,
	}, nil
}

func scopeGroupsOf(opts []aidto.ScopeOption) []aidto.ScopeGroup {
	out := make([]aidto.ScopeGroup, 0, 16)
	var cur *aidto.ScopeGroup
	curKey := ""
	for _, o := range opts {
		key := o.Code
		if i := strings.IndexAny(key, ":."); i > 0 {
			key = key[:i]
		}
		if cur == nil || key != curKey {
			out = append(out, aidto.ScopeGroup{Module: key})
			cur = &out[len(out)-1]
			curKey = key
		}
		cur.Items = append(cur.Items, o)
	}
	return out
}

// scopeOptions 列出可作为令牌 scope 的权限点（来自权限目录的已启用项）。
func (h *Handle) scopeOptions(ctx context.Context) []aidto.ScopeOption {
	if h.dir == nil {
		return nil
	}
	perms, err := h.dir.ListEnabledPermissions(ctx)
	if err != nil || len(perms) == 0 {
		return nil
	}
	out := make([]aidto.ScopeOption, 0, len(perms))
	for _, p := range perms {
		if p.PermissionCode == "" {
			continue
		}
		label := p.PermissionCode
		if p.PermissionName != "" {
			label = p.PermissionName + "（" + p.PermissionCode + "）"
		}
		out = append(out, aidto.ScopeOption{Code: p.PermissionCode, Label: label, Name: label})
	}
	slices.SortFunc(out, func(a, b aidto.ScopeOption) int { return cmp.Compare(a.Code, b.Code) })
	return out
}

// apiEndpointURL 按当前请求推出 Open API v1 根地址。
func apiEndpointURL(c *web.Ctx) string {
	scheme := "http"
	if c.Request().TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}
	return scheme + "://" + c.Request().Host + "/api/v1"
}
