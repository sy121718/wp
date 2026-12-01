package mailservice

import (
	"testing"
	"time"
)

// TestCheckRiskTable 覆盖退信率熔断、日限、同域间隔与去重的边界。
func TestCheckRiskTable(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	base := RiskPolicy{BounceBreakPct: 5, BounceMinSample: 50, DailyLimit: 100, DomainGap: 0}
	cases := []struct {
		name      string
		in        RiskInput
		wantAllow bool
		wantRsn   string
	}{
		{"样本不足不熔断", RiskInput{Sent24h: 49, Bounced24h: 49, Now: now, Policy: base}, true, ""},
		{"刚好样本量且退信率不超阈值", RiskInput{Sent24h: 50, Bounced24h: 2, Now: now, Policy: base}, true, ""},
		{"刚好达到阈值熔断", RiskInput{Sent24h: 50, Bounced24h: 3, Now: now, Policy: base}, false, RiskReasonBounceBreak},
		{"退信率超阈值熔断", RiskInput{Sent24h: 100, Bounced24h: 9, Now: now, Policy: base}, false, RiskReasonBounceBreak},
		{"未配置熔断不拦", RiskInput{Sent24h: 1000, Bounced24h: 900, Now: now, Policy: RiskPolicy{}}, true, ""},
		{"日限未到", RiskInput{SentToday: 99, Now: now, Policy: base}, true, ""},
		{"日限刚好到", RiskInput{SentToday: 100, Now: now, Policy: base}, false, RiskReasonDailyLimit},
		{"日限超", RiskInput{SentToday: 101, Now: now, Policy: base}, false, RiskReasonDailyLimit},
		{"未配置日限不拦", RiskInput{SentToday: 100000, Now: now, Policy: RiskPolicy{BounceBreakPct: 0, DailyLimit: 0}}, true, ""},
		{"同域间隔未启用", RiskInput{LastSentToDomain: now.Add(-time.Second), Now: now,
			Policy: RiskPolicy{DomainGap: 0}}, true, ""},
		{"同域间隔内拒绝", RiskInput{LastSentToDomain: now.Add(-30 * time.Second), Now: now,
			Policy: RiskPolicy{DomainGap: time.Minute}}, false, RiskReasonDomainGap},
		{"同域间隔刚好满足", RiskInput{LastSentToDomain: now.Add(-time.Minute), Now: now,
			Policy: RiskPolicy{DomainGap: time.Minute}}, true, ""},
		{"从未发过该域", RiskInput{Now: now, Policy: RiskPolicy{DomainGap: time.Hour}}, true, ""},
		{"窗口内重复拒绝", RiskInput{Duplicate: true, Now: now, Policy: RiskPolicy{}}, false, RiskReasonDuplicate},
		{"熔断优先于重复", RiskInput{Sent24h: 100, Bounced24h: 20, Duplicate: true, Now: now, Policy: base},
			false, RiskReasonBounceBreak},
		{"零值策略放行", RiskInput{Now: now}, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckRisk(tc.in)
			if got.Allow != tc.wantAllow {
				t.Fatalf("allow: want %v got %v（reason=%s）", tc.wantAllow, got.Allow, got.Reason)
			}
			if got.Reason != tc.wantRsn {
				t.Fatalf("reason: want %q got %q", tc.wantRsn, got.Reason)
			}
		})
	}
}

func TestNormalizeSubject(t *testing.T) {
	cases := map[string]string{
		"Re: Hello":       "hello",
		"RE: RE:   Hello": "hello",
		"fwd: Promo  X":   "promo x",
		"FW: re: Promo":   "promo",
		"  Welcome  ":     "welcome",
	}
	for in, want := range cases {
		if got := NormalizeSubject(in); got != want {
			t.Fatalf("NormalizeSubject(%q) = %q，want %q", in, got, want)
		}
	}
}

func TestEmailDomain(t *testing.T) {
	cases := map[string]string{
		"a@Example.COM": "example.com",
		"noat":          "",
		"a@":            "",
		"x@y.z":         "y.z",
	}
	for in, want := range cases {
		if got := EmailDomain(in); got != want {
			t.Fatalf("EmailDomain(%q) = %q，want %q", in, got, want)
		}
	}
}
