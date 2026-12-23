package heading

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	AnchorID string

	Tag string

	Subtitle string

	// RootClasses 是包住「副标题 + 标题」的 grid 容器类名（无副标题时容器不输出）。
	RootClasses string

	// PosClass 加在主标题上，决定它在九宫格里让到哪（sky-h-top-left 等）。
	PosClass string

	// SubPosClass 加在副标题上，决定它占哪一格（sky-heading-sub-pos-top-left 等）。
	SubPosClass string

	Text string

	Highlight bool

	Segments []string
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	tag := p.Tag
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6", "div", "span", "p":
	default:
		tag = "h2"
	}

	text := p.Text
	if p.Binding != nil && p.Binding.Field != "" {
		if content == nil {
			return View{}, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, p.Binding.Field)
		}
		v, err := content.ResolveString(p.Binding.Field)
		if err != nil {
			return View{}, fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, err)
		}
		if v != "" {
			text = v
		} else if p.Binding.Fallback != "" {
			text = p.Binding.Fallback
		}
	}

	view := View{AnchorID: p.AnchorID, Tag: tag, Subtitle: p.Subtitle, Text: text, Highlight: p.HighlightColor != ""}
	if p.Subtitle != "" {
		// 容器只承担 grid 布局；位置类同时加在**主标题**（sky-h-*，决定它让到哪）
		// 和**副标题**（sky-heading-sub-*，决定它占哪格）身上。
		// 未配置位置时走 CSS 默认（副标题在上方、主标题占下方两行）。
		view.RootClasses = "sky-heading-wrap"
		pos := subtitlePosOf(p.SubtitlePos)
		if pos != "" {
			view.PosClass = "sky-h-" + pos
			view.SubPosClass = "sky-heading-sub-pos-" + pos
		}
	}

	if textAnimOn(p) {
		view.Segments = splitTextSegments(text, p.TextAnim)
	}
	return view, nil
}

// subtitlePositions 是副标题可用的九种位置。值是九宫格的「行-列」。
var subtitlePositions = map[string]bool{
	"top-left": true, "top-center": true, "top-right": true,
	"middle-left": true, "middle-center": true, "middle-right": true,
	"bottom-left": true, "bottom-center": true, "bottom-right": true,
}

// subtitlePosOf 归一位置值：不认识的值返回空串（走 CSS 默认），
// 避免脏数据把类名拼成半截（如 "sky-heading-sub-foo"）。
func subtitlePosOf(raw string) string {
	v := strings.TrimSpace(raw)
	if subtitlePositions[v] {
		return v
	}
	return ""
}

const maxTextSegments = 120

func splitTextSegments(text, mode string) []string {
	if text == "" {
		return nil
	}
	var segs []string
	if mode == "words" {
		for _, w := range strings.SplitAfter(text, " ") {
			if w != "" {
				segs = append(segs, w)
			}
		}
	} else {
		for _, r := range text {
			segs = append(segs, string(r))
		}
	}
	if len(segs) == 0 || len(segs) > maxTextSegments {
		return nil
	}
	return segs
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "heading", CompileCSS, func(p *Props, content core.ContentResolver) (View, error) {
		view, err := BuildView(p, content)
		// 作者锚点只属于主实例，重复轨道保留自己的内部 DOM 身份。
		if !ctx.PrimaryCopy() {
			view.AnchorID = ""
		}
		return view, err
	})
}
