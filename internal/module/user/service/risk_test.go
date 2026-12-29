package userservice

import (
	"errors"
	"net/http"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"go_wp/pkg/captcha"
	"go_wp/pkg/facing"

	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	"go_wp/pkg/risk"
)

func TestRiskSiteAuthBeforeLookupAndWrite(t *testing.T) {
	svc := NewService(nil, nil, "", nil)
	denied := errors.New("拒绝")
	owner := usercontract.SavedOwner{ProjectID: "p", SiteID: "s", GuestKey: "guest"}
	for _, want := range []risk.Action{risk.SiteLogin, risk.Register} {
		t.Run(string(want), func(t *testing.T) {
			ctx := risk.WithCheck(t.Context(), func(action risk.Action, sub risk.Subject) error {
				if action != want || sub != (risk.Subject{Project: "p", Site: "s", Session: "guest", Account: "alice@example.org"}) {
					t.Fatal("访客动作或主体错误")
				}
				return denied
			})
			if want == risk.SiteLogin {
				result, err := svc.Login(ctx, &userdto.LoginReq{Account: " alice@example.org ", Password: "password"}, SessionMeta{SavedGuest: owner})
				if result != nil || err != denied {
					t.Fatalf("登录未拒绝，得到 %v", err)
				}
				return
			}
			result, err := svc.Register(ctx, &userdto.RegisterReq{Username: "alice", Email: " alice@example.org ", Password: "password", ProjectID: "p", SiteID: "s", GuestKey: "guest"})
			if result != nil || err != denied {
				t.Fatalf("注册未拒绝，得到 %v", err)
			}
		})
	}
}

func TestVisitorProofCannotBeIgnoredOnLowerRiskRetry(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	const host = "shop.example.org"
	challenge, err := captcha.NewVisitorChallenge("test-public", "test-private", []string{host}, true, true, client)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, "", nil, WithVisitorChallenge(challenge))
	for _, action := range []risk.Action{risk.SiteLogin, risk.Register} {
		unseen := svc.checkVisitorAuth(t.Context(), action, risk.Subject{}, host, "", "")
		if status, _ := facing.StatusOf(unseen); status != http.StatusPreconditionRequired {
			t.Fatal("无检查结果时必须追加挑战", action, unseen)
		}
		ctx := risk.WithCheck(risk.WithChallenge(t.Context()), func(risk.Action, risk.Subject) error { return nil })
		// 未启用域名和空白前缀都由验证器本地拒绝，不发起外部请求。
		other := svc.checkVisitorAuth(ctx, action, risk.Subject{}, "other.example.org", "", "issued-elsewhere")
		if status, _ := facing.StatusOf(other); status != http.StatusForbidden {
			t.Fatal("未启用域名不接受跨站回执", action, other)
		}
		invalid := svc.checkVisitorAuth(ctx, action, risk.Subject{}, host, "", " invalid")
		if status, _ := facing.StatusOf(invalid); status != http.StatusForbidden {
			t.Fatal("低风险重试忽略无效回执", action, invalid)
		}
	}
}
