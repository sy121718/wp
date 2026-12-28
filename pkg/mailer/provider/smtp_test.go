package provider

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestClassifySMTPSemantics(t *testing.T) {

	cases := []struct {
		code int
		want Kind
	}{
		{550, KindPermanent},
		{553, KindPermanent},
		{421, KindTemporary},
		{450, KindTemporary},
	}
	for _, tc := range cases {
		err := &textproto.Error{Code: tc.code, Msg: "x"}
		got := AsError("smtp", err)
		if got.Kind != tc.want {
			t.Fatalf("SMTP %d 应归类为 %s，实际 %s", tc.code, tc.want, got.Kind)
		}
	}

	got := AsError("smtp", errors.New("dial tcp: connection refused"))
	if got.Kind != KindConfiguration {
		t.Fatalf("连接类错误应归类为 configuration，实际 %s", got.Kind)
	}

	orig := &Error{Kind: KindPermanent, Message: "已分类"}
	if again := AsError("smtp", orig); again != orig {
		t.Fatalf("已分类的错误不该被重新包装")
	}
}

func TestPermanentErrorIsNotRetried(t *testing.T) {
	perm := AsError("smtp", &textproto.Error{Code: 550, Msg: "no such user"})
	if !perm.IsPermanent() {
		t.Fatalf("550 应判为不可重试")
	}
	temp := AsError("smtp", &textproto.Error{Code: 421, Msg: "try later"})
	if temp.IsPermanent() {
		t.Fatalf("421 不该判为不可重试（否则永远不会重投）")
	}
}

func TestMessageRecipientsIncludesAllGroups(t *testing.T) {
	m := &Message{
		To:  []Address{{Email: "a@example.com"}},
		Cc:  []Address{{Email: "b@example.com"}},
		Bcc: []Address{{Email: "c@example.com"}, {Email: "  "}},
	}
	got := m.Recipients()
	if len(got) != 3 {
		t.Fatalf("应收拢 3 个有效收件人（空白地址要跳过），实际 %v", got)
	}
}

func TestAddressString(t *testing.T) {
	if s := (Address{Name: "客服", Email: "a@b.com"}).String(); s != "客服 <a@b.com>" {
		t.Fatalf("带名字的格式不对: %q", s)
	}
	if s := (Address{Email: "a@b.com"}).String(); s != "a@b.com" {
		t.Fatalf("无名字时不该带尖括号: %q", s)
	}
}

func TestBuildMIMEPicksStructure(t *testing.T) {
	from := Address{Email: "from@example.com"}

	body, err := buildMIME(&Message{To: []Address{{Email: "to@example.com"}}, Subject: "hi", HTML: "<p>h</p>", Text: "h"}, from)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "multipart/alternative") {
		t.Fatalf("HTML+文本应产生 alternative 结构:\n%s", body)
	}

	body, err = buildMIME(&Message{
		To: []Address{{Email: "to@example.com"}}, Subject: "hi", HTML: "<p>h</p>",
		Attachments: []Attachment{{Filename: "a.txt", ContentType: "text/plain", Data: []byte("x")}},
	}, from)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.Contains(s, "multipart/mixed") || !strings.Contains(s, "attachment; filename=\"a.txt\"") {
		t.Fatalf("有附件应产生 mixed 结构并带 Content-Disposition:\n%s", s)
	}

	body, err = buildMIME(&Message{To: []Address{{Email: "to@example.com"}}, Subject: "hi", Text: "plain"}, from)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "Content-Type: text/plain") {
		t.Fatalf("纯文本邮件应直接是 text/plain:\n%s", body)
	}
}

