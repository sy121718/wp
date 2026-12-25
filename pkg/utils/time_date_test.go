package utils

import (
	"testing"
	"time"
)

func TestParseDateOnlyUTC(t *testing.T) {
	got, err := ParseDateOnlyUTC(" 2026-04-05 ")
	if err != nil {
		t.Fatalf("ParseDateOnlyUTC 失败: %v", err)
	}
	want := time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("got %v (%v), want %v (UTC)", got, got.Location(), want)
	}
	for _, bad := range []string{"", "2026-13-01", "2026-02-30", "2026/04/05", "bad"} {
		if _, err := ParseDateOnlyUTC(bad); err == nil {
			t.Errorf("ParseDateOnlyUTC(%q) 应返回错误", bad)
		}
	}
}

func TestParseDateRangeUTC(t *testing.T) {
	start, end, err := ParseDateRangeUTC("2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatalf("ParseDateRangeUTC 失败: %v", err)
	}
	if start.Location() != time.UTC || end.Location() != time.UTC {
		t.Fatalf("返回值必须为 UTC，实际 %v / %v", start.Location(), end.Location())
	}
	if !start.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) ||
		!end.Equal(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("got (%v, %v)", start, end)
	}
	if _, _, err := ParseDateRangeUTC("bad", "2026-01-31"); err == nil {
		t.Fatal("非法起始日期应返回错误")
	}
	if _, _, err := ParseDateRangeUTC("2026-01-01", "bad"); err == nil {
		t.Fatal("非法结束日期应返回错误")
	}
}
