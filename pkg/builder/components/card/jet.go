package card

import (
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/richtext"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	HasImage bool

	ImageSrc string

	HasBadge bool

	BadgeText string

	TitleTag string

	Title string

	Text string

	HasButton bool

	Label string

	ButtonLink string

	Loading string

	IsEager bool

	Skeleton bool

	Class string

	FetchPriority string

	FetchHigh bool
	FetchLow  bool

	TiltGlare bool

	FilterCategory string
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.TiltGlare {
		attrs = []string{"data-card-tilt"}
	}
	if v.HasButton {
		classes = []string{"btn", "btn-primary"}
	}
	return attrs, classes
}

func BuildView(p *Props, siteLink func(string) string) View {
	titleTag := p.TitleTag
	switch titleTag {
	case "h2", "h3", "h4", "h5":
	default:
		titleTag = "h3"
	}
	badge := strings.TrimSpace(p.BadgeText)
	var imageClass string
	if !p.Advanced.Interaction.TracksDisabled {
		for _, track := range p.Advanced.Interaction.AnimationTracks {
			if track.Target == "image" {
				imageClass = "sky-card-image"
				break
			}
		}
	}
	return View{
		TitleTag:       titleTag,
		HasImage:       p.ImageSrc != "",
		ImageSrc:       p.ImageSrc,
		Class:          imageClass,
		HasBadge:       badge != "",
		BadgeText:      badge,
		Title:          p.Title,
		Text:           richtext.RichTextHTML(p.Text),
		HasButton:      p.Label != "" && p.ButtonLink != "",
		Label:          p.Label,
		ButtonLink:     core.SiteLinkOrSame(siteLink, p.ButtonLink),
		Loading:        p.Loading,
		FetchPriority:  p.FetchPriority,
		TiltGlare:      p.TiltGlare,
		FilterCategory: strings.TrimSpace(p.FilterCategory),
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
	return core.AtomViewOf(node, topLevel, ctx, Type, "card", CompileCSS, func(p *Props) View {
		return BuildView(p, ctx.ResolveSiteLink)
	})
}
