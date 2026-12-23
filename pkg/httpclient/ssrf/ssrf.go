package ssrf

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	ErrMalformed = errors.New("ssrf: url malformed")

	ErrSchemeUnsupported = errors.New("ssrf: scheme unsupported")

	ErrHostMissing = errors.New("ssrf: host missing")

	ErrUnresolvable = errors.New("ssrf: host unresolvable")

	ErrForbidden = errors.New("ssrf: target address forbidden")
)

var LookupIP = (*net.Resolver).LookupIPAddr

const DefaultTimeout = 5 * time.Second

// 全局单播判定未排除的共享地址、协议专用、文档、基准测试及保留网段。
var reservedNetworks = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"),
}

func IsForbiddenIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return true
	}
	for _, network := range reservedNetworks {
		if network.Contains(addr) {
			return true
		}
	}
	return false
}

func Check(ctx context.Context, rawURL string, schemes ...string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ErrMalformed
	}
	if !schemeAllowed(u.Scheme, schemes) {
		return ErrSchemeUnsupported
	}
	host := u.Hostname()
	if strings.TrimSpace(host) == "" {
		return ErrHostMissing
	}

	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" || IsForbiddenIP(net.IP(addr.AsSlice())) {
			return ErrForbidden
		}
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if IsForbiddenIP(ip) {
			return ErrForbidden
		}
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	addrs, lerr := LookupIP(net.DefaultResolver, ctx, host)
	if lerr != nil || len(addrs) == 0 {
		return ErrUnresolvable
	}
	for _, addr := range addrs {
		if addr.Zone != "" || IsForbiddenIP(addr.IP) {
			return ErrForbidden
		}
	}
	return nil
}

func schemeAllowed(scheme string, schemes []string) bool {
	if len(schemes) == 0 {
		return scheme == "http" || scheme == "https"
	}
	for _, s := range schemes {
		if scheme == s {
			return true
		}
	}
	return false
}
