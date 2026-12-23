package ecb

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"go_wp/pkg/httpclient"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse url %q: %v", raw, err)
	}
	return u
}

func TestCheckRedirectLimitsAndBlocksDowngrade(t *testing.T) {
	p := New()
	if p.client == nil || p.client.CheckRedirect == nil {
		t.Fatal("ecb HTTP 客户端必须配置 CheckRedirect")
	}

	// 允许正常 HTTPS 重定向（跳数未超限）。
	if err := p.client.CheckRedirect(
		&http.Request{URL: mustURL(t, "https://example.org/next")},
		[]*http.Request{{URL: mustURL(t, "https://api.frankfurter.app/latest")}},
	); err != nil {
		t.Fatalf("合法 HTTPS 重定向不应被拒: %v", err)
	}

	// 禁止从 HTTPS 降级到 HTTP。
	if err := p.client.CheckRedirect(
		&http.Request{URL: mustURL(t, "http://example.org/next")},
		[]*http.Request{{URL: mustURL(t, "https://api.frankfurter.app/latest")}},
	); !errors.Is(err, httpclient.ErrRedirect) {
		t.Fatalf("HTTPS 降级 HTTP 应被拒绝，实际: %v", err)
	}

	// 拒绝超过 DefaultMaxRedirects 跳。
	via := make([]*http.Request, httpclient.DefaultMaxRedirects+1)
	for i := range via {
		via[i] = &http.Request{URL: mustURL(t, "https://example.org/hop")}
	}
	if err := p.client.CheckRedirect(
		&http.Request{URL: mustURL(t, "https://example.org/final")},
		via,
	); !errors.Is(err, httpclient.ErrRedirect) {
		t.Fatalf("超过最大跳数应被拒绝，实际: %v", err)
	}

	// 拒绝非 HTTP(S) 协议。
	if err := p.client.CheckRedirect(
		&http.Request{URL: mustURL(t, "file:///etc/passwd")},
		[]*http.Request{{URL: mustURL(t, "https://api.frankfurter.app/latest")}},
	); !errors.Is(err, httpclient.ErrRedirect) {
		t.Fatalf("非 HTTP(S) 协议重定向应被拒绝，实际: %v", err)
	}
}
