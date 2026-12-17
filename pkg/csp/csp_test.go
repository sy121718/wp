package csp

import (
	"strings"
	"testing"
)

func directive(policy, name string) string {
	for _, part := range strings.Split(policy, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, name+" ") || part == name {
			return part
		}
	}
	return ""
}

func TestControlPolicyDropsUnsafeInlineAndCompletesDirectives(t *testing.T) {
	policy := ControlPolicy("abc123")
	if strings.Contains(policy, "unsafe-inline") {
		t.Fatalf("控制面策略不应含 unsafe-inline: %s", policy)
	}
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'self' 'nonce-abc123'",
		"style-src 'self' 'nonce-abc123'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'self'",
	} {
		if got := directive(policy, strings.Fields(want)[0]); got != want {
			t.Fatalf("控制面策略指令 %q 不匹配: got=%q policy=%s", want, got, policy)
		}
	}
	if strings.Contains(policy, "cdn.jsdelivr.net") {
		t.Fatalf("控制面策略不应包含 cdn.jsdelivr.net: %s", policy)
	}
}

func TestVisitorPolicyKeepsExistingSemantics(t *testing.T) {
	for _, want := range []string{
		"script-src 'self' 'unsafe-inline'",
		"style-src 'self' 'unsafe-inline'",
		"object-src 'none'",
		"frame-ancestors 'self'",
		"base-uri 'self'",
	} {
		if got := directive(VisitorPolicy, strings.Fields(want)[0]); got != want {
			t.Fatalf("访客策略指令 %q 不匹配: got=%q policy=%s", want, got, VisitorPolicy)
		}
	}
	if got := directive(VisitorPolicy, "form-action"); got != "" {
		t.Fatalf("访客策略应保持既有语义，不追加 form-action: %q", got)
	}
	if strings.Contains(VisitorPolicy, "cdn.jsdelivr.net") {
		t.Fatalf("访客策略不应包含 cdn.jsdelivr.net: %s", VisitorPolicy)
	}
}
