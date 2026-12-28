package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/http/httpguts"

	"go_wp/pkg/httpclient/ssrf"
)

const (
	EncryptionNone     = "none"
	EncryptionSSL      = "ssl"
	EncryptionStartTLS = "starttls"
)

type SMTPConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption string

	From    Address
	Timeout time.Duration

	// AllowedHosts 为管理员明确批准的 SMTP 目标（域名 / IP / CIDR），仅命中该清单时才允许回环或私网中继；
	// 为空时仅允许全局单播公网地址，复用 pkg/httpclient/ssrf.IsForbiddenIP 策略。
	AllowedHosts []string
	// LookupIP 可在测试中注入替身 DNS；nil 时复用 ssrf.LookupIP。
	LookupIP func(ctx context.Context, host string) ([]net.IPAddr, error)
}

var (
	// ErrSMTPTargetForbidden 表示 SMTP 目标主机或解析地址不在允许范围内（回环/私网/链路本地等且未获管理员批准）。
	ErrSMTPTargetForbidden = errors.New("smtp: 目标地址被出站策略拒绝（未获管理员授权的内网/回环地址）")
	// ErrSMTPTargetInvalid 表示 SMTP 主机或端口不合法。
	ErrSMTPTargetInvalid = errors.New("smtp: 目标主机或端口不合法")
)

// ParseSMTPAllowedHosts 解析逗号分隔的管理员批准 SMTP 目标清单。
func ParseSMTPAllowedHosts(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// CheckSMTPTarget 校验 SMTP 目标主机与端口是否符合统一出站策略，并返回经过校验的单一拨号 IP。
// 所有入口（保存账号、测试连接、后台 worker 发信）共用本函数，避免校验与实际拨号分叉；
// 调用方使用返回 IP 直接拨号（保留原主机名做 TLS SNI 与 SMTP AUTH），消除 DNS 重绑定 TOCTOU。
func CheckSMTPTarget(ctx context.Context, rawHost string, port int, allowedHosts []string,
	lookup func(ctx context.Context, host string) ([]net.IPAddr, error)) (net.IP, error) {
	ips, err := resolveSMTPTargets(ctx, rawHost, port, allowedHosts, lookup)
	if err != nil {
		return nil, err
	}
	return ips[0], nil
}

func resolveSMTPTargets(ctx context.Context, rawHost string, port int, allowedHosts []string,
	lookup func(ctx context.Context, host string) ([]net.IPAddr, error)) ([]net.IP, error) {
	if port < 1 || port > 65535 {
		return nil, ErrSMTPTargetInvalid
	}
	for _, r := range rawHost {
		if r < 0x20 || r == 0x7f {
			return nil, ErrSMTPTargetInvalid
		}
	}
	host := strings.TrimSpace(rawHost)
	if host == "" || strings.Contains(host, "://") || strings.ContainsAny(host, "/\\?#@") {
		return nil, ErrSMTPTargetInvalid
	}
	for _, r := range host {
		if unicode.IsSpace(r) {
			return nil, ErrSMTPTargetInvalid
		}
	}
	ipCandidate := host
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		ipCandidate = host[1 : len(host)-1]
	}
	if strings.Contains(host, ":") && net.ParseIP(ipCandidate) == nil {
		return nil, ErrSMTPTargetInvalid
	}

	hostAllowed := isSMTPHostExplicitlyAllowed(ipCandidate, allowedHosts)
	if ip := net.ParseIP(ipCandidate); ip != nil {
		if !hostAllowed && !isSMTPSpecificIPAllowed(ip, allowedHosts) && isForbiddenSMTPIP(ip) {
			return nil, ErrSMTPTargetForbidden
		}
		return []net.IP{ip}, nil
	}

	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, ssrf.DefaultTimeout)
	defer cancel()
	if lookup == nil {
		lookup = func(c context.Context, h string) ([]net.IPAddr, error) {
			return ssrf.LookupIP(net.DefaultResolver, c, h)
		}
	}
	addrs, err := lookup(lookupCtx, ipCandidate)
	if err != nil || len(addrs) == 0 {
		if lookupCtx.Err() != nil {
			return nil, lookupCtx.Err()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: 主机无法解析", ssrf.ErrUnresolvable)
	}
	ips := make([]net.IP, 0, len(addrs))
	seen := make(map[string]bool, len(addrs))
	for _, addr := range addrs {
		if addr.Zone != "" {
			return nil, ErrSMTPTargetForbidden
		}
		if !hostAllowed && !isSMTPSpecificIPAllowed(addr.IP, allowedHosts) && isForbiddenSMTPIP(addr.IP) {
			return nil, ErrSMTPTargetForbidden
		}
		if key := addr.IP.String(); !seen[key] {
			seen[key] = true
			ips = append(ips, addr.IP)
		}
	}
	if len(ips) == 0 {
		return nil, ErrSMTPTargetForbidden
	}
	return ips, nil
}

