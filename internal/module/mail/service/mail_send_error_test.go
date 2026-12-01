package mailservice

import (
	"errors"
	"net/textproto"
	"testing"

	"go_wp/pkg/mailer"
)

// TestClassifySendErrorTable 覆盖 SMTP 4xx/5xx、用户不存在、内容拒绝与配置错误分类。
func TestClassifySendErrorTable(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantKind    mailer.Kind
		wantPerm    bool
		wantBounce  BounceClass
	}{
		{"4xx临时", &textproto.Error{Code: 421, Msg: "try again later"}, mailer.KindTemporary, false, BounceClassNone},
		{"5xx用户不存在硬退信", &textproto.Error{Code: 550, Msg: "5.1.1 User unknown"}, mailer.KindPermanent, true, BounceClassHard},
		{"5xx不存在硬退信", &textproto.Error{Code: 550, Msg: "No such user here"}, mailer.KindPermanent, true, BounceClassHard},
		{"5xx邮箱满软退信", &textproto.Error{Code: 552, Msg: "Mailbox full"}, mailer.KindPermanent, true, BounceClassSoftIgnore},
		{"5xx内容拒绝软退信", &textproto.Error{Code: 554, Msg: "content rejected by policy"}, mailer.KindPermanent, true, BounceClassSoftIgnore},
		{"5xx策略拒绝软退信", &textproto.Error{Code: 550, Msg: "5.7.1 policy rejected"}, mailer.KindPermanent, true, BounceClassSoftIgnore},
		{"未知5xx不写抑制", &textproto.Error{Code: 550, Msg: "something odd"}, mailer.KindPermanent, true, BounceClassNone},
		{"非SMTP配置错误", errors.New("dial tcp failed"), mailer.KindConfiguration, false, BounceClassNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := classifyDeliveredOutcome(tc.err)
			if out.Kind != string(tc.wantKind) {
				t.Fatalf("kind: want %s got %s (%s)", tc.wantKind, out.Kind, out.Message)
			}
			if out.Permanent != tc.wantPerm {
				t.Fatalf("permanent: want %v got %v", tc.wantPerm, out.Permanent)
			}
			if out.Bounce != tc.wantBounce {
				t.Fatalf("bounce: want %q got %q", tc.wantBounce, out.Bounce)
			}
			if out.Permanent && out.IsHardBounce() != (tc.wantBounce == BounceClassHard) {
				t.Fatalf("IsHardBounce 判定与 Bounce 不一致")
			}
		})
	}
}
