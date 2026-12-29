package risk

import (
	"context"
	"testing"
)

func TestChallengeRequiresExplicitAdminLoginCheck(t *testing.T) {
	ctx := WithChallenge(t.Context())
	if !ChallengeRequiredFor(t.Context(), AdminLogin) || !ChallengeRequiredFor(ctx, AdminLogin) {
		t.Fatal("未核验的请求不能豁免")
	}
	bad := WithCheck(ctx, func(Action, Subject) error { return context.Canceled })
	if Check(bad, AdminLogin, Subject{}) == nil || !ChallengeRequiredFor(ctx, AdminLogin) {
		t.Fatal("检查失败不能豁免")
	}
	guarded := WithCheck(ctx, func(Action, Subject) error { return nil })
	if err := Check(guarded, SiteLogin, Subject{}); err != nil || !ChallengeRequiredFor(ctx, AdminLogin) {
		t.Fatal("访客检查不可用于后台")
	}
	if err := Check(guarded, AdminLogin, Subject{}); err != nil || ChallengeRequiredFor(ctx, AdminLogin) {
		t.Fatal("未识别本次低风险判断")
	}
	RequireChallengeFor(ctx, AdminLogin)
	if !ChallengeRequiredFor(guarded, AdminLogin) {
		t.Fatal("派生上下文丢失挑战要求")
	}
}

func TestVisitorChallengeActionIsolation(t *testing.T) {
	ctx := WithChallenge(t.Context())
	guarded := WithCheck(ctx, func(Action, Subject) error { return nil })
	for _, a := range []Action{SiteLogin, Register, AdminLogin} {
		if !ChallengeRequiredFor(ctx, a) {
			t.Fatal("未检查的动作被放行", a)
		}
		if err := Check(guarded, a, Subject{}); err != nil || ChallengeRequiredFor(ctx, a) {
			t.Fatal(a)
		}
	}
	RequireChallengeFor(ctx, SiteLogin)
	if !ChallengeRequiredFor(ctx, SiteLogin) || ChallengeRequiredFor(ctx, Register) || ChallengeRequiredFor(ctx, AdminLogin) || !ChallengeRequiredFor(ctx, Checkout) {
		t.Fatal("动作串用")
	}
}
