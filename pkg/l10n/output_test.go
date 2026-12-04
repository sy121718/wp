package l10n

import (
	"strings"
	"testing"
)

func aiSpec(kind FieldKind, maxRunes int) FieldSpec {
	return FieldSpec{Kind: kind, MaxRunes: maxRunes}
}

func TestNormalizeAITextStripsWrappingQuotes(t *testing.T) {
	out, err := NormalizeAIText(aiSpec(KindText, 40), "「带引号的句子」")
	if err != nil {
		t.Fatalf("归一失败: %v", err)
	}
	if out != "带引号的句子" {
		t.Fatalf("包裹引号应被剥离，实际 %q", out)
	}
}

func TestNormalizeAITextSanitizesHTML(t *testing.T) {
	raw := "<p onclick=\"x()\">Hi<script>alert(1)</script><iframe src=\"//evil\"></iframe>" +
		"<a href=\"javascript:alert(1)\">bad</a><a href=\"https://ok.test\">ok</a></p>"
	out, err := NormalizeAIText(aiSpec(KindHTML, 500), raw)
	if err != nil {
		t.Fatalf("归一失败: %v", err)
	}
	for _, banned := range []string{"script", "iframe", "javascript:", "onclick"} {
		if strings.Contains(out, banned) {
			t.Fatalf("净化后仍含 %q: %q", banned, out)
		}
	}
	if !strings.Contains(out, "https://ok.test") {
		t.Fatalf("安全链接应保留，实际 %q", out)
	}
}

func TestNormalizeAITextRejectsInvalidOutput(t *testing.T) {
	cases := []struct {
		name string
		spec FieldSpec
		raw  string
	}{
		{"媒体不可译", aiSpec(KindMedia, 0), "x.png"},
		{"超长", aiSpec(KindPlain, 5), "明显超过五个字"},
		{"slug 非法", aiSpec(KindSlug, 40), "Bad Slug!"},
		{"空输出", aiSpec(KindPlain, 40), "   "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NormalizeAIText(c.spec, c.raw); err == nil {
				t.Fatal("应拒绝非法输出")
			}
		})
	}
}
