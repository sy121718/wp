package mailer

import (
	"context"
	"testing"
)

func TestMemorySenderCapturesMessages(t *testing.T) {
	sender := NewMemorySender()
	res, err := Send(context.Background(), sender, &Message{
		From:    Address{Email: "noreply@example.com"},
		To:      []Address{{Name: "Bob", Email: "bob@example.com"}},
		Subject: "欢迎",
		Text:    "Hello",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.Provider != "memory" || sender.Count() != 1 {
		t.Fatalf("结果异常: res=%+v count=%d", res, sender.Count())
	}
	last, ok := sender.Last()
	if !ok || last.Subject != "欢迎" || len(last.To) != 1 || last.To[0].Email != "bob@example.com" {
		t.Fatalf("捕获邮件内容不符: %+v", last)
	}
}
