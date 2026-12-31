package core

import "testing"

func TestMotionDefaultsRespectExplicitFields(t *testing.T) {
	c := &RenderContext{MotionDefaults: MotionDefaults{Profile: "natural", Hover: "off", Active: "ring"}, RevealInherit: "on", MotionIndex: 99}
	button := &Node{Type: "core.button"}
	p := InteractionProps{EntranceDuration: "slow", EntranceEasing: "classic"}
	c.applyMotionDefaults(button, &p)
	if p.Entrance != "fade-in" || p.EntranceDuration != "slow" || p.EntranceEasing != "classic" || p.ActiveEffect != "ring" || p.HoverEffect != "" || p.defaultStagger != 3 {
		t.Fatalf("属性继承错误 %+v", p)
	}
	for _, in := range []InteractionProps{{DefaultsOff: true}, {Sticky: true}, {AnimationTracks: []AnimationTrack{{}}}, {ScrollStory: "zoom"}, {LoopEffect: "drift"}} {
		c.applyMotionDefaults(button, &in)
		if in.Entrance != "" || in.ActiveEffect != "" {
			t.Fatalf("不应套用默认动效 %+v", in)
		}
	}
	c.RevealInherit = "off"
	p = InteractionProps{}
	c.applyMotionDefaults(button, &p)
	if p.Entrance != "" || p.ActiveEffect != "ring" {
		t.Fatal("父节点应仅抑制重复入场")
	}
}

func TestMotionDefaultsHoverTargets(t *testing.T) {
	for _, tc := range []struct{ hover, target, want string }{
		{"img-zoom", "core.image", "img-zoom"},
		{"img-zoom", "core.button", "lift"},
		{"card-light", "core.card", "card-light"},
		{"card-light", "core.image", ""},
		{"lift", "core.card", ""},
	} {
		c := &RenderContext{MotionDefaults: MotionDefaults{Profile: "natural", Hover: tc.hover}}
		p := InteractionProps{}
		c.applyMotionDefaults(&Node{Type: tc.target}, &p)
		if p.HoverEffect != tc.want {
			t.Errorf("%+v 得到 %q", tc, p.HoverEffect)
		}
	}
}