func TestBuildMIMEEncodesNonASCIISubject(t *testing.T) {
	body, err := buildMIME(&Message{
		To: []Address{{Email: "to@example.com"}}, Subject: "验证码", Text: "x",
	}, Address{Email: "from@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)

	if !strings.Contains(s, "=?UTF-8?B?") {
		t.Fatalf("中文主题应做 RFC2047 编码:\n%s", s)
	}
	want := base64.StdEncoding.EncodeToString([]byte("验证码"))
	if !strings.Contains(s, want) {
		t.Fatalf("编码后的主题内容不对，期望含 %s", want)
	}
}

func TestNewSMTPSenderValidatesConfig(t *testing.T) {
	bad := []SMTPConfig{
		{Host: "", Port: 587, From: Address{Email: "a@b.com"}},
		{Host: "smtp.example.com", Port: 0, From: Address{Email: "a@b.com"}},
		{Host: "smtp.example.com", Port: 587, From: Address{}},
		{Host: "smtp.example.com", Port: 587, From: Address{Email: "a@b.com"}, Encryption: "pgp"},
	}
	for i, cfg := range bad {
		if _, err := NewSMTPSender(cfg); err == nil {
			t.Fatalf("第 %d 个非法配置应当报错: %+v", i, cfg)
		}
	}
	if _, err := NewSMTPSender(SMTPConfig{Host: "smtp.example.com", Port: 587, From: Address{Email: "a@b.com"}}); err != nil {
		t.Fatalf("合法配置不该报错: %v", err)
	}
}

func TestSendRejectsEmptyMessage(t *testing.T) {
	s, err := NewSMTPSender(SMTPConfig{Host: "smtp.example.com", Port: 587, From: Address{Email: "a@b.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Send(nil, nil); err == nil {
		t.Fatalf("空邮件应当直接拒绝（分类为配置问题，不必浪费一次连接）")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Kind != KindConfiguration {
			t.Fatalf("空邮件的错误应归类为 configuration，实际 %v", err)
		}
	}
	if _, err = s.Send(nil, &Message{Subject: "no recipient"}); err == nil {
		t.Fatalf("无收件人应当直接拒绝")
	}
	_ = fmt.Sprint("")
}

// TestBuildMIMEWritesCustomHeaders 校验队列/同步两条路径透传到 Message.Headers 的头真实写进 MIME。
func TestBuildMIMEWritesCustomHeaders(t *testing.T) {
	msg := &Message{
		To:      []Address{{Email: "a@b.com"}},
		Subject: "hi",
		HTML:    "<p>x</p>",
		Headers: map[string]string{
			"List-Unsubscribe":      "<https://site/_t/u/tok>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			"X-Custom":              "v1",
		},
	}
	body, err := buildMIME(msg, Address{Email: "news@site.com"})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(body)
	for _, want := range []string{"List-Unsubscribe: <https://site/_t/u/tok>", "List-Unsubscribe-Post: List-Unsubscribe=One-Click", "X-Custom: v1"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("MIME 缺少头 %q：\n%s", want, raw)
		}
	}
}

// 模拟连接的定时器已触发、会话的取消回调尚未执行，不依赖调度时序。
type smtpPendingDeadline struct {
	context.Context
	at time.Time
}

func (c smtpPendingDeadline) Deadline() (time.Time, bool) { return c.at, true }

func TestSMTPStageErrorDeadlineRace(t *testing.T) {
	sender := &SMTPSender{}
	now := time.Now()
	due := smtpPendingDeadline{context.Background(), now.Add(-time.Minute)}
	early := smtpPendingDeadline{context.Background(), now.Add(time.Hour)}
	timeout := &net.OpError{Op: "read", Net: "tcp", Err: os.ErrDeadlineExceeded}
	got := sender.stageError(due, timeout)
	if !errors.Is(got, context.DeadlineExceeded) || got.Kind != KindTemporary || got.Code != "" {
		t.Fatalf("会话到期应返回无 SMTP 应答码的截止错误，实际 %v", got)
	}
	if got = sender.stageError(early, timeout); !errors.Is(got, timeout) || errors.Is(got, context.DeadlineExceeded) {
		t.Fatalf("提前发生的网络超时应保留原始错误，实际 %v", got)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if got = sender.stageError(canceled, net.ErrClosed); !errors.Is(got, context.Canceled) {
		t.Fatalf("主动取消关闭连接应保留取消原因，实际 %v", got)
	}
	expired, cancel := context.WithDeadline(context.Background(), due.at)
	defer cancel()
	for _, ctx := range []context.Context{due, expired} {
		if got = sender.stageError(ctx, io.EOF); !errors.Is(got, io.EOF) || got.Code != "" {
			t.Fatalf("连接中断不能推断投递结果，实际 %v", got)
		}
		if got = sender.stageError(ctx, &textproto.Error{Code: 550, Msg: "rejected"}); got.Kind != KindPermanent || got.Code != "550" {
			t.Fatalf("明确拒收不能被会话超时掩盖，实际 %v", got)
		}
	}
}

// TestSMTPSendSSLRespectsCanceledContext 验证 SSL 分支在拨号与 TLS 握手阶段都会立即响应 ctx 取消而不阻塞。
func TestSMTPSendSSLRespectsCanceledContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	// 本地模拟“TCP 接受连接但永不回应 TLS 握手”的阻塞服务端。
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				<-stop
			}(conn)
		}
	}()

	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := NewSMTPSender(SMTPConfig{
		Host:         host,
		Port:         port,
		Encryption:   EncryptionSSL,
		From:         Address{Email: "from@example.com"},
		Timeout:      10 * time.Second,
		AllowedHosts: []string{host},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg := &Message{
		To:      []Address{{Email: "to@example.com"}},
		Subject: "ssl-cancel",
		Text:    "hello",
	}

	// 场景 1：已取消 ctx 在拨号前立刻失败，不阻塞。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := sender.Send(canceledCtx, msg); err == nil {
		t.Fatal("已取消 ctx 下 SSL 发信必须失败")
	} else if !errors.Is(err, context.Canceled) {
		t.Fatalf("期望返回包装后的 context.Canceled，实际 %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("已取消 ctx 下 SSL 拨号不应阻塞，实际耗时 %v", elapsed)
	}

	// 场景 2：TLS 握手挂起时，ctx 到期能及时中断握手。
	deadlineCtx, cancel2 := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel2()
	start = time.Now()
	if _, err := sender.Send(deadlineCtx, msg); err == nil {
		t.Fatal("TLS 握手超时后 SSL 发信必须失败")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("期望返回包装后的 context.DeadlineExceeded，实际 %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("SSL TLS 握手未响应 ctx 超时，实际耗时 %v", elapsed)
	}
}

func TestMIMERejectsInvalidFieldsBeforeDial(t *testing.T) {
	from := Address{Email: "sender@example.org"}
	for _, msg := range []Message{
		{Subject: "notice\r\nX-Other: value"}, {Subject: "通知\n"},
		{Headers: map[string]string{"X-Note": "a\rb"}}, {Headers: map[string]string{"X-Note: invalid": "a"}},
		{Headers: map[string]string{"sUBjeCt": "override"}},
		{ReplyTo: &Address{Name: "a\nb"}}, {Bcc: []Address{{Email: "a\rb"}}},
		{Attachments: []Attachment{{Filename: "a\rb"}}}, {Attachments: []Attachment{{ContentType: "a\nb"}}},
	} {
		if _, err := buildMIME(&msg, from); err == nil {
			t.Fatalf("接受了非法字段 %+v", msg)
		}
	}
	body, err := buildMIME(&Message{Subject: "正常主题", Headers: map[string]string{"List-Unsubscribe-Post": "List-Unsubscribe=One-Click"}, Text: "a\r\nb"}, from)
	if err != nil || !strings.Contains(string(body), "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n") {
		t.Fatalf("合法邮件 %s %v", body, err)
	}
}
