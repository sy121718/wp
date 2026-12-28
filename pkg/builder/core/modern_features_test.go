package core

import (
	"strings"
	"testing"
)

func TestColSpanExtendedAndRotate(t *testing.T) {
	for _, span := range []string{"5", "7", "9", "10"} {
		a := &AdvancedProps{
			ColSpan: ResponsiveString{Desktop: span},
			Rotate:  "-1.5deg",
		}
		if err := ValidateAdvanced(a, "bento-1", map[string]bool{}); err != nil {
			t.Fatalf("colSpan %s and rotate should be valid: %v", span, err)
		}
		b := NewCSSBuckets()
		CompileAdvanced("bento-1", a, b)
		css := b.LayeredCSS()
		if !strings.Contains(css, "grid-column: span "+span) {
			t.Fatalf("expected grid-column: span %s, got:\n%s", span, css)
		}
		if !strings.Contains(css, "rotate: -1.5deg") {
			t.Fatalf("expected rotate: -1.5deg, got:\n%s", css)
		}
	}

	// 非法角度与越界必须拒绝
	for _, bad := range []string{"10px", "999deg", "2turn", "rotate(10deg)"} {
		a := &AdvancedProps{Rotate: bad}
		if err := ValidateAdvanced(a, "bad-rot", map[string]bool{}); err == nil {
			t.Fatalf("expected rotate %q to fail validation", bad)
		}
	}

	// 零值不输出 rotate 声明
	bEmpty := NewCSSBuckets()
	CompileAdvanced("empty-1", &AdvancedProps{}, bEmpty)
	if strings.Contains(bEmpty.LayeredCSS(), "rotate:") {
		t.Fatalf("empty rotate should emit nothing, got:\n%s", bEmpty.LayeredCSS())
	}
}

func TestBrutalSurfaceHardShadowAndHoverEffects(t *testing.T) {
	a := &AdvancedProps{
		Surface: SurfaceBrutal,
		Shadow:  "hard",
		Interaction: InteractionProps{
			HoverEffect: "hard-lift",
			HoverTint:   "#14b5c7",
		},
	}
	if err := ValidateAdvanced(a, "card-1", map[string]bool{}); err != nil {
		t.Fatalf("brutal card should be valid: %v", err)
	}
	b := NewCSSBuckets()
	CompileAdvanced("card-1", a, b)
	css := b.LayeredCSS()
	for _, want := range []string{
		"5px 6px 0 var(--sky-c-text, #1a1333)",
		":where(.sky-c-card-1)",
		"9px 11px 0 #14b5c7",
		"transform: translate(-3px, -3px)",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("expected CSS to contain %q, got:\n%s", want, css)
		}
	}

	// straighten 应同时过渡 rotate 属性并在 hover 回正
	aStr := &AdvancedProps{
		Rotate:      "-2deg",
		Interaction: InteractionProps{HoverEffect: "straighten"},
	}
	if err := ValidateAdvanced(aStr, "pol-1", map[string]bool{}); err != nil {
		t.Fatalf("straighten should be valid: %v", err)
	}
	bStr := NewCSSBuckets()
	CompileAdvanced("pol-1", aStr, bStr)
	cssStr := bStr.LayeredCSS()
	if !strings.Contains(cssStr, "rotate: 0deg") || !strings.Contains(cssStr, ", rotate var(") {
		t.Fatalf("expected straighten hover and rotate transition, got:\n%s", cssStr)
	}
}

func TestWorkflowCopyAndToastActions(t *testing.T) {
	w := &Workflow{
		Rules: []WorkflowRule{
			{
				Trigger: Trigger{Type: WorkflowTriggerClick},
				Actions: []Action{
					{Type: WorkflowActionCopy, Value: "#FF5C8A"},
					{Type: WorkflowActionToast, Value: "已复制色号 #FF5C8A"},
				},
			},
		},
	}
	if err := ValidateWorkflow(w, "swatch-1"); err != nil {
		t.Fatalf("copy/toast workflow should be valid: %v", err)
	}
	script, err := WorkflowScriptHTML("swatch-1", w, false)
	if err != nil {
		t.Fatalf("WorkflowScriptHTML failed: %v", err)
	}
	if !strings.Contains(script, `"copy"`) || !strings.Contains(script, `"toast"`) {
		t.Fatalf("expected serialized copy and toast actions, got: %s", script)
	}

	// 禁止传 target 与空值
	badTarget := &Workflow{
		Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerClick},
			Actions: []Action{{Type: WorkflowActionCopy, Target: "other", Value: "abc"}},
		}},
	}
	if err := ValidateWorkflow(badTarget, "swatch-2"); err == nil {
		t.Fatalf("expected copy with target to fail")
	}
	badEmpty := &Workflow{
		Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerClick},
			Actions: []Action{{Type: WorkflowActionToast, Value: "   "}},
		}},
	}
	if err := ValidateWorkflow(badEmpty, "swatch-3"); err == nil {
		t.Fatalf("expected toast with empty value to fail")
	}
}
