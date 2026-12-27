package feature

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
)

// fakeSMTPServer 是一个最小 SMTP 服务，用于真实走通 net/smtp 的发信路径。
// 只实现发信用到的命令：EHLO/HELO、AUTH（不校验）、MAIL、RCPT、DATA、QUIT。
type fakeSMTPServer struct {
	ln            net.Listener
	mu            sync.Mutex
	msgs          []string
	rcpt          []string
	wg            sync.WaitGroup
	dropAfterData bool
}

func startFakeSMTP(t *testing.T) *fakeSMTPServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("无法监听本地端口，跳过: %v", err)
	}
	s := &fakeSMTPServer{ln: ln}
	s.wg.Add(1)
	go s.serve()
	t.Cleanup(s.Close)
	return s
}

func (s *fakeSMTPServer) Addr() string { return s.ln.Addr().String() }

func (s *fakeSMTPServer) Port() int {
	_, port, _ := net.SplitHostPort(s.ln.Addr().String())
	n := 0
	fmt.Sscanf(port, "%d", &n)
	return n
}

// LastMessage 返回最近一封邮件的原始字节。
func (s *fakeSMTPServer) LastMessage() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.msgs) == 0 {
		return ""
	}
	return s.msgs[len(s.msgs)-1]
}

func (s *fakeSMTPServer) Recipients() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.rcpt...)
}

func (s *fakeSMTPServer) Close() {
	_ = s.ln.Close()
	s.wg.Wait()
}

func (s *fakeSMTPServer) serve() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeSMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	write := func(line string) {
		_, _ = w.WriteString(line + "\r\n")
		_ = w.Flush()
	}
	write("220 fake-smtp ready")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		rawLine := strings.TrimSpace(line)
		cmd := strings.ToUpper(rawLine)
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			write("250-fake-smtp")
			write("250-AUTH PLAIN LOGIN")
			write("250 8BITMIME")
		case strings.HasPrefix(cmd, "HELO"):
			write("250 fake-smtp")
		case strings.HasPrefix(cmd, "AUTH"):
			write("235 authenticated")
		case strings.HasPrefix(cmd, "MAIL FROM"):
			write("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO"):
			addr := strings.TrimSpace(rawLine[len("RCPT TO:"):])
			addr = strings.Trim(addr, "<>")
			s.mu.Lock()
			s.rcpt = append(s.rcpt, addr)
			s.mu.Unlock()
			write("250 ok")
		case cmd == "DATA":
			write("354 end with .")
			var body strings.Builder
			for {
				dl, derr := r.ReadString('\n')
				if derr != nil {
					return
				}
				if strings.TrimRight(dl, "\r\n") == "." {
					break
				}
				body.WriteString(dl)
			}
			s.mu.Lock()
			s.msgs = append(s.msgs, body.String())
			s.mu.Unlock()
			s.mu.Lock()
			drop := s.dropAfterData
			s.mu.Unlock()
			if drop {
				return
			}
			write("250 queued")
		case cmd == "QUIT":
			write("221 bye")
			return
		case cmd == "RSET":
			write("250 ok")
		default:
			write("250 ok")
		}
	}
}
