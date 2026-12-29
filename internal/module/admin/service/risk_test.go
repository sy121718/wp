package adminservice

import (
	"errors"
	"net/http"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/captcha"
	"go_wp/pkg/facing"
	"go_wp/pkg/risk"
)

func TestRiskAdminLoginBeforeCaptchaAndSession(t *testing.T) {
	denied := errors.New("拒绝")
	ctx := risk.WithCheck(t.Context(), func(action risk.Action, sub risk.Subject) error {
		if action != risk.AdminLogin || sub != (risk.Subject{Account: "alice"}) {
			t.Fatal("后台登录主体错误")
		}
		return denied
	})
	result, err := (&Service{}).AdminLogin(ctx, &admindto.AdminLoginReq{Username: " alice ", Password: "secret"}, "")
	if result != nil || err != denied {
		t.Fatalf("未在验证码和会话操作前返回风控拒绝，得到 %v", err)
	}
}

func TestAdaptiveStepUpPreservesCaptchaAndChecksSubmittedToken(t *testing.T) {
	svc := &Service{login: LoginProtection{Adaptive: true}}
	if err := svc.ValidateLoginProtection(t.Context()); err == nil {
		t.Fatal("未配置人机验证时启用动态挑战")
	}
	// 零值校验器必然返回 503，用于断言已提交的令牌始终经过服务端验证。
	svc.login.Human = &captcha.Turnstile{}
	for _, mode := range []string{"required", "missing", "low"} {
		ctx := t.Context()
		if mode != "missing" {
			ctx = risk.WithChallenge(ctx)
			ctx = risk.WithCheck(ctx, func(risk.Action, risk.Subject) error {
				if mode == "required" {
					risk.RequireChallengeFor(ctx, risk.AdminLogin)
				}
				return nil
			})
		}
		id, answer, err := captcha.Get().IssueDigits(ctx)
		if err != nil {
			t.Fatal(err)
		}
		req := &admindto.AdminLoginReq{Username: "alice", CaptchaID: id, Captcha: answer}
		if mode != "low" {
			res, err := svc.AdminLogin(ctx, req, "")
			if status, _ := facing.StatusOf(err); res != nil || status != http.StatusPreconditionRequired {
				t.Fatalf("%s 缺少令牌应返回 428，得到 %v", mode, err)
			}
		}
		req.ChallengeToken = "submitted"
		res, err := svc.AdminLogin(ctx, req, "")
		if status, _ := facing.StatusOf(err); res != nil || status != http.StatusServiceUnavailable {
			t.Fatalf("%s 应保留图形题并对已提交令牌执行校验，得到 %v", mode, err)
		}
	}
}
