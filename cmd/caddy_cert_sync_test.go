package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/config"
	json "go_wp/pkg/jsonx"
)

func writeTestCertFile(t *testing.T, path string, cn string, dnsNames []string, notBefore, notAfter time.Time) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		DNSNames:     dnsNames,
		NotBefore:    notBefore,
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanCaddyCertsPicksFreshestAndSkipsBadFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(24 * time.Hour)
	newer := now.Add(90 * 24 * time.Hour)
	expired := now.Add(-24 * time.Hour)

	writeTestCertFile(t,
		filepath.Join(dir, "certificates", "zerossl", "shop.example.com", "shop.example.com.crt"),
		"shop.example.com", []string{"SHOP.EXAMPLE.COM", "www.shop.example.com"},
		now.Add(-time.Hour), older,
	)
	writeTestCertFile(t,
		filepath.Join(dir, "certificates", "letsencrypt", "shop.example.com", "shop.example.com.crt"),
		"shop.example.com", []string{"shop.example.com"},
		now.Add(-time.Hour), newer,
	)
	writeTestCertFile(t,
		filepath.Join(dir, "certificates", "letsencrypt", "old.example.com", "old.example.com.crt"),
		"old.example.com", []string{"old.example.com"},
		now.Add(-48*time.Hour), expired,
	)
	badPath := filepath.Join(dir, "certificates", "letsencrypt", "bad.example.com", "bad.example.com.crt")
	if err := os.MkdirAll(filepath.Dir(badPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badPath, []byte("not a pem"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := scanCaddyCerts(dir)
	if err != nil {
		t.Fatalf("scanCaddyCerts failed: %v", err)
	}
	if !got["shop.example.com"].Equal(newer) {
		t.Fatalf("shop.example.com expiry = %v, want %v", got["shop.example.com"], newer)
	}
	if !got["www.shop.example.com"].Equal(older) {
		t.Fatalf("www.shop.example.com expiry = %v, want %v", got["www.shop.example.com"], older)
	}
	if !got["old.example.com"].Equal(expired) {
		t.Fatalf("old.example.com expiry = %v, want %v", got["old.example.com"], expired)
	}
	if _, ok := got["bad.example.com"]; ok {
		t.Fatalf("malformed cert should be skipped")
	}
}

func TestScanCaddyCertsMissingDir(t *testing.T) {
	got, err := scanCaddyCerts(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("missing dir should not error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty map, got %v", got)
	}
}

func TestBuildCaddyConfigIncludesACMEEmail(t *testing.T) {
	if !config.CaddyBuiltIn {
		t.Skip("nocaddy build")
	}
	dir := t.TempDir()
	cfg, _, err := buildCaddyConfig(config.ServerConfig{
		Mode: "release",
		Caddy: config.CaddyConfig{
			Enabled:   true,
			HTTPPort:  80,
			HTTPSPort: 443,
			DataDir:   dir,
			Email:     "ops@example.com",
		},
	}, []string{"shop.example.com"}, 1)
	if err != nil {
		t.Fatalf("buildCaddyConfig failed: %v", err)
	}
	tlsRaw, ok := cfg.AppsRaw["tls"]
	if !ok {
		t.Fatalf("expected apps.tls when Caddy.Email is set")
	}
	if !strings.Contains(string(tlsRaw), `"ops@example.com"`) {
		t.Fatalf("expected ACME email in apps.tls, got %s", string(tlsRaw))
	}
	var parsed map[string]any
	if err := json.Unmarshal(tlsRaw, &parsed); err != nil {
		t.Fatalf("invalid tls json: %v", err)
	}
}
