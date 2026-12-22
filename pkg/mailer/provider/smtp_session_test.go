package provider

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// stallSMTPServer 接受连接后不发送 greeting，用于验证会话 deadline 与会话取消能打断阻塞读写。
func stallSMTPServer(t *testing.T) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port = ln.Addr().(*net.TCPAddr).Port
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				<-stop
			}(c)
		}
	}()
	return port
}

func TestCheckSMTPTargetRejectsReservedRanges(t *testing.T) {
	for _, raw := range []string{"100.64.0.1", "192.0.2.1", "198.18.0.1", "203.0.113.5", "224.0.0.1"} {
		if _, err := CheckSMTPTarget(context.Background(), raw, 587, nil, nil); !errors.Is(err, ErrSMTPTargetForbidden) {
			t.Fatalf("%s 默认出站策略应拒绝，实际 %v", raw, err)
		}
	}
}

func TestSMTPFailoverUsesNextVerifiedAddress(t *testing.T) {
	// 先指向未监听的本地地址，再解析到 fake SMTP 监听地址，确认 Sender 会尝试下一个已校验 IP。
	stub := func(_ context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "relay.internal":
			return []net.IPAddr{
				{IP: net.ParseIP("127.0.0.2")},
				{IP: net.ParseIP("127.0.0.1")},
			}, nil
		default:
			return nil, errors.New("unexpected host")
		}
	}
	port, conns, _ := startFakeSMTPServerForProvider(t)
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "relay.internal", Port: port, Encryption: EncryptionNone,
		AllowedHosts: []string{"relay.internal"}, LookupIP: stub,
		From: Address{Email: "from@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 该场景需要端口指向本地 fake SMTP；当前 stub 的第一地址会拒绝，接着回退本地。
	_, sendErr := sender.Send(context.Background(), &Message{To: []Address{{Email: "to@example.com"}}, Subject: "f", Text: "x"})
	if sendErr != nil {
		t.Fatalf("首地址失败后应回退到第二验证地址，实际 %v", sendErr)
	}
	if conns.Load() == 0 {
		t.Fatal("回退地址应真实建立连接")
	}
}

func startFakeSMTPServerForProvider(t *testing.T) (port int, conns *atomic.Int64, msgs *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port = ln.Addr().(*net.TCPAddr).Port
	conns = &atomic.Int64{}
	msgs = &atomic.Int64{}
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			conns.Add(1)
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				_, _ = c.Write([]byte("220 fake.smtp ESMTP ready\r\n"))
				br := bufio.NewReader(c)
				inData := false
				for {
					line, rerr := br.ReadString('\n')
					if rerr != nil {
						return
					}
					if inData {
						if line == ".\r\n" || line == ".\n" {
							inData = false
							msgs.Add(1)
							_, _ = c.Write([]byte("250 2.0.0 Ok\r\n"))
						}
						continue
					}
					upper := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						_, _ = c.Write([]byte("250-fake.smtp\r\n250 AUTH PLAIN LOGIN\r\n"))
					case strings.HasPrefix(upper, "AUTH"):
						_, _ = c.Write([]byte("235 2.7.0 Authentication successful\r\n"))
					case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
						_, _ = c.Write([]byte("250 OK\r\n"))
					case upper == "DATA":
						inData = true
						_, _ = c.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
					case upper == "QUIT":
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(c)
		}
	}()
	return port, conns, msgs
}

func TestSMTPSessionDeadlineAndErrorRedaction(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	stalled := stallSMTPServer(t)
	// 目标校验通过但握手阶段挂起：确保网关连接和会话超时有界。
	stallSender, _ := NewSMTPSender(SMTPConfig{Host: "127.0.0.1", Port: stalled, Encryption: EncryptionNone, AllowedHosts: []string{"127.0.0.1"}, Timeout: 120 * time.Millisecond, From: Address{Email: "from@example.com"}})
	start := time.Now()
	if _, err := stallSender.Send(ctx, &Message{To: []Address{{Email: "to@example.com"}}, Subject: "x", Text: "y"}); err == nil {
		t.Fatal("挂起的 greeting 会话必须超时失败")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("会话 deadline 未生效：耗时 %v", time.Since(start))
	}
	// AUTH 后的服务器响应回显密码也必须脱敏。
	echoServer := startEchoPasswordSMTPServer(t)
	echoSender, _ := NewSMTPSender(SMTPConfig{Host: "127.0.0.1", Port: echoServer.Addr().(*net.TCPAddr).Port, Encryption: EncryptionNone, AllowedHosts: []string{"127.0.0.1"}, From: Address{Email: "from@example.com"}, Username: "u", Password: "ULTRA_SECRET_SMTP_PASS"})
	_, sendErr := echoSender.Send(context.Background(), &Message{To: []Address{{Email: "to@example.com"}}, Subject: "x", Text: "y"})
	if sendErr == nil || strings.Contains(sendErr.Error(), "ULTRA_SECRET_SMTP_PASS") {
		t.Fatalf("认证后的 SMTP 错误必须脱敏：%v", sendErr)
	}
}

func TestSMTPStartTLSHandshakeHasBoundedDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("220 fake.smtp ESMTP ready\r\n"))
				br := bufio.NewReader(c)
				for {
					line, rerr := br.ReadString('\n')
					if rerr != nil {
						return
					}
					upper := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						_, _ = c.Write([]byte("250-fake.smtp\r\n250 STARTTLS\r\n"))
					case upper == "STARTTLS":
						_, _ = c.Write([]byte("220 Go ahead\r\n"))
						<-stop
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(c)
		}
	}()
	sender, err := NewSMTPSender(SMTPConfig{
		Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		Encryption: EncryptionStartTLS, Timeout: 120 * time.Millisecond,
		AllowedHosts: []string{"127.0.0.1"}, From: Address{Email: "from@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := sender.Send(context.Background(), &Message{To: []Address{{Email: "to@example.com"}}, Subject: "x", Text: "y"}); err == nil {
		t.Fatal("STARTTLS 握手挂起必须超时失败")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("STARTTLS 会话 deadline 未生效，耗时 %v", elapsed)
	}
}

func startEchoPasswordSMTPServer(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				_, _ = c.Write([]byte("220 fake.smtp ESMTP ready\r\n"))
				br := bufio.NewReader(c)
				for {
					line, rerr := br.ReadString('\n')
					if rerr != nil {
						return
					}
					upper := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						_, _ = c.Write([]byte("250-fake.smtp\r\n250 AUTH PLAIN LOGIN\r\n"))
					case strings.HasPrefix(upper, "AUTH"):
						_, _ = c.Write([]byte("235 2.7.0 Authentication successful\r\n"))
					case strings.HasPrefix(upper, "MAIL FROM"):
						_, _ = c.Write([]byte("550 5.7.1 ULTRA_SECRET_SMTP_PASS rejected\r\n"))
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(c)
		}
	}()
	return ln
}
