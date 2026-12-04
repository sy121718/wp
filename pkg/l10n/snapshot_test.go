package l10n

import (
	"testing"
	"time"
)

func TestSnapshotOnlyCarriesApprovedValues(t *testing.T) {
	now := time.Now().UTC()
	approved := "Hello"
	hash := "hash-a"
	draft := "Draft"
	rows := []Row{
		{EntityType: "page", EntityID: "p1", SlotPath: "n1.title", Lang: "en-US", FieldKind: "plain",
			ApprovedText: &approved, ApprovedSourceHash: &hash, UpdateTime: now},
		{EntityType: "page", EntityID: "p1", SlotPath: "n1.body", Lang: "en-US", FieldKind: "text",
			DraftText: &draft, UpdateTime: now},
	}
	snap := NewSnapshot(rows)
	if snap.Size() != 1 {
		t.Fatalf("只有已审侧的行进入快照，实际 %d 条", snap.Size())
	}
	if got := snap.Text("page", "p1", "n1.title", "en-US", "你好"); got != "Hello" {
		t.Fatalf("命中已审译文失败: %q", got)
	}
	if got := snap.Text("page", "p1", "n1.body", "en-US", "原文"); got != "原文" {
		t.Fatalf("草稿不得进入快照，应回退原文，实际 %q", got)
	}
}

func TestSnapshotDigestIsStableAndSensitive(t *testing.T) {
	a := "A"
	b := "B"
	hash := "h"
	row := func(text string) []Row {
		return []Row{{EntityType: "page", EntityID: "p1", SlotPath: "n", Lang: "en-US",
			FieldKind: "plain", ApprovedText: &text, ApprovedSourceHash: &hash}}
	}
	first := NewSnapshot(row(a)).Digest()
	second := NewSnapshot(row(a)).Digest()
	if first == "" || first != second {
		t.Fatalf("同内容快照摘要应稳定，实际 %q / %q", first, second)
	}
	changed := NewSnapshot(row(b)).Digest()
	if changed == first {
		t.Fatal("内容变化后摘要必须改变")
	}
}
