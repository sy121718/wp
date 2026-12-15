package seo

import (
	"testing"
	"time"
)

func TestEntryForPathAtCarriesLastMod(t *testing.T) {
	at := time.Date(2026, 12, 15, 8, 30, 0, 0, time.UTC)
	entry := EntryForPathAt("https://e.com", "/blog/a", at)
	if entry.LastMod != "2026-12-15T08:30:00Z" {
		t.Fatalf("lastmod = %q，期望 RFC3339 UTC 时间", entry.LastMod)
	}
	if got := EntryForPathAt("https://e.com", "/blog/a", time.Time{}); got.LastMod != "" {
		t.Fatalf("零值时间不应输出 lastmod：%q", got.LastMod)
	}
}
