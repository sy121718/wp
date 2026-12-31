package orderservice

import (
	"testing"
	"time"

	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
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

func TestCouponWindowInclusiveBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	earlier, later := now.Add(-time.Microsecond), now.Add(time.Microsecond)
	for _, tc := range []struct {
		start, end    *time.Time
		state, reason string
	}{
		{&now, &later, orderenums.CouponStateEnabled, ""},
		{&earlier, &now, orderenums.CouponStateEnabled, ""},
		{&later, nil, orderenums.CouponStateNotStarted, orderenums.ErrCouponNotStarted},
		{nil, &earlier, orderenums.CouponStateExpired, orderenums.ErrCouponExpired},
	} {
		cp := &ordermodel.CouponEntity{Status: ordermodel.CouponStatusEnabled, StartsAt: tc.start, EndsAt: tc.end}
		if state := couponState(cp, now); state != tc.state {
			t.Errorf("状态 %q 应为 %q", state, tc.state)
		}
		if reason := couponRuleCheckWithRate(cp, 100, now, nil); reason != tc.reason {
			t.Errorf("核销原因 %q 应为 %q", reason, tc.reason)
		}
	}
}
