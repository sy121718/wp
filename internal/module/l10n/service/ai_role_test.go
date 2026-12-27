package l10nservice

import (
	"strings"
	"testing"

	"go_wp/pkg/l10n"
)

func TestRolePreviewAllowsOnlySavedTextWithinLimit(t *testing.T) {
	for _, kind := range []l10n.FieldKind{l10n.KindPlain, l10n.KindHTML, l10n.KindText} {
		if !previewableSlot(l10n.SourceSlot{Path: "title", Text: strings.Repeat("字", roleSourceLimit), Kind: kind}) {
			t.Fatalf("拒绝边界内的 %s 内容", kind)
		}
	}
	for _, slot := range []l10n.SourceSlot{
		{Path: "title", Text: strings.Repeat("文", roleSourceLimit+1), Kind: l10n.KindText},
		{Path: "body", Text: " ", Kind: l10n.KindHTML},
		{Path: "title", Text: "型号", Kind: l10n.KindPlain, Spec: l10n.FieldSpec{Skip: true}},
		{Path: "photo", Text: "cover.jpg", Kind: l10n.KindMedia},
		{Path: "slug", Text: "about-us", Kind: l10n.KindSlug},
		{Path: "url", Text: "/news", Kind: l10n.KindURL},
	} {
		if previewableSlot(slot) {
			t.Fatalf("应在模型调用前拦截字段 %s", slot.Path)
		}
	}
}
