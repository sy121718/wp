package aihttp

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

// McpPageTemplate 是 MCP 接入页的整页模板。
const McpPageTemplate = "admin/ai/mcp"

// McpPageHandle 渲染 MCP 接入页：令牌、工具清单、scope 选项与接入点开关。
type McpPageHandle struct {
	tokens   *aiservice.AccessTokenService
	registry *mcp.Registry
	config   sysconfigcontract.Service
	dir      aicontract.PermDirectory
}

// NewMcpPageHandle 构造 MCP 页句柄：配置端口与权限目录都是构造型依赖。
func NewMcpPageHandle(tokens *aiservice.AccessTokenService, registry *mcp.Registry,
	config sysconfigcontract.Service, dir aicontract.PermDirectory) *McpPageHandle {
	return &McpPageHandle{tokens: tokens, registry: registry, config: config, dir: dir}
}

// Page 装配整页数据并渲染真实模板；列表读不出来就整页失败。
func (h *McpPageHandle) Page(c *gin.Context) {
	h.render(c, false)
}

// MyPage 渲染当前登录人的访问令牌：不暴露全站接入开关与工具清单。
func (h *McpPageHandle) MyPage(c *gin.Context) {
	h.render(c, true)
}

func (h *McpPageHandle) render(c *gin.Context, mineOnly bool) {
	data := h.pageData(c, mineOnly)
	if data == nil {
		return
	}
	pageview.RenderPage(c, McpPageTemplate, data)
}

// pageData 只服务整页渲染。令牌的生成与撤销回 JSON 事实，不借这块数据拼一次性明文。
func (h *McpPageHandle) pageData(c *gin.Context, mineOnly bool) *aidto.McpPageResp {
	ctx := c.Request.Context()

	tokens, err := h.tokens.List(ctx, &aidto.TokenListReq{All: !mineOnly, UserID: userID(c)})
	if err != nil {
		aiPageFail(c, err)
		return nil
	}

	// 标题与导语不在这里：它们是界面文案，由模板用全局 t 取词。
	return &aidto.McpPageResp{
		Endpoint:     mcpEndpointURL(c),
		Tokens:       utils.AnySlice(tokenRows(tokens)),
		Tools:        utils.AnySlice(h.tools()),
		ScopeOptions: utils.AnySlice(h.scopeOptions(ctx)),
		McpEnabled:   h.mcpEnabled(ctx),
		MineOnly:     mineOnly,
	}
}

func (h *McpPageHandle) tools() []aidto.ToolRow {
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

func (h *McpPageHandle) scopeOptions(ctx context.Context) []aidto.ScopeOption {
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
		if entries, err := h.dir.List(ctx, codes); err == nil {
			names := make(map[string]string, len(entries))
			for _, e := range entries {
				names[e.Code] = e.Name
			}
			for i := range out {
				if name := names[out[i].Code]; name != "" {
					out[i].Label = name + "（" + out[i].Code + "）"
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b aidto.ScopeOption) int { return cmp.Compare(a.Code, b.Code) })
	return out
}

func (h *McpPageHandle) mcpEnabled(ctx context.Context) bool {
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
func mcpEndpointURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}
	return scheme + "://" + c.Request.Host + "/mcp"
}
