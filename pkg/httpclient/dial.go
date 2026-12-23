package httpclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"go_wp/pkg/httpclient/ssrf"
)

// NewSafeTransport 构造带安全拨号的传输。
//
// Proxy 显式置 nil：出站请求不走环境变量里的代理（HTTPS_PROXY 可能被注入到不可信出口）。
func NewSafeTransport(allowPrivate bool, timeout time.Duration) *http.Transport {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           SafeDialContext(dialer, allowPrivate),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// SafeDialContext 返回「先校验再直拨已校验 IP」的拨号函数。
//
// 关键点：把域名解析成具体 IP、逐个经 ssrf 校验，然后**只拨这个 IP**；
// 连接建立不依赖第二次 DNS 解析，因此 DNS 重绑定无法把连接引到未校验地址。
func SafeDialContext(dialer *net.Dialer, allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if dialer == nil {
		dialer = &net.Dialer{Timeout: DefaultTimeout}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("httpclient: 目标地址非法: %w", err)
		}
		addrs, err := resolveHost(ctx, host)
		if err != nil {
			return nil, err
		}
		if !allowPrivate {
			for _, ipAddr := range addrs {
				if ipAddr.Zone != "" || ssrf.IsForbiddenIP(ipAddr.IP) {
					return nil, fmt.Errorf("%w: %s 解析到受禁地址 %s", ssrf.ErrForbidden, host, ipAddr.String())
				}
			}
		}

		var lastErr error
		for _, ipAddr := range addrs {
			conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.String(), port))
			if derr == nil {
				return conn, nil
			}
			lastErr = derr
		}
		if lastErr == nil {
			lastErr = ssrf.ErrUnresolvable
		}
		return nil, lastErr
	}
}

func resolveHost(ctx context.Context, host string) ([]net.IPAddr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []net.IPAddr{{IP: net.IP(addr.AsSlice()), Zone: addr.Zone()}}, nil
	}
	if ip := net.ParseIP(host); ip != nil {
		return []net.IPAddr{{IP: ip}}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, ssrf.DefaultTimeout)
	defer cancel()

	addrs, err := ssrf.LookupIP(net.DefaultResolver, ctx, host)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("%w: %s", ssrf.ErrUnresolvable, host)
	}
	return addrs, nil
}

// checkTarget 在发起请求/重定向时对 URL 做一次完整校验（scheme + 地址）。
//
// 拨号阶段还会独立校验解析后的 IP；两层都过不去才放行，任何一层被绕过都不影响另一层。
func checkTarget(ctx context.Context, rawURL string, allowPrivate bool) error {
	if allowPrivate {
		return nil
	}
	return ssrf.Check(ctx, rawURL)
}