func isForbiddenSMTPIP(ip net.IP) bool {
	if ssrf.IsForbiddenIP(ip) {
		return true
	}
	// IsGlobalUnicast 包含 CGNAT、基准测试和部分保留网段；SMTP 默认目标只允许真正的公网地址。
	if v4 := ip.To4(); v4 != nil {
		for _, network := range smtpReservedV4 {
			if network.Contains(v4) {
				return true
			}
		}
	}
	return false
}

var smtpReservedV4 = func() []*net.IPNet {
	var out []*net.IPNet
	for _, raw := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"} {
		_, network, err := net.ParseCIDR(raw)
		if err == nil {
			out = append(out, network)
		}
	}
	return out
}()

func isSMTPHostExplicitlyAllowed(host string, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}
	target := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, raw := range allowed {
		entry := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
		if entry == "" {
			continue
		}
		if entry == target {
			return true
		}
	}
	return false
}

func isSMTPSpecificIPAllowed(ip net.IP, allowed []string) bool {
	if ip == nil || len(allowed) == 0 {
		return false
	}
	for _, raw := range allowed {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if allowedIP := net.ParseIP(entry); allowedIP != nil && allowedIP.Equal(ip) {
			return true
		}
	}
	return false
}

func heloName(host string) string {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if name == "" {
		return "localhost"
	}
	return name
}

func isTemporarySMTPError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if errors.Is(err, ssrf.ErrUnresolvable) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && (netErr.Timeout() || netErr.Temporary())
}

func sanitizeSMTPError(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, secret) {
		return err
	}
	return errors.New(strings.ReplaceAll(msg, secret, "[REDACTED]"))
}

func (s *SMTPSender) stageError(ctx context.Context, err error) *Error {
	if ctx != nil {
		cause := ctx.Err()
		// 连接和会话共用截止时间，SetDeadline 可能先于上下文定时器唤醒读写。
		// 仅归并该截止错误和取消导致的关连接，保留独立的网络错误与 SMTP 应答。
		timedOut := errors.Is(err, os.ErrDeadlineExceeded)
		if timedOut && cause == nil {
			if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
				cause = context.DeadlineExceeded
			}
		}
		if cause != nil && (timedOut || errors.Is(err, net.ErrClosed) || errors.Is(err, cause)) {
			return &Error{Kind: KindTemporary, Provider: "smtp", Message: "SMTP 会话已取消", Err: cause}
		}
	}
	out := AsError("smtp", err)
	if out == nil {
		return nil
	}
	if out.Kind == KindConfiguration && isTemporarySMTPError(err) {
		out.Kind = KindTemporary
	}
	if s != nil && s.cfg.Password != "" {
		out.Message = strings.ReplaceAll(out.Message, s.cfg.Password, "[REDACTED]")
		out.Err = sanitizeSMTPError(out.Err, s.cfg.Password)
	}
	return out
}

type SMTPSender struct{ cfg SMTPConfig }

