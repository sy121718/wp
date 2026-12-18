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
	Index  int
	Form   string
	Points string
}

type FaceView struct {
	Level   int
	Current bool
	Mouth   string
}

type View struct {
	Style     string
	Stars     []StarView
	Faces     []FaceView
	FaceLevel int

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
		stars = append(stars, StarView{Index: i, Form: form, Points: starPoints})
	}
	style := strings.TrimSpace(p.Style)
	if style == "" {
		style = "stars"
	}
	faceLevel := 0
	if p.Value > 0 && max > 0 {
		faceLevel = int(p.Value/float64(max)*5 + 0.5)
		if faceLevel < 1 {
			faceLevel = 1
		} else if faceLevel > 5 {
			faceLevel = 5
		}
	}
	mouths := [5]string{
		"M8 16.5c1.2-1.8 6.8-1.8 8 0",
		"M8.5 15.5c1.4-.9 5.6-.9 7 0",
		"M8 15h8",
		"M8.5 14.2c1.4 1.4 5.6 1.4 7 0",
		"M7.8 13.8c1.5 2.6 6.9 2.6 8.4 0",
	}
	faces := make([]FaceView, 5)
	for i := range 5 {
		lvl := i + 1
		faces[i] = FaceView{
			Level:   lvl,
			Current: lvl == faceLevel,
			Mouth:   mouths[i],
		}
	}
	caption := strings.TrimSpace(p.Caption)
	v := View{
		Style: style, Stars: stars, Faces: faces, FaceLevel: faceLevel, Caption: caption, HasCaption: caption != "",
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
