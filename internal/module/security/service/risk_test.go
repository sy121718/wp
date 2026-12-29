package securityservice

import (
	"fmt"
	"strings"
	"testing"

	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
)

func TestRiskDecisionLayers(t *testing.T) {
	for _, tc := range []struct {
		mode              risk.Mode
		action            risk.Action
		suggested, denied bool
	}{
		{risk.Off, risk.SiteLogin, false, false}, {risk.Observe, risk.SiteLogin, true, false}, {risk.LoginOnly, risk.SiteLogin, true, true},
		{risk.LoginOnly, risk.Checkout, true, false}, {risk.Enforce, risk.Checkout, true, true},
	} {
		t.Run(string(tc.mode)+string(tc.action), func(t *testing.T) {
			svc := NewService(nil, nil, nil, nil, tc.mode, nil)
			// 同一自然分钟最多需要 12 次，跨分运行也必须在 24 次内看到判定。
			for i := 0; i < 24; i++ {
				ctx, done := svc.Guard(t.Context(), waf.Result{Metadata: waf.Metadata{ClientIP: "192.0.2.1"}}, risk.Signals{Provider: "cloudflare", BotScore: 1, UserAgent: "private-browser", Fingerprint: "private-edge"}, "trace")
				err := risk.Check(ctx, tc.action, risk.Subject{Account: "private-account", Session: "private-cookie"})
				status := 401
				if err != nil {
					status = web.ErrorStatus(err)
					if status != 429 || !tc.denied {
						t.Fatal(err)
					}
				}
				done(status)
			}
			state := svc.risk.snapshot()
			if (state.Suggested > 0) != tc.suggested || (state.Denied > 0) != tc.denied || strings.Contains(fmt.Sprint(state), "private-") {
				t.Fatal(state)
			}
			if tc.mode == risk.Off && state.Checked != 0 {
				t.Fatal("关闭后仍计数")
			}
		})
	}
}

func TestRiskCRSSignalAndRetention(t *testing.T) {
	svc := NewService(nil, nil, nil, nil, risk.Enforce, nil)
	for i := 0; i < 80; i++ {
		result := waf.Result{Metadata: waf.Metadata{ClientIP: "192.0.2.2", RequestID: fmt.Sprint(i)}, Matches: []waf.Match{{ID: 942100, Severity: 2}}}
		ctx, done := svc.Guard(t.Context(), result, risk.Signals{}, "")
		if err := risk.Check(ctx, risk.Checkout, risk.Subject{Site: fmt.Sprint(i)}); err != nil {
			t.Fatal("单一 CRS 命中不得阻断", err)
		}
		done(200)
	}
	state := svc.risk.snapshot()
	if state.Checked != 80 || len(state.Recent) != 64 || state.Recent[0].RequestID != "79" || state.Recent[63].RequestID != "16" || state.Recent[0].Reasons != "crs" {
		t.Fatal(state)
	}
	for _, m := range []waf.Match{{ID: 949110, Severity: 2}, {ID: 942100, Severity: 5}} {
		ctx, done := svc.Guard(t.Context(), waf.Result{Metadata: waf.Metadata{ClientIP: "192.0.2.3"}, Matches: []waf.Match{m}}, risk.Signals{}, "")
		if err := risk.Check(ctx, risk.Checkout, risk.Subject{}); err != nil {
			t.Fatal(err)
		}
		done(200)
	}
	if svc.risk.snapshot().Recent[0].RequestID != "79" {
		t.Fatal("汇总或低危规则被计为攻击证据")
	}
}
