package core

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"strings"

	json "go_wp/pkg/jsonx"
)

// MotionParts 由组件声明稳定的语义名和模板类名。画布和文档只接触语义名。
type MotionParts map[string]string

var motionPartName = regexp.MustCompile(`^[a-z][a-zA-Z0-9-]{0,63}$`)

func registerMotionParts(typ string, parts []MotionParts) MotionParts {
	if len(parts) == 0 {
		return nil
	}
	if len(parts) != 1 {
		panic("重复声明动效部件: " + typ)
	}
	for key, class := range parts[0] {
		if !motionPartName.MatchString(key) || !motionPartName.MatchString(class) {
			panic(fmt.Sprintf("组件 %s 动效部件非法: %s/%s", typ, key, class))
		}
	}
	return maps.Clone(parts[0])
}

func nodeMotion(node *Node) (InteractionProps, error) {
	var p struct {
		Advanced struct {
			Interaction InteractionProps `json:"interaction"`
		} `json:"advanced"`
	}
	err := json.Unmarshal(node.Props, &p)
	return p.Advanced.Interaction, err
}

func validateMotionTargets(node *Node) error {
	if !bytes.Contains(node.Props, []byte("animationTracks")) && !bytes.Contains(node.Props, []byte(`\u`)) {
		return nil
	}
	p, err := nodeMotion(node)
	if err != nil {
		return err
	}
	for _, t := range p.AnimationTracks {
		if t.Target != "" && registry[node.Type].motionParts[t.Target] == "" {
			return fmt.Errorf("节点 %s (%s) 未声明动效部件 %q", node.ID, node.Type, t.Target)
		}
	}
	return nil
}

// CompileItemStagger 仅为启用逐项交错的列表输出序号和等待上限。
// 延迟上限只约束列表自动累加的部分，作者显式填写的起始延迟和普通同级交错不变。
func (c *RenderContext) CompileItemStagger(node *Node, p InteractionProps) bool {
	if node == nil || !needsItemStagger(node, p, true) {
		return false
	}
	if c != nil && c.CSS != nil {
		if class := registry[node.Type].motionParts["item"]; class != "" {
			c.CSS.AddLocal(BreakpointDesktop, "."+NodeClass(node.ID)+" ."+class, []string{"--sky-stagger-cap: 1.5s"})
		}
	}
	return true
}

func needsItemStagger(node *Node, p InteractionProps, list bool) bool {
	if !p.TracksDisabled {
		for _, t := range p.AnimationTracks {
			if t.StaggerMs > 0 && (!list || t.Target != "") {
				return true
			}
		}
	}
	for _, child := range node.Children {
		if child == nil {
			continue
		}
		var cp InteractionProps
		if bytes.Contains(child.Props, []byte("staggerMs")) {
			cp, _ = nodeMotion(child)
		}
		if needsItemStagger(child, cp, false) {
			return true
		}
	}
	return false
}

func compileMotionParts(node *Node, p InteractionProps, b *CSSBuckets) {
	if p.TracksDisabled || len(p.AnimationTracks) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, t := range p.AnimationTracks {
		class := registry[node.Type].motionParts[t.Target]
		if class == "" || seen[class] {
			continue
		}
		seen[class] = true
		root := "." + NodeClass(node.ID)
		// 子组件（例如集合中的另一份列表）拥有自己的部件，不能被外层同类选择器穿透。
		sel := root + " ." + class + ":not(:where(" + root + ` [class*="sky-c-"] *))`
		compileTargetTracks(sel, t.Target, p, nil, b)
	}
}

// 有限时间且结尾恢复原状的轨道完成后释放 transform，避免压住悬停与按压。
// 自定义停留状态、滚动绑定和循环保留末帧。
func trackFill(t AnimationTrack) string {
	if t.Scroll != nil || t.Iterations == "infinite" || t.Preset == "marquee" {
		return "both"
	}
	if len(t.Frames) == 0 {
		return "backwards"
	}
	for _, f := range t.Frames {
		if f.Offset != 100 {
			continue
		}
		if f.Opacity != "" && f.Opacity != "1" || f.Filter != "" && f.Filter != "blur(0px)" {
			return "both"
		}
		switch f.Transform {
		case "", "translateY(0px)", "translateX(0px)", "rotate(360deg)", "rotate(0deg)", "scale(1)":
		default:
			return "both"
		}
	}
	return "backwards"
}

type scopedTrack struct {
	entry  animEntry
	device string
}

// 同一目标上的预设和作者轨道共享动画列表。仅有分端设置时才拆分视口规则。
func compileTargetTracks(sel, target string, p InteractionProps, base []animEntry, b *CSSBuckets) {
	var tracks []scopedTrack
	responsive := false
	for i, t := range p.AnimationTracks {
		if p.TracksDisabled || t.Target != target {
			continue
		}
		name, frames, err := trackDecls(sel, i, t)
		if err != nil || name == "" {
			continue
		}
		b.AddKeyframesDecls(name, frames)
		entry := trackAnimEntry(name, t)
		entry.delay = formatTrackNumber(float64(t.DelayMs)/1000) + "s"
		if t.StaggerMs > 0 && target == "item" && t.Scroll != nil && t.Scroll.Once && !t.Scroll.Scrub {
			// view 时间线按滚动进度推进；按本行列序移动进入区间起点，避免全局延迟累积到后续行。
			duration := t.DurationMs
			if duration <= 0 {
				duration = 600
			}
			percent := formatTrackNumber(float64(t.StaggerMs) * 100 / float64(duration))
			entry.rangeVal = "entry min(60%, calc(mod(var(--sky-item-index, 0), max(1, var(--sky-stagger-columns, 1))) * " + percent + "%)) entry 100%"
		} else if t.StaggerMs > 0 {
			step := formatTrackNumber(float64(t.StaggerMs)/1000) + "s"
			entry.delay = "calc(" + entry.delay + " + min(var(--sky-stagger-cap, 86400s), var(--sky-item-index, var(--sky-track-index, 0)) * " + step + "))"
		}
		tracks = append(tracks, scopedTrack{entry, t.Device})
		responsive = responsive || t.Device != ""
	}
	emit := func(device, media string) {
		all := append([]animEntry(nil), base...)
		normal := append([]animEntry(nil), base...)
		for _, t := range tracks {
			if t.device != "" && t.device != device {
				continue
			}
			all = append(all, t.entry)
			if t.entry.timeline != "--sky-section" {
				normal = append(normal, t.entry)
			}
		}
		if len(normal) > len(base) {
			decls := trackLists(normal)
			if media == "" {
				b.AddLocal(BreakpointDesktop, sel, decls)
			} else {
				b.motionRule(media, sel, decls)
			}
		}
		if len(normal) != len(all) {
			b.scopedMotionRule(media, stageActive, sel, trackLists(all))
		}
	}
	if responsive {
		emit(BreakpointDesktop, "@media (width > 1024px)")
		emit(BreakpointTablet, "@media (767px < width <= 1024px)")
		emit(BreakpointMobile, breakpointMedia[BreakpointMobile])
	} else if len(tracks) != 0 {
		emit("", "")
	}
	if len(base) != 0 || len(tracks) != 0 {
		b.AddLocalReducedMotion(sel, []string{"animation: none"})
	}
}

func trackLists(entries []animEntry) []string {
	delays := make([]string, len(entries))
	for i, e := range entries {
		delays[i] = firstNonEmpty(e.delay, "0s")
	}
	return append(animLists(entries), "animation-delay: "+strings.Join(delays, ", "))
}
