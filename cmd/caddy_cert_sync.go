package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go_wp/pkg/logger"
)

const caddyCertSyncInterval = 10 * time.Minute

func startCaddyCertSyncLoop(parent context.Context, syncFn func(context.Context) error) func() {
	if syncFn == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(caddyCertSyncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				func() {
					defer func() {
						if r := recover(); r != nil {
							logger.Scene("cert").With("panic", r).Error(nil, "Caddy 证书状态同步发生 panic")
						}
					}()
					if err := syncFn(ctx); err != nil {
						logger.Scene("cert").With("err", err).Warn("Caddy 证书状态同步失败")
					}
				}()
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// scanCaddyCerts 扫描内嵌 Caddy（CertMagic）file_system 存储目录下的 .crt 文件，
// 返回每个域名对应的最新证书到期时间（NotAfter，UTC）。目录不存在时返回空 map 且不报错。
func scanCaddyCerts(dataDir string) (map[string]time.Time, error) {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = "data/caddy"
	}
	certsRoot := filepath.Join(dir, "certificates")
	out := make(map[string]time.Time)

	err := filepath.WalkDir(certsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".crt") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		recordLeafCert(raw, out)
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	return out, nil
}

func recordLeafCert(pemBytes []byte, out map[string]time.Time) {
	rest := pemBytes
	for len(rest) > 0 {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || cert.IsCA {
			continue
		}
		exp := cert.NotAfter.UTC()
		names := make([]string, 0, len(cert.DNSNames)+1)
		names = append(names, cert.DNSNames...)
		if cn := strings.TrimSpace(cert.Subject.CommonName); cn != "" {
			names = append(names, cn)
		}
		for _, name := range names {
			norm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
			if norm == "" {
				continue
			}
			if prev, exists := out[norm]; !exists || exp.After(prev) {
				out[norm] = exp
			}
		}
		// 仅取链中第一张叶子证书。
		break
	}
}
