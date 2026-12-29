package adminservice

import (
	"errors"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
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
