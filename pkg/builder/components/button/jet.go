package button

import (
	"fmt"
	"html"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	Tag string

	Attrs string

	Text string

	IconPrefix string
	IconSuffix string

	// IconMedia 表示图标来自媒体库图片（渲染 <img> 而非内联 SVG）。
	// 由 source 归一化而来：模板不直接读原始 source，避免「空值该算哪种」的分支散落两处。
	IconMedia bool

	Loading string

	IsEager bool

	Skeleton bool

	Class string

	FetchPriority string

	FetchHigh bool
	FetchLow  bool

	FeatureAttrs []string
}

func BuildView(p *Props, content core.ContentResolver, siteLink func(string) string) (View, error) {
	fragment, err := buildIconFragment(p)
	if err != nil {
		return View{}, err
	}
	tag, attrs, err := buildAttrs(p, content, siteLink)
	if err != nil {
		return View{}, err
	}
	if p.HoldMs > 0 {
		attrs += fmt.Sprintf(` data-hold-confirm="%d"`, p.HoldMs)
	}
	if p.Magnetic {
		attrs += ` data-magnetic`
	}
	v := View{Tag: tag, Attrs: attrs, Text: p.Text, Loading: p.Loading, FetchPriority: p.FetchPriority}

	if p.Action == ActionModal {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-modal-open")
	}
	if p.HoldMs > 0 {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-hold-confirm")
	}
	if p.Magnetic {
		v.FeatureAttrs = append(v.FeatureAttrs, "data-magnetic")
	}
	if p.Icon != nil {
		v.IconMedia = p.Icon.iconSource() == "media"
		switch p.Icon.Position {
		case "suffix", "bottom":
			v.IconSuffix = fragment
		default:
			v.IconPrefix = fragment
		}
	}
	return v, nil
}

func (v *View) ApplyImageLoading(d core.ImageDefaults) bool {
	attrs := core.ResolveImageLoading(v.Loading, d)
	v.IsEager, v.Skeleton = attrs.IsEager, attrs.Skeleton

	v.Class = core.ImageSkeletonClass("", attrs.Skeleton)
	fp := core.ResolveFetchPriority(v.FetchPriority)
	v.FetchHigh, v.FetchLow = fp.High, fp.Low
	return attrs.Skeleton
}

// buildIconFragment 产出图标内联内容：内置图标取图标库的 SVG 内部路径，媒体图片取转义后的地址。
// 两种来源都没有配置时返回空串 —— 按钮退化为纯文字（或纯图标按钮不留空壳）。
func buildIconFragment(p *Props) (string, error) {
	if p.Icon == nil {
		return "", nil
	}
	switch p.Icon.iconSource() {
	case "builtin":
		if p.Icon.Name == "" {
			return "", nil
		}
		inner, ok := core.IconInner(p.Icon.Name)
		if !ok {
			return "", fmt.Errorf("无效的内置图标: %q", p.Icon.Name)
		}
		return inner, nil
	default:
		if p.Icon.URL == "" {
			return "", nil
		}
		// 模板层通过 safeURL(...) 做协议校验与属性转义，此处返回原始 URL 避免双重转义。
		return p.Icon.URL, nil
	}
}

func buildAttrs(p *Props, content core.ContentResolver, siteLink func(string) string) (tag, attrs string, err error) {
	if siteLink == nil {
		siteLink = func(s string) string { return s }
	}
	tag = "a"
	switch p.Action {
	case ActionModal:
		tag = "button"
		if strings.TrimSpace(p.Value) != "" {
			attrs = ` type="button" data-modal-open="` + html.EscapeString(p.Value) + `"`
		} else {
			attrs = ` type="button"`
		}
	case ActionLink:
		if content == nil {
			return "", "", fmt.Errorf("%w，无法解析动态链接", core.ErrContentResolverRequired)
		}

		if p.Binding == nil || p.Binding.Field == "" {
			return "", "", fmt.Errorf("动态链接动作缺少绑定字段（binding.field），请配置绑定或改用其他动作")
		}
		v, e := content.ResolveString(p.Binding.Field)
		if e != nil {
			return "", "", fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, e)
		}
		if v == "" {
			return "", "", fmt.Errorf("绑定字段 %q 为空，无 fallback 兜底", p.Binding.Field)
		}

		if !core.IsSafeURL(v) {
			return tag, "", nil
		}
		attrs = ` href="` + html.EscapeString(v) + `"`
	case ActionAnchor:
		attrs = ` href="#` + html.EscapeString(p.Value) + `"`
	case ActionNative, ActionInternal:
		// 节点绑定会在文档校验之后写入当前条目的链接，输出前再次校验最终地址。
		href := siteLink(p.Value)
		if !core.IsSafeURL(href) {
			return tag, "", nil
		}
		attrs = ` href="` + html.EscapeString(href) + `"`
	default:
		if !core.IsSafeURL(p.Value) {
			return tag, "", nil
		}
		attrs = ` href="` + html.EscapeString(p.Value) + `"`
		relParts := []string{}
		if p.Target == "blank" {
			attrs += ` target="_blank"`
			relParts = append(relParts, "noopener", "noreferrer")
		}
		if p.Rel == "nofollow" || p.Rel == "sponsored" {
			relParts = append(relParts, p.Rel)
		}
		if len(relParts) > 0 {
			attrs += ` rel="` + strings.Join(relParts, " ") + `"`
		}
	}
	return tag, attrs, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return v.FeatureAttrs, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}

	var extraClasses []string
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)
	classes = append(classes, extraClasses...)

	view, err := BuildView(&p, ctx.Content, ctx.ResolveSiteLink)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}

	if aware, ok := any(&view).(core.ImageLoadingAware); ok && aware.ApplyImageLoading(ctx.ImageDefaults) {
		core.AddImageSkeletonCSS(ctx.CSS)
	}
	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:       Type,
		Template:   "button",
		NodeID:     node.ID,
		Classes:    strings.Join(classes, " "),
		TopLevel:   topLevel,
		Props:      p,
		V:          view,
		Tag:        view.Tag,
		Attrs:      view.Attrs,
		Text:       view.Text,
		IconPrefix: view.IconPrefix,
		IconSuffix: view.IconSuffix,
	}, nil
}
