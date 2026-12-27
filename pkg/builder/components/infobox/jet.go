package infobox

import (
	"go_wp/pkg/richtext"
	"strings"

	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	HasLink   bool
	WholeLink bool
	LinkName  string

	HasBtn bool

	Link string

	Label string

	HasMedia bool

	MediaSrc string

	MediaAlt string

	HasIcon bool

	IconSVG string

	Subtitle string

	Title string

	TitleTag string

	Text string

	Loading string

	IsEager bool

	Skeleton bool

	Class string

	FetchPriority string

	FetchHigh bool
	FetchLow  bool

	Horizontal bool
}

func BuildView(p *Props, siteLink func(string) string) View {
	v := View{
		Horizontal: p.IconPosition == "left" || p.IconPosition == "right",
	}

	if p.MediaImage != "" {
		v.HasMedia = true
		v.MediaSrc = p.MediaImage
		v.MediaAlt = p.MediaAlt
	} else if p.Icon != "" {
		v.HasIcon = true
		if svg, ok := core.IconSVG(p.Icon); ok {
			v.IconSVG = svg
		}
	}
	v.Subtitle = p.Subtitle
	v.Title = p.Title
	switch p.TitleTag {
	case "h2", "h3", "h4", "div":
		v.TitleTag = p.TitleTag
	default:
		v.TitleTag = "h3"
	}
	v.Text = richtext.RichTextHTML(p.Text)
	v.Loading = p.Loading
	v.FetchPriority = p.FetchPriority

	if strings.TrimSpace(p.Link) != "" {
		v.HasLink = true
		v.Link = core.SiteLinkOrSame(siteLink, p.Link)
		if strings.TrimSpace(p.Label) != "" {
			v.HasBtn = true
			v.Label = p.Label
		}
	}
	v.WholeLink = v.HasLink && !v.HasBtn
	if v.WholeLink {
		v.LinkName = wholeLinkName(v)
	}
	return v
}

// 主链接只复用作者内容；HTML tokenizer 保留实体文本而不把标签带入名称。
func wholeLinkName(v View) string {
	candidates := []string{v.Title, v.Subtitle}
	if v.HasMedia {
		candidates = append(candidates, v.MediaAlt)
	}
	for _, value := range candidates {
		if name := strings.TrimSpace(value); name != "" {
			return name
		}
	}
	var text strings.Builder
	tokenizer := html.NewTokenizer(strings.NewReader(v.Text))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()), " ")
		case html.TextToken:
			text.WriteString(string(tokenizer.Text()))
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			text.WriteByte(' ')
		}
	}
}

func (v *View) ApplyImageLoading(d core.ImageDefaults) bool {
	attrs := core.ResolveImageLoading(v.Loading, d)
	v.IsEager, v.Skeleton = attrs.IsEager, attrs.Skeleton
	v.Class = core.ImageSkeletonClass(v.Class, attrs.Skeleton)
	fp := core.ResolveFetchPriority(v.FetchPriority)
	v.FetchHigh, v.FetchLow = fp.High, fp.Low
	return attrs.Skeleton
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "infobox", CompileCSS, func(p *Props) View {
		return BuildView(p, ctx.ResolveSiteLink)
	})
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.HasBtn {
		classes = []string{"btn", "btn-primary"}
	}
	return nil, classes
}
