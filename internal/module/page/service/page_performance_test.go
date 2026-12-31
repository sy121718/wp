package pageservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go_wp/pkg/pageaudit"
	"go_wp/pkg/publish"
)

func TestArtifactAuditRechecksResourcesBeforeActivation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "cover.png")
	if err := os.WriteFile(path, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &Service{performance: func(ctx context.Context, path string, html []byte) (pageaudit.Report, error) {
		return pageaudit.Inspect(ctx, pageaudit.Input{StorageRoot: root, Path: path, HTML: html})
	}}
	html := []byte(`<main><img src="/storage/cover.png"></main>`)
	a := &publish.Artifact{CanonicalPath: "/shop", Hash: "built", Entries: map[string][]byte{"index.html": html}}
	ctx := t.Context()
	report, err := s.inspectArtifact(ctx, a.CanonicalPath, html)
	if err != nil || !report.Passed || report.ResourceBytes != 5 || len(report.Issues) == 0 {
		t.Fatalf("本地资源存在，建议项应允许通过 %+v %v", report, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.requireArtifact(ctx, a); !errors.Is(err, ErrAuditAssets) {
		t.Fatalf("资源删除后仍使用旧的通过结果 %v", err)
	}
	report, err = s.inspectArtifact(ctx, a.CanonicalPath, html)
	if err != nil || report.Passed {
		t.Fatalf("未报告缺失资源 %+v %v", report, err)
	}
	report.Passed = true
	report.Issues = nil
	if err := s.requireArtifact(ctx, a); !errors.Is(err, ErrAuditAssets) {
		t.Fatalf("调用方改变了发布资格 %v", err)
	}
	if err := os.WriteFile(path, []byte("fixed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.requireArtifact(ctx, a); err != nil {
		t.Fatalf("修复后未能再次发布 %v", err)
	}
	a.Hash = ""
	if err := s.requireArtifact(ctx, a); !errors.Is(err, ErrPageAudit) {
		t.Fatalf("缺少产物哈希未拒绝 %v", err)
	}
}
