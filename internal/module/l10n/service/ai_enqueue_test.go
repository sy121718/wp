package l10nservice

import (
	"testing"

	"go_wp/pkg/l10n"
)

func TestAIDraftEligibility(t *testing.T) {
	text, old, current := "译文", "old", "current"
	manual, ai := l10n.EngineManual, l10n.EngineAI
	for _, tc := range []struct {
		name string
		row  l10n.Row
		want bool
	}{
		{"人工过期", l10n.Row{DraftText: &text, DraftEngine: &manual, DraftSourceHash: &old}, false},
		{"来源未知", l10n.Row{DraftText: &text, DraftSourceHash: &old}, false},
		{"当前 AI 草稿", l10n.Row{DraftText: &text, DraftEngine: &ai, DraftSourceHash: &current}, false},
		{"失配 AI 草稿", l10n.Row{DraftText: &text, DraftEngine: &ai, DraftSourceHash: &old}, true},
		{"已审且同步", l10n.Row{ApprovedText: &text, ApprovedSourceHash: &current}, false},
		{"已审但过期", l10n.Row{ApprovedText: &text, ApprovedSourceHash: &old}, true},
		{"已审过期但有人工草稿", l10n.Row{ApprovedText: &text, ApprovedSourceHash: &old, DraftText: &text, DraftEngine: &manual}, false},
	} {
		if needsAIDraft(tc.row, true, current) != tc.want {
			t.Errorf("%s 草稿资格错误", tc.name)
		}
	}
}
