package feature

import (
	"go_wp/pkg/pagination"
	"context"
	"io"
	"mime/quotedprintable"
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
)

// TestAutomationNodeEmailRealSend 让 NodeTypeEmail 节点经真实 SMTP（本地假服务）发出邮件，
// 断言：邮件确实被 SMTP 收下、正文来自模板、mail_logs 记 contact_id 且落 sent。
func TestAutomationNodeEmailRealSend(t *testing.T) {
	f := newAccountFixture(t)
	if f == nil {
		return
	}
	srv := startFakeSMTP(t)
	ctx := context.Background()

	// 自动化按营销口径投递到本地假 SMTP。
	t.Setenv("WP_SITE_BASE_URL", "https://example.org")
	if _, err := f.svc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "自动化营销账号", Purpose: mailmodel.AccountPurposeMarketing,
		FromEmail: "auto@example.com", Host: "127.0.0.1", Port: srv.Port(),
		Encryption: "none", Password: "",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpsertTemplate(ctx, &maildto.SaveTemplateReq{
		TemplateKey: "auto_real", Subject: "自动化通知 {{.name}}", BodyHTML: "<p>你好 {{.name}}</p>",
	}); err != nil {
		t.Fatal(err)
	}
	contact := &mailmodel.MailContactEntity{
		Email: "real@example.com", Name: strPtrFeature("张三"),
		Source: mailmodel.ContactSourceImport, Status: mailmodel.ContactStatusSubscribed,
	}
	if err := f.m.CreateContact(ctx, contact); err != nil {
		t.Fatal(err)
	}

	id := seedAutomation(t, f, "真发信流程", "n1", []map[string]any{
		newNode("n1", "trigger", nil, "n2"),
		newNode("n2", "email", map[string]any{"template_key": "auto_real"}, "n3"),
		newNode("n3", "end", nil, ""),
	}, mailmodel.TriggerManual)
	if _, err := f.svc.StartRun(ctx, id, contact.ID, mailmodel.TriggerManual); err != nil {
		t.Fatal(err)
	}
	run, _ := f.m.ActiveRun(ctx, id, contact.ID)
	if err := f.svc.RunAutomation(ctx, run.ID); err != nil {
		t.Fatalf("推进失败: %v", err)
	}

	raw := srv.LastMessage()
	if raw == "" {
		t.Fatal("自动化发信没有到达 SMTP 服务器")
	}
	// 正文是 quoted-printable 编码，解码后再断言模板渲染结果。
	decoded := decodeQuotedPrintableBody(t, raw)
	if !strings.Contains(raw, "List-Unsubscribe-Post: List-Unsubscribe=One-Click") || !strings.Contains(decoded, "/_t/u/") {
		t.Fatal("缺少营销退订入口", raw)
	}
	if !strings.Contains(decoded, "你好 张三") {
		t.Fatalf("邮件正文应来自模板渲染，实际：\n%s", decoded)
	}
	if rcpts := srv.Recipients(); len(rcpts) == 0 || rcpts[len(rcpts)-1] != "real@example.com" {
		t.Fatalf("收件人不符: %v", rcpts)
	}

	found := false
	for _, status := range []string{mailmodel.LogStatusSent, mailmodel.LogStatusDelivered} {
		logs, _, _ := f.m.ListLogs(ctx, "real@example.com", status, pagination.ByPage(1, 5))
		for _, l := range logs {
			if l.ContactID != nil && *l.ContactID == contact.ID {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("自动化发信应落 mail_logs.sent 并带 contact_id")
	}
}

func strPtrFeature(s string) *string { return &s }

// decodeQuotedPrintableBody 解出 fake SMTP 收到的邮件正文字节（Content-Transfer-Encoding=quoted-printable）。
func decodeQuotedPrintableBody(t *testing.T, raw string) string {
	t.Helper()
	idx := strings.Index(raw, "\r\n\r\n")
	if idx < 0 {
		return raw
	}
	decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(raw[idx+4:])))
	if err != nil {
		return raw
	}
	return string(decoded)
}