func NewSMTPSender(cfg SMTPConfig) (*SMTPSender, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("SMTP 主机未配置")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("SMTP 端口不合法")
	}
	if strings.TrimSpace(cfg.From.Email) == "" {
		return nil, fmt.Errorf("发件人邮箱未配置")
	}
	switch cfg.Encryption {
	case "", EncryptionNone, EncryptionSSL, EncryptionStartTLS:
	default:
		return nil, fmt.Errorf("不支持的加密方式: %s", cfg.Encryption)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 20 * time.Second
	}
	return &SMTPSender{cfg: cfg}, nil
}

func (s *SMTPSender) Name() string { return "smtp" }

func (s *SMTPSender) Send(ctx context.Context, msg *Message) (res *Result, err error) {
	if msg == nil {
		return nil, &Error{Kind: KindConfiguration, Provider: "smtp", Message: "邮件内容为空"}
	}
	recipients := msg.Recipients()
	if len(recipients) == 0 {
		return nil, &Error{Kind: KindConfiguration, Provider: "smtp", Message: "没有收件人"}
	}
	from := msg.From
	if strings.TrimSpace(from.Email) == "" {
		from = s.cfg.From
	}
	body, berr := buildMIME(msg, from)
	if berr != nil {
		return nil, &Error{Kind: KindConfiguration, Provider: "smtp", Message: "构造邮件内容失败", Err: berr}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	targetIPs, terr := resolveSMTPTargets(ctx, s.cfg.Host, s.cfg.Port, s.cfg.AllowedHosts, s.cfg.LookupIP)
	if terr != nil {
		kind := KindConfiguration
		if isTemporarySMTPError(terr) {
			kind = KindTemporary
		}
		message := "SMTP 目标被出站策略拒绝"
		if kind == KindTemporary {
			message = "SMTP 目标解析暂不可用"
		}
		return nil, &Error{Kind: kind, Provider: "smtp", Message: message, Err: sanitizeSMTPError(terr, s.cfg.Password)}
	}
	sessionCtx, sessionCancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer sessionCancel()
	dialer := &net.Dialer{Timeout: s.cfg.Timeout}
	var rawConn net.Conn
	var cerr error
	for _, targetIP := range targetIPs {
		addr := net.JoinHostPort(targetIP.String(), strconv.Itoa(s.cfg.Port))
		rawConn, cerr = dialer.DialContext(sessionCtx, "tcp", addr)
		if cerr == nil {
			break
		}
		if sessionCtx.Err() != nil {
			break
		}
	}
	if cerr != nil {
		if sessionCtx.Err() != nil {
			return nil, s.stageError(sessionCtx, cerr)
		}
		return nil, &Error{Kind: KindTemporary, Provider: "smtp", Message: "连接 SMTP 服务器失败", Err: sanitizeSMTPError(cerr, s.cfg.Password)}
	}
	if sessionCtx.Err() != nil {
		return nil, s.stageError(sessionCtx, sessionCtx.Err())
	}
	if deadline, ok := sessionCtx.Deadline(); ok {
		_ = rawConn.SetDeadline(deadline)
	}
	stopClose := context.AfterFunc(sessionCtx, func() { _ = rawConn.Close() })
	defer stopClose()
	var conn net.Conn = rawConn
	if s.cfg.Encryption == EncryptionSSL {
		tlsConn := tls.Client(rawConn, &tls.Config{ServerName: s.cfg.Host})
		if herr := tlsConn.HandshakeContext(sessionCtx); herr != nil {
			_ = rawConn.Close()
			return nil, s.stageError(sessionCtx, herr)
		}
		conn = tlsConn
	}
	defer func() { _ = conn.Close() }()

	client, xerr := smtp.NewClient(conn, s.cfg.Host)
	if xerr != nil {
		return nil, s.stageError(sessionCtx, xerr)
	}
	defer func() { _ = client.Close() }()
	if herr := client.Hello(heloName(s.cfg.Host)); herr != nil {
		return nil, s.stageError(sessionCtx, herr)
	}

	if s.cfg.Encryption == EncryptionStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return nil, &Error{Kind: KindConfiguration, Provider: "smtp", Message: "服务器不支持 STARTTLS"}
		}
		if terr := client.StartTLS(&tls.Config{ServerName: s.cfg.Host}); terr != nil {
			return nil, s.stageError(sessionCtx, terr)
		}
	}
	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if aerr := client.Auth(auth); aerr != nil {
			return nil, s.stageError(sessionCtx, aerr)
		}
	}
	if merr := client.Mail(from.Email); merr != nil {
		return nil, s.stageError(sessionCtx, merr)
	}
	for _, rcpt := range recipients {
		if rerr := client.Rcpt(rcpt); rerr != nil {
			return nil, s.stageError(sessionCtx, rerr)
		}
	}
	w, werr := client.Data()
	if werr != nil {
		return nil, s.stageError(sessionCtx, werr)
	}
	if _, werr = w.Write(body); werr != nil {
		return nil, s.stageError(sessionCtx, werr)
	}
	if cerr = w.Close(); cerr != nil {
		return nil, s.stageError(sessionCtx, cerr)
	}
	_ = client.Quit()
	return &Result{Provider: "smtp", Accepted: recipients}, nil
}

