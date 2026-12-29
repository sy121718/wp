package core

import "testing"

func TestCSSReplaySharesDedupWithLaterRules(t *testing.T) {
	add := func(b *CSSBuckets) {
		d := []string{"color: red"}
		b.AddHoverNone(".touch", d)
		b.AddLocalHoverNone(".local-touch", d)
		b.AddContainer("(width > 480px)", ".auto", d)
		b.AddStyleQuery("root", "--mode", "dark", ".local", d)
		b.AddThemeQuery("root", "--mode", "dark", ".theme", d)
	}
	var source, replay CSSBuckets
	add(&source)
	for _, r := range source.RulesSince(CSSMark{}) {
		replay.AddRule(r)
	}
	add(&replay)
	if replay.LayeredCSS() != source.LayeredCSS() {
		t.Fatalf("命中后又重复登记样式\n%s", replay.LayeredCSS())
	}
}
