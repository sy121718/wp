package feature

import (
	"context"
	"fmt"
	"net"
	"strings"

	mailservice "go_wp/internal/module/mail/service"
)

// linkTestSMTPPolicy 给邮件 feature 夹具注入固定允许清单与替身 DNS，避免测试访问真实 DNS
// 或因本机回环/占位域名被出站策略拦截。
func linkTestSMTPPolicy(svc *mailservice.Service) *mailservice.Service {
	if svc == nil {
		return nil
	}
	svc.Link(mailservice.MailLinkDeps{
		SMTPAllowedHosts: []string{"127.0.0.1", "smtp.example.com", "mail.clker.cn"},
		SMTPLookupIP: func(_ context.Context, host string) ([]net.IPAddr, error) {
			switch strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), ".")) {
			case "127.0.0.1", "smtp.example.com", "mail.clker.cn":
				return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
			default:
				return nil, fmt.Errorf("unexpected smtp host %q", host)
			}
		},
	})
	return svc
}
