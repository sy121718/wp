package unit

import (
	"context"
	publish "go_wp/pkg/publish"
	"testing"
)

type missCounter struct{ misses int64 }

func (m missCounter) Misses() int64 { return m.misses }

func buildWithUsage(t *testing.T, lang, path string, fn func(*publish.CompileUsage)) publish.Manifest {
	t.Helper()
	p, store, _, _ := newPublisherEnv(t, publish.WithCompile(func(ctx context.Context, in publish.BuildInput) ([]byte, error) {
		u := publish.CompileUsageFromContext(ctx)
		if u == nil {
			t.Fatal("构建口径必须把依赖线索收集器放进 ctx（装配层靠它把构建期事实带回内核）")
		}
		if fn != nil {
			fn(u)
		}
		return []byte("<!DOCTYPE html><html></html>"), nil
	}))
	built, err := p.CompileArtifact(context.Background(), publish.BuildInput{PageID: "page-1", Path: path, Lang: lang, DocJSON: []byte(docV1)})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	a, err := store.GetArtifact(publish.ArtifactLocator(built.Hash))
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	return a.Manifest
}

func TestManifestDirFollowsLocaleDirection(t *testing.T) {
	if m := buildWithUsage(t, "ar", "/ar/about", nil); m.Dir != "rtl" || m.Lang != "ar" {
		t.Fatalf("RTL 语言应记录 dir=rtl，实际 dir=%q lang=%q", m.Dir, m.Lang)
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		if m := buildWithUsage(t, lang, "/about", nil); m.Dir != "" {
			t.Fatalf("LTR 语言不应记录 dir（缺省即 LTR，写了会让全部存量产物换 hash），实际 %q", m.Dir)
		}
	}
}

func TestManifestSiteLangsRecordsFrozenTable(t *testing.T) {
	m := buildWithUsage(t, "ar", "/ar/about", func(u *publish.CompileUsage) {
		u.SetSiteLangs([]string{"zh-CN", "en-US", "ar"})
	})
	if len(m.SiteLangs) != 3 || m.SiteLangs[2] != "ar" {
		t.Fatalf("Manifest 应记录本次发布冻结的语言表，实际 %v", m.SiteLangs)
	}

	if m := buildWithUsage(t, "zh-CN", "/about", nil); m.SiteLangs != nil {
		t.Fatalf("未冻结时不应写 siteLangs，实际 %v", m.SiteLangs)
	}
}
