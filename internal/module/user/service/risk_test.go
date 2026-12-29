package userservice

import (
	"errors"
	"testing"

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
