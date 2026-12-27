package mailservice

import (
	"errors"
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/mailer"
	"strings"
	"testing"
)

func TestFormNoticeClassifiesUnknownWithoutRetry(t *testing.T) {
	for _, tc := range []struct {
		err   error
		state string
		retry bool
	}{
		{errors.New("EOF after DATA"), "unknown", false},
		{&mailer.Error{Kind: mailer.KindTemporary, Message: "timeout"}, "unknown", false},
		{&mailer.Error{Kind: mailer.KindTemporary, Code: "451"}, "failed", true},
		{&mailer.Error{Kind: mailer.KindPermanent, Code: "550"}, "failed", false},
		{&mailer.Error{Kind: mailer.KindConfiguration, Message: "connection reset"}, "unknown", false},
	} {
		out := formNoticeSendOutcome(tc.err)
		if out.State != tc.state || out.Retryable != tc.retry {
			t.Fatalf("%v: %+v", tc.err, out)
		}
	}
}
func TestFormNoticeUsesJetForSubjectAndText(t *testing.T) {
	in := &maildto.FormNoticeInput{SiteName: "Demo", PagePath: "/contact", Instance: "contact", Fields: map[string]string{"name": "Alice & Bob"}}
	subject, err := testRenderer.FormNotice("en-US", maildto.FormNoticeView{Input: in, Part: "subject"})
	if err != nil {
		t.Fatal(err)
	}
	text, err := testRenderer.FormNotice("en-US", maildto.FormNoticeView{Input: in, Part: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "Demo") || !strings.Contains(text, "Alice & Bob") || strings.Contains(text, "&amp;") || !strings.Contains(text, "/contact") {
		t.Fatalf("邮件未真实渲染原始业务值: subject=%q text=%q", subject, text)
	}
}
