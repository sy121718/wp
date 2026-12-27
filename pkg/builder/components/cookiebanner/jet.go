package cookiebanner

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Text       string
	AcceptText string
	RejectText string
	HasReject  bool
	PolicyURL  string
	PolicyText string
	HasPolicy  bool
	Position   string
	Persist    bool
	StorageKey string
}

func CompileCSS(id string, p *Props, b *core.CSSBuckets) { compileCSS(id, p, b) }

// DeclareFeatures 把增强脚本要读的属性登记进编译期特征表。
func (v View) DeclareFeatures() (attrs, classes []string) {
	classes = []string{"btn", "btn-primary"}
	if v.HasReject {
		classes = append(classes, "btn-secondary")
	}
	return []string{"data-cookie-banner"}, classes
}

func BuildView(p *Props) View {
	return buildViewWithLink(p, nil)
}

func buildViewWithLink(p *Props, siteLink func(string) string) View {
	text := strings.TrimSpace(p.Text)
	accept := strings.TrimSpace(p.AcceptText)
	if text == "" {
		text = tFallback("cookietext", "我们使用 Cookie 改善您的浏览体验。")
	}
	if accept == "" {
		accept = tFallback("cookieaccept", "接受")
	}
	reject := strings.TrimSpace(p.RejectText)
	policyURL := strings.TrimSpace(p.PolicyURL)
	if policyURL != "" {
		policyURL = core.SiteLinkOrSame(siteLink, policyURL)
	}
	return View{
		Text: text, AcceptText: accept, RejectText: reject, HasReject: reject != "",
		PolicyURL: policyURL, PolicyText: strings.TrimSpace(p.PolicyText), HasPolicy: policyURL != "",
		Position: positionOf(p.Position), Persist: p.Persist, StorageKey: storageKey(p.StorageKey),
	}
}

// tFallback 只在 Go 侧给 BuildView 兜底文案；模板的可见中文统一走 t(...)。
func tFallback(_, fallback string) string { return fallback }

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	view := buildViewWithLink(&p, ctx.ResolveSiteLink)
	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{Type: Type, Template: "cookiebanner", NodeID: node.ID,
		Classes: strings.Join(classes, " "), TopLevel: topLevel, Props: p, V: view}, nil
}
