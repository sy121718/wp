package projectservice

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
)

// DomainDNSResolver 抽象 DNS 查询能力，便于单测注入，避免真实网络依赖。
type DomainDNSResolver struct {
	LookupIP    func(ctx context.Context, host string) ([]string, error)
	LookupCNAME func(ctx context.Context, host string) (string, error)
	LookupTXT   func(ctx context.Context, host string) ([]string, error)
	ServerIPs   func(ctx context.Context) []string
}

func defaultDomainResolver(serverHost string) DomainDNSResolver {
	return DomainDNSResolver{
		LookupIP: func(ctx context.Context, host string) ([]string, error) {
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			out := make([]string, 0, len(addrs))
			for _, a := range addrs {
				out = append(out, a.IP.String())
			}
			return out, nil
		},
		LookupCNAME: func(ctx context.Context, host string) (string, error) {
			return net.DefaultResolver.LookupCNAME(ctx, host)
		},
		LookupTXT: func(ctx context.Context, host string) ([]string, error) {
			return net.DefaultResolver.LookupTXT(ctx, host)
		},
		ServerIPs: func(ctx context.Context) []string {
			return collectServerIPs(ctx, serverHost)
		},
	}
}

func collectServerIPs(ctx context.Context, serverHost string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(ip net.IP) {
		if ip == nil {
			return
		}
		s := ip.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	host := strings.TrimSpace(serverHost)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != "" {
		if ip := net.ParseIP(host); ip != nil {
			add(ip)
		} else if ips, err := net.DefaultResolver.LookupIPAddr(ctx, host); err == nil {
			for _, a := range ips {
				add(a.IP)
			}
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP != nil {
				if ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() || ipNet.IP.IsUnspecified() {
					continue
				}
				add(ipNet.IP)
			}
		}
	}
	return out
}

// CheckDomainDNS 实时检测域名 A/AAAA/CNAME 是否指向当前服务器，以及 _gowp-challenge TXT 是否匹配。
// 纯 DNS 查询、不向域名发起 HTTP 请求（零 SSRF 风险）。
func (s *SiteService) CheckDomainDNS(
	ctx context.Context,
	projectID, siteID, rawDomain, serverHost string,
	resolver *DomainDNSResolver,
) (*projectdto.SiteDomainCheckResp, error) {
	domain, err := projectdto.NormalizeDomain(rawDomain)
	if err != nil {
		return nil, facing.WithStatus(err, 400)
	}
	var expectedToken string
	var res projectdto.SiteDomainCheckResp
	res.Domain = domain
	res.TXTHost = "_gowp-challenge." + domain
	res.CheckedAt = time.Now()

	err = rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		domains, derr := s.sites.ListSiteDomainsWithClaims(txCtx, projectID, siteID)
		if derr != nil {
			return derr
		}
		found := false
		for _, d := range domains {
			if d.Domain == domain {
				found = true
				res.VerifyStatus = d.VerifyStatus
				expectedToken = d.VerifyToken
				res.CertStatus = d.CertStatus
				res.CertExpiresAt = d.CertExpiresAt
				break
			}
		}
		if !found {
			return facing.WithStatus(errors.New("域名绑定不存在"), 404)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	r := defaultDomainResolver(serverHost)
	if resolver != nil {
		if resolver.LookupIP != nil {
			r.LookupIP = resolver.LookupIP
		}
		if resolver.LookupCNAME != nil {
			r.LookupCNAME = resolver.LookupCNAME
		}
		if resolver.LookupTXT != nil {
			r.LookupTXT = resolver.LookupTXT
		}
		if resolver.ServerIPs != nil {
			r.ServerIPs = resolver.ServerIPs
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	res.ServerIPs = r.ServerIPs(probeCtx)
	if cname, cerr := r.LookupCNAME(probeCtx, domain); cerr == nil {
		c := strings.TrimSuffix(strings.TrimSpace(cname), ".")
		if c != "" && !strings.EqualFold(c, domain) {
			res.CNAME = c
		}
	}

	ips, ierr := r.LookupIP(probeCtx, domain)
	if ierr != nil {
		res.LookupErr = ierr.Error()
	} else {
		res.ResolvedIPs = ips
		for _, ipStr := range ips {
			ip := net.ParseIP(ipStr)
			if ip != nil && ip.IsLoopback() {
				res.IsLoopback = true
			}
			if slices.Contains(res.ServerIPs, ipStr) {
				res.MatchedServer = true
			}
		}
	}

	txts, terr := r.LookupTXT(probeCtx, res.TXTHost)
	if terr != nil {
		res.TXTErr = terr.Error()
	} else {
		res.TXTRecords = txts
		for _, rec := range txts {
			if expectedToken != "" && strings.TrimSpace(rec) == expectedToken {
				res.TXTMatched = true
				break
			}
		}
	}
	return &res, nil
}
