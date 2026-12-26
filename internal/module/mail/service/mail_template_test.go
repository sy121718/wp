package mailservice

import (
	"strings"
	"testing"

	mailmodel "go_wp/internal/module/mail/model"
)

func TestBodyOfPrefersCompiledWhenTreePresent(t *testing.T) {
	tpl := &mailmodel.MailTemplateEntity{
		BodyHTML:         "<p>CODE</p>",
		BodyText:         "CODE",
		BodyJSON:         mailmodel.JSONMap{"schema": float64(1)},
		BodyCompiledHTML: "<table>VISUAL</table>",
		BodyCompiledText: "VISUAL",
	}
	html, text := bodyOf(tpl)
	if html != "<table>VISUAL</table>" || text != "VISUAL" {
		t.Fatalf("body_json 在场时应取编译产物，实际 html=%q text=%q", html, text)
	}
}

func TestBodyOfFallsBackToCodeMode(t *testing.T) {
	tpl := &mailmodel.MailTemplateEntity{
		BodyHTML: "<p>CODE</p>",
		BodyText: "CODE",

		BodyCompiledHTML: "<table>STALE</table>",
		BodyCompiledText: "STALE",
	}
	html, text := bodyOf(tpl)
	if html != "<p>CODE</p>" || text != "CODE" {
		t.Fatalf("树不在时应回落到代码模式，实际 html=%q text=%q", html, text)
	}
}

func TestBodyOfNilTemplate(t *testing.T) {
	html, text := bodyOf(nil)
	if html != "" || text != "" {
		t.Fatalf("空模板应返回空串，实际 %q / %q", html, text)
	}
}

func TestRenderMessageEscapesOnlyHTML(t *testing.T) {
	const name = `<strong title="x">A&B</strong>`
	const body = `<a title="{{.name}}" href="{{.url}}">{{.name}}</a>`
	vars := map[string]any{"name": name, "url": "javascript:void(0)"}
	for _, lenient := range []bool{false, true} {
		var subj, h, txt string
		var err error
		if lenient {
			subj, h, txt, _, err = RenderTemplateLenient("{{.name}}", body, "{{.name}}", vars)
		} else {
			subj, h, txt, err = RenderTemplate("{{.name}}", body, "{{.name}}", vars)
		}
		if err != nil || subj != name || txt != name || strings.Contains(h, "<strong") || strings.Contains(h, "javascript:") || !strings.Contains(h, "&lt;strong") || !strings.Contains(h, "A&amp;B") {
			t.Fatalf("%v %q %q %q", err, subj, h, txt)
		}
	}
}

func TestCampaignSubjectPrecedence(t *testing.T) {
	s := NewService(nil, "test", testRenderer)
	name := "A&B"
	c := &mailmodel.MailCampaignEntity{Subject: "通知 {{.name}}"}
	tpl := &mailmodel.MailTemplateEntity{Subject: "基线", BodyHTML: "<p>{{.name}}</p>"}
	contact := &mailmodel.MailContactEntity{Name: &name}
	for _, tc := range []struct{ subject, variant, want string }{{"", "", "基线"}, {"通知 {{.name}}", "", "通知 A&B"}, {"通知", "胜者 {{.name}}", "胜者 A&B"}} {
		c.Subject = tc.subject
		c.ABEnabled = tc.variant != ""
		subj, body, _, _, err := s.campaignBodyFor(t.Context(), c, tpl, contact, nil, nil, campaignPhaseFull, &mailmodel.MailCampaignVariantEntity{Subject: tc.variant})
		if err != nil || subj != tc.want || body != "<p>A&amp;B</p>" {
			t.Fatal(subj, body, err)
		}
	}
}

func TestCampaignItemActions(t *testing.T) {
	for _, tc := range []struct {
		status            string
		plan, cancel, del bool
	}{
		{mailmodel.CampaignStatusDraft, true, false, true},
		{mailmodel.CampaignStatusFailed, false, false, true},
		{mailmodel.CampaignStatusScheduled, false, true, true},
		{mailmodel.CampaignStatusSending, false, false, false},
		{mailmodel.CampaignStatusSent, false, false, true},
	} {
		item := campaignItemOf(&mailmodel.MailCampaignEntity{Status: tc.status})
		if item.CanPlan != tc.plan || item.CanCancelSchedule != tc.cancel || item.CanDelete != tc.del {
			t.Fatalf("活动 %s 动作错误：%+v", tc.status, item)
		}
	}
}

func TestMailActionEligibility(t *testing.T) {
	reason := "退信过多"
	for _, protected := range []bool{true, false} {
		acct := accountItemOf(&mailmodel.MailAccountEntity{IsDefault: protected, Status: mailmodel.AccountStatusPaused, PauseReason: &reason})
		tpl := templateItemOf(&mailmodel.MailTemplateEntity{IsSystem: protected})
		if acct.CanSetDefault == protected || tpl.CanDelete == protected || !acct.CanResume {
			t.Fatalf("默认账号和系统模板保护错误 %v", protected)
		}
	}
	reason = " "
	if accountItemOf(&mailmodel.MailAccountEntity{Status: mailmodel.AccountStatusPaused, PauseReason: &reason}).CanResume {
		t.Fatal("无暂停原因不能显示恢复操作")
	}
}
