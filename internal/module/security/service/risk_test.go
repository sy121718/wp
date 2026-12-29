package securityservice

import (
	"fmt"
	"strings"
	"testing"

	securitydto "go_wp/internal/module/security/dto"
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

func TestFeedbackTracksRecentEventsOnly(t *testing.T) {
	svc := NewService(nil, nil, adminStub(true), nil, risk.Observe, nil)
	event := RiskEvent{RequestID: strings.Repeat("a", 32), Reasons: "edge_bot"}
	svc.risk.record(event)
	if svc.risk.snapshot().Recent[0].ID != "" {
		t.Fatal("未开启反馈仍生成编号")
	}
	if err := svc.Feedback(t.Context(), 1, nil); web.ErrorStatus(err) != 403 {
		t.Fatal("停用后仍然允许反馈", err)
	}
	svc = NewService(nil, nil, adminStub(true), nil, risk.Observe, nil)
	svc.ConfigureRisk(false, false, true)
	svc.risk.record(event)
	svc.risk.record(event)
	state := svc.risk.snapshot()
	first := state.Recent[1]
	if len(first.ID) != 32 || first.ID == event.RequestID || first.ID == state.Recent[0].ID || first.Version != 1 {
		t.Fatal(first)
	}
	req := &securitydto.FeedbackReq{EventID: first.ID, Version: 1, Verdict: "false_positive"}
	svc.admins = adminStub(false)
	if err := svc.Feedback(t.Context(), 2, req); web.ErrorStatus(err) != 403 {
		t.Fatal("非超管仍然允许反馈", err)
	}
	svc.admins = adminStub(true)
	req.Verdict = "allow"
	if err := svc.Feedback(t.Context(), 1, req); web.ErrorStatus(err) != 422 {
		t.Fatal(err)
	}
	req.Verdict = "false_positive"
	// 并发编辑同一版本只能成功一次。
	result := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { result <- svc.Feedback(t.Context(), 1, req) }()
	}
	accepted := 0
	for i := 0; i < 2; i++ {
		if err := <-result; err == nil {
			accepted++
		} else if web.ErrorStatus(err) != 409 {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatal(accepted)
	}
	state = svc.risk.snapshot()
	if state.FalsePositives != 1 || state.Malicious != 0 || state.Recent[1].ReviewedAt.IsZero() || state.Recent[1].ReviewedBy != 1 || state.Recent[0].ReviewedBy != 0 {
		t.Fatal(state)
	}
	req.Version, req.Verdict = 2, "malicious"
	if err := svc.Feedback(t.Context(), 3, req); err != nil {
		t.Fatal(err)
	}
	state = svc.risk.snapshot()
	if state.FalsePositives != 0 || state.Malicious != 1 || state.Recent[1].ReviewedBy != 3 {
		t.Fatal(state)
	}
	req.Version, req.Verdict = 3, "clear"
	if err := svc.Feedback(t.Context(), 4, req); err != nil {
		t.Fatal(err)
	}
	if state = svc.risk.snapshot(); state.Malicious != 0 || state.FalsePositives != 0 || state.Recent[1].Verdict != "" || state.Recent[1].ReviewedBy != 4 {
		t.Fatal(state)
	}
	req.Version, req.Verdict = 4, "false_positive"
	if err := svc.Feedback(t.Context(), 4, req); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 63; i++ {
		svc.risk.record(event)
	}
	req.Version = 5
	if err := svc.Feedback(t.Context(), 4, req); web.ErrorStatus(err) != 409 {
		t.Fatal("已淘汰事件仍可编辑", err)
	}
	if state = svc.risk.snapshot(); state.Malicious != 0 || state.FalsePositives != 0 || state.Checked != 65 || state.Suggested != 0 || state.Denied != 0 {
		t.Fatal(state)
	}
}

func TestAdaptiveChallengeOnUnknownAdminLoginSource(t *testing.T) {
	for _, tc := range []struct {
		mode     risk.Mode
		action   risk.Action
		required bool
	}{
		{risk.Enforce, risk.AdminLogin, true}, {risk.LoginOnly, risk.AdminLogin, true}, {risk.Observe, risk.AdminLogin, false}, {risk.Enforce, risk.SiteLogin, false},
	} {
		svc := NewService(nil, nil, nil, nil, tc.mode, nil)
		svc.ConfigureRisk(true, true, false)
		ctx, finish := svc.Guard(t.Context(), waf.Result{}, risk.Signals{}, "")
		if err := risk.Check(ctx, tc.action, risk.Subject{}); err != nil {
			t.Fatal(err)
		}
		if tc.action == risk.AdminLogin && risk.ChallengeRequiredFor(ctx, tc.action) != tc.required {
			t.Fatal(tc)
		}
		finish(428)
		state := svc.risk.snapshot()
		if (state.ChallengeRequired == 1) != tc.required || state.Denied != 0 {
			t.Fatal(tc, state)
		}
		if tc.required && (len(state.Recent) != 1 || state.Recent[0].Reasons != "unknown_source") {
			t.Fatal(state)
		}
	}
}

func TestVisitorChallengeRequiresEligibleSiteAndEnabledAction(t *testing.T) {
	for _, tc := range []struct {
		action                              risk.Action
		mode                                risk.Mode
		login, register, eligible, required bool
	}{
		{risk.SiteLogin, risk.LoginOnly, true, false, true, true},
		{risk.SiteLogin, risk.LoginOnly, true, false, false, false},
		{risk.SiteLogin, risk.LoginOnly, false, true, true, false},
		{risk.Register, risk.Enforce, false, true, true, true},
		{risk.Register, risk.Enforce, false, true, false, false},
		{risk.Register, risk.LoginOnly, false, true, true, false},
		{risk.Register, risk.Enforce, true, false, true, false},
		{risk.AdminLogin, risk.Enforce, true, true, true, false},
	} {
		svc := NewService(nil, nil, nil, nil, tc.mode, nil)
		svc.ConfigureRisk(true, false, false)
		svc.ConfigureVisitorChallenge(tc.login, tc.register)
		ctx, finish := svc.Guard(t.Context(), waf.Result{}, risk.Signals{}, "")
		if err := risk.Check(ctx, tc.action, risk.Subject{VisitorChallenge: tc.eligible}); err != nil {
			t.Fatal(err)
		}
		if risk.ChallengeRequiredFor(ctx, tc.action) != tc.required {
			t.Fatal(tc)
		}
		finish(428)
		if state := svc.risk.snapshot(); (state.ChallengeRequired != 0) != tc.required || state.Denied != 0 {
			t.Fatal(tc, state)
		}
	}
}
