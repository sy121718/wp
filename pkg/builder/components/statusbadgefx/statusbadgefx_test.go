package statusbadgefx

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	if err := Widget.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"variant":"faceid","label":"人脸已验证","active":true}`)}, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if err := Widget.Validate(&core.Node{ID: "n2", Type: Type, Props: []byte(`{"variant":"unknown"}`)}, map[string]bool{}); err == nil {
		t.Fatal("非法变体应校验失败")
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Variant: "faceid", Active: true}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-primary, #2563eb)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Variant: "streak", Label: "每日连击", SubLabel: "连续 7 天"})
	if v.Variant != "streak" || v.SubLabel != "连续 7 天" {
		t.Fatalf("BuildView unexpected: %+v", v)
	}
}
