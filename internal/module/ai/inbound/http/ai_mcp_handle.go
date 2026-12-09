package aihttp

import (
	"cmp"
	"context"
	"slices"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// McpPageTemplate 是 MCP 接入页的整页模板。
const McpPageTemplate = "admin/ai/mcp"

// McpPage 装配 MCP 接入页数据并渲染真实模板：令牌、工具清单、scope 选项与接入点开关；列表读不出来就整页失败。
func (h *Handle) McpPage(c *web.Ctx) {
	h.renderMcp(c, false)
}

// MyPage 渲染当前登录人的访问令牌：不暴露全站接入开关与工具清单。
func (h *Handle) MyMcpPage(c *web.Ctx) {
	h.renderMcp(c, true)
}

func (h *Handle) renderMcp(c *web.Ctx, mineOnly bool) {
	data := h.pageData(c, mineOnly)
	if data == nil {
		return
	}
	// ?panel=1 只回令牌面板：隐藏已撤销是「同一份数据的显示口径」，不需要整页重载。
	if c.QueryValue("panel") == "1" {
		pageview.RenderFragment(c, aiTokenPanelTemplate, map[string]any{
			"Tokens":       data.Tokens,
			"HasRevoked":   data.HasRevoked,
			"HideRevoked":  data.HideRevoked,
			"MineOnly":     data.MineOnly,
			"PanelURL":     data.PanelURL,
			"csrf_token":   c.GetString("csrf_token"),
		})
		return
	}
	pageview.RenderPage(c, McpPageTemplate, data)
}

// pageData 只服务整页渲染。令牌的生成与撤销回 JSON 事实，不借这块数据拼一次性明文。
func (h *Handle) pageData(c *web.Ctx, mineOnly bool) *aidto.McpPageResp {
	ctx := c.Request().Context()

	tokens, err := h.tokens.List(ctx, &aidto.TokenListReq{All: !mineOnly, UserID: userID(c)})
	if err != nil {
		aiPageFail(c, err)
		return nil
	}

	opts := h.scopeOptions(ctx)
	// 已撤销行留下列表供审计，但可以只按「有效」看：同一份数据，两个显示口径。
	hideRevoked := c.QueryValue("hideRevoked") == "1"
	visible := make([]aidto.TokenItem, 0, len(tokens))
	for _, t := range tokens {
		if t.Status == 0 && hideRevoked {
			continue
		}
		visible = append(visible, t)
	}
	// 模板读的是 TokenRow（Prefix / Revoked / LastUsed / ExpiresAt）：service 交的
	// TokenItem 没有这些字段，直接塞进 Tokens 会让 Jet 在渲染行的第一列就中断（整页 500）。
	// 与写回复（撤销行、清理面板）走同一个转换，两条路径的行形状不出现第二份。
	rows := tokenRows(visible)
	// 标题与导语不在这里：它们是界面文案，由模板用全局 t 取词。
	return &aidto.McpPageResp{
		Endpoint:     mcpEndpointURL(c),
		Tokens:       utils.AnySlice(rows),
		HasRevoked:   hasRevokedToken(tokens),
		HideRevoked:  hideRevoked,
		PanelURL:     c.Request().URL.Path,
		Tools:        utils.AnySlice(h.tools()),
		ScopeOptions: utils.AnySlice(opts),
		ScopeGroups:  utils.AnySlice(scopeGroupsOf(opts)),
		McpEnabled:   h.mcpEnabled(ctx),
		MineOnly:     mineOnly,
	}
}

func (h *Handle) tools() []aidto.ToolRow {
	if h.registry == nil {
		return nil
	}
	list := h.registry.List()
	out := make([]aidto.ToolRow, 0, len(list))
	for _, t := range list {
		out = append(out, aidto.ToolRow{
			Name:        t.Name(),
			Description: t.Description(),
			Permission:  string(t.Permission()),
		})
	}
	return out
}

// scopeGroupsOf 按权限码的模块前缀分组（code 形如 "product:list"）。
// 输入已按 Code 升序，因此同前缀项天然连续，一次线性扫描即可。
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

func (h *Handle) scopeOptions(ctx context.Context) []aidto.ScopeOption {
	if h.registry == nil {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]aidto.ScopeOption, 0, 8)
	for _, t := range h.registry.List() {
		p := t.Permission()
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, aidto.ScopeOption{Code: p, Label: p})
	}
	// 名称一次性批量取；读不到就保留原始码，不让整页失败。
	if h.dir != nil && len(out) > 0 {
		codes := make([]string, 0, len(out))
		for _, o := range out {
			codes = append(codes, o.Code)
		}
		if entries, err := h.dir.ListByCodes(ctx, codes); err == nil {
			names := make(map[string]string, len(entries))
			for _, e := range entries {
				names[e.PermissionCode] = e.PermissionName
			}
			for i := range out {
				if name := names[out[i].Code]; name != "" {
					out[i].Label = name + "（" + out[i].Code + "）"
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b aidto.ScopeOption) int { return cmp.Compare(a.Code, b.Code) })
	for i := range out {
		out[i].Name = out[i].Label
	}
	return out
}

func (h *Handle) mcpEnabled(ctx context.Context) bool {
	if h.config == nil {
		return false
	}
	g, err := h.config.GetGroup(ctx, sysconfigcontract.GroupAI)
	if err != nil || g == nil {
		return false
	}
	on, _ := g.Data[sysconfigcontract.KeyMCPEnabled].(bool)
	return on
}

// mcpEndpointURL 按当前请求推出对外 MCP 端点地址。
func mcpEndpointURL(c *web.Ctx) string {
	scheme := "http"
	if c.Request().TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}
	return scheme + "://" + c.Request().Host + "/mcp"
}
