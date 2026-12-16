package rating

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

const (
	starFormFull  = "full"
	starFormHalf  = "half"
	starFormEmpty = "empty"
)

type StarView struct {
	Form string

	Points string
}

type View struct {
	Stars []StarView

	Caption    string
	HasCaption bool

	ValueText string
	MaxText   string

	AriaLabel func(tpl string) string
}

const TextKeyLabel = "siteRatingLabel"

func BuildView(p *Props) View {
	max := effectiveMax(p)
	full := fullCount(p)
	half := hasHalf(p)

	stars := make([]StarView, 0, max)
	for i := range max {
		var form string
		switch {
		case i < full:
			form = starFormFull
		case i == full && half:
			form = starFormHalf
		default:
			form = starFormEmpty
		}
		stars = append(stars, StarView{Form: form, Points: starPoints})
	}
	caption := strings.TrimSpace(p.Caption)
	v := View{
		Stars: stars, Caption: caption, HasCaption: caption != "",
		ValueText: strconv.FormatFloat(p.Value, 'f', -1, 64),
		MaxText:   strconv.Itoa(effectiveMax(p)),
	}
	v.AriaLabel = func(tpl string) string {
		switch strings.Count(tpl, "%s") {
		case 2:
			return fmt.Sprintf(tpl, v.ValueText, v.MaxText)
		case 1:
			return fmt.Sprintf(tpl, v.ValueText)
		default:
			return tpl
		}
	}
	return v
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "rating", CompileCSS, BuildView)
}