// 在 MIME 编码前校验原字段，避免编码器对纯 ASCII 和非 ASCII 采用不同路径。
func validateMIMEHeaders(msg *Message, from Address) error {
	valid := httpguts.ValidHeaderFieldValue
	invalid := errors.New("邮件头字段不合法")
	if !valid(msg.Subject) {
		return invalid
	}
	addresses := []Address{from}
	if msg.ReplyTo != nil {
		addresses = append(addresses, *msg.ReplyTo)
	}
	for _, group := range [][]Address{addresses, msg.To, msg.Cc, msg.Bcc} {
		for _, a := range group {
			if !valid(a.Name) || !valid(a.Email) {
				return invalid
			}
		}
	}
	for k, v := range msg.Headers {
		if !httpguts.ValidHeaderFieldName(k) || !valid(v) || isCanonicalHeader(k) || strings.EqualFold(k, "Bcc") {
			return invalid
		}
	}
	for _, a := range msg.Attachments {
		if !valid(a.Filename) || !valid(a.ContentType) {
			return invalid
		}
	}
	return nil
}

func buildMIME(msg *Message, from Address) ([]byte, error) {
	if err := validateMIMEHeaders(msg, from); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	hdr := textproto.MIMEHeader{}
	hdr.Set("From", from.String())
	hdr.Set("To", joinAddresses(msg.To))
	if len(msg.Cc) > 0 {
		hdr.Set("Cc", joinAddresses(msg.Cc))
	}
	if msg.ReplyTo != nil && strings.TrimSpace(msg.ReplyTo.Email) != "" {
		hdr.Set("Reply-To", msg.ReplyTo.String())
	}
	hdr.Set("Subject", encodeHeader(msg.Subject))
	hdr.Set("Date", time.Now().Format(time.RFC1123Z))
	hdr.Set("MIME-Version", "1.0")
	for k, v := range msg.Headers {
		hdr.Set(k, v)
	}

	hasAttach := len(msg.Attachments) > 0
	hasAlt := strings.TrimSpace(msg.HTML) != "" && strings.TrimSpace(msg.Text) != ""

	switch {
	case hasAttach:
		mw := multipart.NewWriter(&buf)
		hdr.Set("Content-Type", "multipart/mixed; boundary="+mw.Boundary())
		if _, err := buf.WriteString(renderHeader(hdr)); err != nil {
			return nil, err
		}

		if err := writeHTMLPart(mw, firstNonEmpty(msg.HTML, msg.Text)); err != nil {
			return nil, err
		}
		for _, att := range msg.Attachments {
			if err := writeAttachment(mw, att); err != nil {
				return nil, err
			}
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}
	case hasAlt:
		mw := multipart.NewWriter(&buf)
		hdr.Set("Content-Type", "multipart/alternative; boundary="+mw.Boundary())
		if _, err := buf.WriteString(renderHeader(hdr)); err != nil {
			return nil, err
		}
		if err := writeTextPart(mw, msg.Text); err != nil {
			return nil, err
		}
		if err := writeHTMLPart(mw, msg.HTML); err != nil {
			return nil, err
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}
	default:
		ct := "text/plain; charset=UTF-8"
		body := msg.Text
		if strings.TrimSpace(msg.HTML) != "" {
			ct = "text/html; charset=UTF-8"
			body = msg.HTML
		}
		hdr.Set("Content-Type", ct)
		hdr.Set("Content-Transfer-Encoding", "quoted-printable")
		if _, err := buf.WriteString(renderHeader(hdr)); err != nil {
			return nil, err
		}
		if err := writeQuotedPrintable(&buf, body); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func renderHeader(h textproto.MIMEHeader) string {
	var b strings.Builder

	for _, key := range []string{"From", "To", "Cc", "Reply-To", "Subject", "Date", "MIME-Version", "Content-Type", "Content-Transfer-Encoding"} {
		if v := h.Get(key); v != "" {
			b.WriteString(key + ": " + v + "\r\n")
		}
	}
	for k, vs := range h {
		if isCanonicalHeader(k) {
			continue
		}
		for _, v := range vs {
			b.WriteString(k + ": " + v + "\r\n")
		}
	}
	b.WriteString("\r\n")
	return b.String()
}

func isCanonicalHeader(k string) bool {
	switch textproto.CanonicalMIMEHeaderKey(k) {
	case "From", "To", "Cc", "Reply-To", "Subject", "Date", "Mime-Version", "Content-Type", "Content-Transfer-Encoding":
		return true
	}
	return false
}

func writeTextPart(mw *multipart.Writer, text string) error {
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Type", "text/plain; charset=UTF-8")
	hdr.Set("Content-Transfer-Encoding", "quoted-printable")
	p, err := mw.CreatePart(hdr)
	if err != nil {
		return err
	}
	return writeQuotedPrintable(p, text)
}

func writeHTMLPart(mw *multipart.Writer, html string) error {
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Type", "text/html; charset=UTF-8")
	hdr.Set("Content-Transfer-Encoding", "quoted-printable")
	p, err := mw.CreatePart(hdr)
	if err != nil {
		return err
	}
	return writeQuotedPrintable(p, html)
}

func writeAttachment(mw *multipart.Writer, att Attachment) error {
	ct := att.ContentType
	if strings.TrimSpace(ct) == "" {
		ct = "application/octet-stream"
	}
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Type", ct+"; name=\""+att.Filename+"\"")
	hdr.Set("Content-Transfer-Encoding", "base64")
	hdr.Set("Content-Disposition", "attachment; filename=\""+att.Filename+"\"")
	p, err := mw.CreatePart(hdr)
	if err != nil {
		return err
	}
	enc := base64.NewEncoder(base64.StdEncoding, &lineBreaker{w: p, width: 76})
	if _, err := enc.Write(att.Data); err != nil {
		return err
	}
	return enc.Close()
}

type lineBreaker struct {
	w     interface{ Write([]byte) (int, error) }
	width int
	n     int
}

func (l *lineBreaker) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		space := l.width - l.n
		if space <= 0 {
			if _, err := l.w.Write([]byte("\r\n")); err != nil {
				return total, err
			}
			l.n = 0
			space = l.width
		}
		chunk := p
		if len(chunk) > space {
			chunk = chunk[:space]
		}
		n, err := l.w.Write(chunk)
		total += n
		l.n += n
		p = p[n:]
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func writeQuotedPrintable(w interface{ Write([]byte) (int, error) }, body string) error {
	qw := quotedprintable.NewWriter(w)
	if _, err := qw.Write([]byte(body)); err != nil {
		return err
	}
	return qw.Close()
}

func joinAddresses(list []Address) string {
	parts := make([]string, 0, len(list))
	for _, a := range list {
		if strings.TrimSpace(a.Email) != "" {
			parts = append(parts, a.String())
		}
	}
	return strings.Join(parts, ", ")
}

func encodeHeader(s string) string {
	for _, r := range s {
		if r > 127 {
			return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
		}
	}
	return s
}
