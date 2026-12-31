package core

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
)

//go:embed motion_profiles.json
var motionProfileJSON []byte

type motionProfile struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Image   string `json:"image"`
	Card    string `json:"card"`
	Button  string `json:"button"`
	Hover   string `json:"hover"`
	Active  string `json:"active"`
	Easing  string `json:"easing"`
}

var motionProfiles = func() map[string]motionProfile {
	var profiles map[string]motionProfile
	if err := json.Unmarshal(motionProfileJSON, &profiles); err != nil {
		panic(err)
	}
	for k, p := range profiles {
		for _, entrance := range []string{p.Heading, p.Text, p.Image, p.Card, p.Button} {
			if !allowedEntrance[entrance] || !allowedHoverEffect[p.Hover] || !allowedActiveEffect[p.Active] || !allowedEntranceEasing[p.Easing] {
				panic("非法内置动效风格 " + k)
			}
		}
	}
	return profiles
}()

// MotionDefaults 仅在编译上下文中传递，避免写回组件文档。
type MotionDefaults struct{ Profile, Hover, Active string }

func (m MotionDefaults) Validate() error {
	if _, ok := motionProfiles[m.Profile]; !ok && m.Profile != "" && m.Profile != "off" {
		return fmt.Errorf("无效的动效风格 %q", m.Profile)
	}
	if !allowedHoverEffect[m.Hover] && m.Hover != "off" {
		return fmt.Errorf("无效的默认悬浮 %q", m.Hover)
	}
	if !allowedActiveEffect[m.Active] && m.Active != "off" {
		return fmt.Errorf("无效的默认按压 %q", m.Active)
	}
	return nil
}

func (c *RenderContext) applyMotionDefaults(node *Node, p *InteractionProps) {
	if c == nil || p.DefaultsOff || c.MotionDefaults.Profile == "off" {
		return
	}
	m := c.MotionDefaults
	if m.Profile == "" {
		c.ApplyScrollReveal(p)
		if m.Hover == "" && m.Active == "" {
			return
		}
	}
	if len(p.AnimationTracks) > 0 || p.Sticky || p.ScrollStory != "" || p.LoopEffect != "" {
		return
	}
	style := motionProfiles[m.Profile]
	entrance := ""
	canHover := p.HoverEffect == "" && !p.HoverLift && p.PointerEffect == ""
	imageHover, cardHover := strings.HasPrefix(m.Hover, "img-"), strings.HasPrefix(m.Hover, "card-")
	switch node.Type {
	case "core.heading":
		entrance = style.Heading
	case "core.text", "core.counter":
		entrance = style.Text
	case "core.image":
		entrance = style.Image
		if canHover && imageHover {
			p.HoverEffect = m.Hover
		}
	case "core.card", "core.statcard", "core.infobox":
		entrance = style.Card
		if canHover && cardHover {
			p.HoverEffect = m.Hover
		}
	case "core.button":
		entrance = style.Button
		hover, active := m.Hover, m.Active
		if hover == "" || imageHover || cardHover {
			hover = style.Hover
		}
		if active == "" {
			active = style.Active
		}
		if canHover && hover != "off" {
			p.HoverEffect = hover
		}
		if p.ActiveEffect == "" && active != "off" {
			p.ActiveEffect = active
		}
	default:
		return
	}
	if m.Profile == "" || c.RevealInherit != "on" || p.Entrance != "" || p.ScrollReveal != "" {
		return
	}
	if c.RevealDefaultEntrance != "" {
		entrance = c.RevealDefaultEntrance
	}
	if entrance == "" || entrance == "off" {
		return
	}
	p.Entrance = entrance
	p.ScrollReveal = "reveal"
	if p.EntranceEasing == "" {
		p.EntranceEasing = style.Easing
	}
	if p.EntranceDelay == 0 && c.MotionIndex > 0 {
		p.defaultStagger = min(c.MotionIndex, 3)
	}
}
