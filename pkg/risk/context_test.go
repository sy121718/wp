package risk

import (
	"context"
	"testing"
)

func TestChallengeRequiresExplicitAdminLoginCheck(t *testing.T) {
	ctx := WithChallenge(t.Context())
	if !ChallengeRequired(t.Context()) || !ChallengeRequired(ctx) {
		t.Fatal("未核验的请求不能豁免")
	}
	bad := WithCheck(ctx, func(Action, Subject) error { return context.Canceled })
	if Check(bad, AdminLogin, Subject{}) == nil || !ChallengeRequired(ctx) {
		t.Fatal("检查失败不能豁免")
	}
	guarded := WithCheck(ctx, func(Action, Subject) error { return nil })
	if err := Check(guarded, SiteLogin, Subject{}); err != nil || !ChallengeRequired(ctx) {
		t.Fatal("访客检查不可用于后台")
	}
	if err := Check(guarded, AdminLogin, Subject{}); err != nil || ChallengeRequired(ctx) {
		t.Fatal("未识别本次低风险判断")
	}
	RequireChallenge(ctx)
	if !ChallengeRequired(guarded) {
		t.Fatal("派生上下文丢失挑战要求")
	}
}
