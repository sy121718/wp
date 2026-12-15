package orderservice

import (
	"testing"
	"time"
)

func TestParseCouponTimeFormats(t *testing.T) {
	if _, err := parseCouponTime("2026-12-15 08:30:00"); err != nil {
		t.Fatalf("datetime layout should be accepted: %v", err)
	}
	if _, err := parseCouponTime("2026-12-15 08:30"); err != nil {
		t.Fatalf("short datetime layout should be accepted: %v", err)
	}
	if _, err := parseCouponTime("2026-12-15"); err != nil {
		t.Fatalf("date layout should be accepted: %v", err)
	}
	if got, err := parseCouponTime(""); err != nil || got != nil {
		t.Fatalf("empty time got (%v, %v), want (nil, nil)", got, err)
	}
	// 带时区的 RFC3339 与无效串仍应被优惠券表单口径拒绝。
	if _, err := parseCouponTime("2026-12-15T08:30:00Z"); err == nil {
		t.Fatal("RFC3339 with timezone should be rejected by parseCouponTime")
	}
	if _, err := parseCouponTime("not-a-time"); err == nil {
		t.Fatal("invalid time string should fail")
	}

	parsed, err := parseCouponTime("2026-12-15 08:30:00")
	if err != nil || parsed == nil {
		t.Fatalf("parse datetime failed: %v", err)
	}
	wantUTC := time.Date(2026, 12, 15, 8, 30, 0, 0, time.UTC)
	if !parsed.Equal(wantUTC) {
		t.Fatalf("parsed = %v, want %v", parsed, wantUTC)
	}
}
