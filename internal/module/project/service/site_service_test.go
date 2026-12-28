package projectservice

import (
	"context"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectmodel "go_wp/internal/module/project/model"
	json "go_wp/pkg/jsonx"
)

func TestNormalizeDomain(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"Kilnea.COM", "kilnea.com"},
		{"shop.kilnea.com:443", "shop.kilnea.com"},
		{"studio.example.", "studio.example"},
		{"  LOCALHOST:8080  ", "localhost"},
	}
	for _, tc := range valid {
		got, err := projectdto.NormalizeDomain(tc.in)
		if err != nil {
			t.Errorf("NormalizeDomain(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"*.example.com",
		"127.0.0.1",
		"https://example.com",
		"example.com/path",
		"-bad.example.com",
		"singlelabel",
	}
	for _, in := range invalid {
		if got, err := projectdto.NormalizeDomain(in); err == nil {
			t.Errorf("NormalizeDomain(%q) = %q, want error", in, got)
		}
	}
}

func TestHostRegistryLifecycleAndBarrier(t *testing.T) {
	r := NewHostRegistry()

	// 未知域名绝不回落默认站。
	if _, ok := r.ResolveHost("unknown.example"); ok {
		t.Fatalf("expected unknown host to fail closed")
	}

	// 装载 gen=2。
	ok := r.Replace(2, map[string]projectdto.HostBinding{
		"Kilnea.com": {
			ProjectID:        "p1",
			SiteID:           "s1",
			PrimaryHost:      "kilnea.com",
			BaseURL:          "https://kilnea.com",
			ConfigVersion:    1,
			PublicationSpace: "s1",
		},
		"shop.kilnea.com": {
			ProjectID:        "p1",
			SiteID:           "s2",
			PrimaryHost:      "shop.kilnea.com",
			BaseURL:          "https://shop.kilnea.com",
			ConfigVersion:    1,
			PublicationSpace: "s2",
		},
	})
	if !ok {
		t.Fatalf("expected Replace(gen=2) to succeed")
	}

	b, found := r.ResolveHost("kilnea.com:443")
	if !found || b.SiteID != "s1" {
		t.Fatalf("expected kilnea.com -> s1, got %+v (found=%v)", b, found)
	}

	// 旧代次 gen=1 禁止覆盖 gen=2。
	if r.Replace(1, map[string]projectdto.HostBinding{"evil.example": {SiteID: "sx"}}) {
		t.Fatalf("stale generation must not overwrite newer snapshot")
	}
	if _, found := r.ResolveHost("kilnea.com"); !found {
		t.Fatalf("expected kilnea.com to remain intact after stale Replace")
	}

	// 撤销屏障立即封禁受影响域名，不影响其他站点。
	r.Revoke("kilnea.com")
	if _, found := r.ResolveHost("kilnea.com"); found {
		t.Fatalf("revoked host must be blocked immediately")
	}
	if b2, found := r.ResolveHost("shop.kilnea.com"); !found || b2.SiteID != "s2" {
		t.Fatalf("unrelated host should remain accessible, got %+v (found=%v)", b2, found)
	}

	// 解除封禁后恢复。
	r.Unrevoke("kilnea.com")
	if _, found := r.ResolveHost("kilnea.com"); !found {
		t.Fatalf("expected host to resolve after Unrevoke")
	}
}

func TestStripThemeSourceIDs(t *testing.T) {
	raw := json.RawMessage(`{"themeId":"abc","theme_id":"def","mobileToolbar":{"enabled":"on"},"colors":{"primary":"#000"}}`)
	got, err := stripThemeSourceIDs(raw)
	if err != nil {
		t.Fatalf("stripThemeSourceIDs failed: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, exists := m["themeId"]; exists {
		t.Fatalf("themeId must be stripped")
	}
	if _, exists := m["theme_id"]; exists {
		t.Fatalf("theme_id must be stripped")
	}
	if _, exists := m["mobileToolbar"]; exists {
		t.Fatalf("mobileToolbar must be stripped (not skin appearance)")
	}
	if _, exists := m["colors"]; !exists {
		t.Fatalf("colors must be preserved")
	}
}

func TestHostRegistryOlderLoadCannotLiftRevoke(t *testing.T) {
	const host = "old.example.org"
	r := NewHostRegistry()
	entries := map[string]projectdto.HostBinding{host: {SiteID: "old"}}
	r.Replace(0, entries)
	ctx := context.Background()
	if err := r.Reload(ctx, func(context.Context) (map[string]projectdto.HostBinding, error) {
		r.Revoke(host)
		r.finishRevocation(true, host)
		return entries, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.ResolveHost(host); ok {
		t.Fatal("变更之前开始的刷新不得解除屏障")
	}
	r.Revoke(host)
	if err := r.Reload(ctx, func(context.Context) (map[string]projectdto.HostBinding, error) {
		return map[string]projectdto.HostBinding{host: {SiteID: "new"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.ResolveHost(host); ok {
		t.Fatal("新事务仍持有撤销屏障")
	}
	r.Unrevoke(host)
	if b, ok := r.ResolveHost(host); !ok || b.SiteID != "new" {
		t.Fatal("回滚后应只解析到新站点")
	}
}

func TestSiteStateActions(t *testing.T) {
	for _, tc := range []struct {
		status                                                  string
		defaultSite, activate, disable, setDefault, deleteDraft bool
	}{
		{"draft", false, true, false, true, true},
		{"draft", true, true, false, false, false},
		{"active", true, false, false, false, false},
		{"active", false, false, true, true, false},
		{"disabled", false, true, false, true, false},
	} {
		site := toSiteResp(&projectmodel.SiteEntity{Status: tc.status, IsDefault: tc.defaultSite}, nil)
		if site.CanActivate != tc.activate || site.CanDisable != tc.disable || site.CanSetDefault != tc.setDefault || site.CanDeleteDraft != tc.deleteDraft {
			t.Errorf("站点状态 %s，默认 %v，启用/停用/设默认/删草稿资格为 %v/%v/%v/%v", tc.status, tc.defaultSite, site.CanActivate, site.CanDisable, site.CanSetDefault, site.CanDeleteDraft)
		}
	}
}

func TestDomainVerificationRequired(t *testing.T) {
	for _, tc := range []struct {
		status, state, token string
		want                 bool
	}{
		{"pending", "pending", "token", true}, {"pending", "retry", "token", true}, {"verified", "applied", "token", false}, {"pending", "revoked", "token", false}, {"disabled", "pending", "token", false}, {"pending", "pending", "", false},
	} {
		if got := domainNeedsVerification(tc.status, tc.state, tc.token); got != tc.want {
			t.Errorf("域名验证条件 %+v 实际 %t", tc, got)
		}
	}
}
