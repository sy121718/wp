package mailservice

import (
	"context"
	"net"
	"strings"
	"time"

	maildto "go_wp/internal/module/mail/dto"
)

// dnsTimeout 是域名认证查询的单次超时。
const dnsTimeout = 3 * time.Second

// DomainAuthResult 是逐项 DNS 认证事实（通过/缺失/不合规），不拼成品句。
type DomainAuthResult struct {
	Domain      string `json:"domain"`
	SPFStatus   string `json:"spfStatus"`
	DKIMStatus  string `json:"dkimStatus"`
	DMARCStatus string `json:"dmarcStatus"`
}

// DNSResolver 抽象 DNS 查询，便于测试注入。
type DNSResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupCNAME(ctx context.Context, name string) (string, error)
}

type netResolver struct{}

func (netResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupTXT(ctx, name)
}

func (netResolver) LookupCNAME(ctx context.Context, name string) (string, error) {
	return net.DefaultResolver.LookupCNAME(ctx, name)
}

// CheckDomainAuth 检查域名的 SPF / DKIM（selector） / DMARC 记录。
// 只返回事实；建议文案由模板取词。DNS 查询带 3 秒超时，不对解析结果再发起后续请求。
func (s *Service) CheckDomainAuth(ctx context.Context, domain, selector string) (*maildto.DomainAuthResult, error) {
	if strings.TrimSpace(domain) == "" {
		return nil, nil
	}
	r := s.resolver
	if r == nil {
		r = netResolver{}
	}
	domain = strings.TrimSpace(strings.ToLower(domain))
	res := &maildto.DomainAuthResult{Domain: domain}
	spf := checkDNS(ctx, r, func(c context.Context) (string, error) {
		txts, err := r.LookupTXT(c, domain)
		if err != nil {
			return "", err
		}
		for _, t := range txts {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "v=spf1") {
				return "pass", nil
			}
		}
		return "missing", nil
	})
	res.SPFStatus = spf
	dkim := checkDNS(ctx, r, func(c context.Context) (string, error) {
		sel := strings.TrimSpace(selector)
		if sel == "" {
			sel = "default"
		}
		txts, err := r.LookupTXT(c, sel+"._domainkey."+domain)
		if err != nil {
			return "missing", nil
		}
		for _, t := range txts {
			if strings.Contains(strings.ToLower(t), "v=dkim1") {
				return "pass", nil
			}
		}
		return "missing", nil
	})
	res.DKIMStatus = dkim
	dmarc := checkDNS(ctx, r, func(c context.Context) (string, error) {
		txts, err := r.LookupTXT(c, "_dmarc."+domain)
		if err != nil {
			return "missing", nil
		}
		for _, t := range txts {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "v=dmarc1") {
				return "pass", nil
			}
		}
		return "missing", nil
	})
	res.DMARCStatus = dmarc
	return res, nil
}

func checkDNS(_ context.Context, _ DNSResolver, fn func(context.Context) (string, error)) string {
	ctx, cancel := context.WithTimeout(context.Background(), dnsTimeout)
	defer cancel()
	status, err := fn(ctx)
	if err != nil {
		return "error"
	}
	return status
}
