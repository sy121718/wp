package mailservice

import (
	"strings"
	"testing"

	"go_wp/pkg/mailer"
)

func TestRenderTestMailFallbackParts(t *testing.T) {
	var message mailer.Message
	if err := renderTestMail(testRenderer, &message, ""); err != nil {
		t.Fatal(err)
	}
	if message.Subject != "go_wp 邮件配置测试" {
		t.Fatalf("主题未保留纯文本或多出换行：%q", message.Subject)
	}
	if !strings.HasPrefix(message.Text, "邮件配置连通性测试\n\n") || !strings.HasSuffix(message.Text, "触发。") {
		t.Fatalf("纯文本正文格式错误：%q", message.Text)
	}
	if !strings.HasPrefix(message.HTML, `<div style=`) || !strings.HasSuffix(message.HTML, `</div>`) {
		t.Fatalf("HTML 正文没有保留原始标记：%q", message.HTML)
	}
}
