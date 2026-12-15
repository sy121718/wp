package unit

import (
	"context"
	publish "go_wp/pkg/publish"
	"strings"
	"testing"
)

func buildWithLang(t *testing.T, p *publish.Publisher, store *publish.LocalStore, lang, path string) (string, *publish.Artifact) {
	t.Helper()
	ctx := context.Background()
	a, err := p.CompileArtifact(ctx, publish.BuildInput{PageID: "page-1", Lang: lang, Path: path, DocJSON: []byte(docV2)})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	got, err := store.GetArtifact(publish.ArtifactLocator(a.Hash))
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	return a.Hash, got
}

func TestPublisherLangDimension(t *testing.T) {
	p, store, _, _ := newPublisherEnv(t)
	zhHash, zhArt := buildWithLang(t, p, store, "zh-CN", "/zh-CN/about")

	enHash, enArt := buildWithLang(t, p, store, "en-US", "/en-US/about")
	if zhHash == enHash {
		t.Fatal("不同语言产物 hash 不应相同（lang 必须进 Manifest）")
	}

	if zhArt.Manifest.Lang != "zh-CN" || zhArt.CanonicalPath != "/zh-CN/about" {
		t.Fatalf("zh-CN 产物 Manifest 错误: lang=%q path=%q", zhArt.Manifest.Lang, zhArt.CanonicalPath)
	}
	if enArt.Manifest.Lang != "en-US" || enArt.CanonicalPath != "/en-US/about" {
		t.Fatalf("en-US 产物 Manifest 错误: lang=%q path=%q", enArt.Manifest.Lang, enArt.CanonicalPath)
	}

	if !strings.Contains(string(enArt.Entries["manifest.json"]), "\"lang\":\"en-US\"") {
		t.Fatalf("manifest.json 未包含 lang 字段: %s", enArt.Entries["manifest.json"])
	}
}

func TestPublisherDeterminismSameLang(t *testing.T) {
	p, store, _, _ := newPublisherEnv(t)
	firstHash, firstArt := buildWithLang(t, p, store, "zh-CN", "/zh-CN/about")

	secondHash, secondArt := buildWithLang(t, p, store, "zh-CN", "/zh-CN/about")
	if firstHash != secondHash {
		t.Fatalf("同输入两次构建 hash 不一致: %s vs %s", firstHash, secondHash)
	}
	if string(firstArt.Entries["index.html"]) != string(secondArt.Entries["index.html"]) {
		t.Fatal("同输入两次构建 index.html 字节不一致")
	}
	if string(firstArt.Entries["manifest.json"]) != string(secondArt.Entries["manifest.json"]) {
		t.Fatal("同输入两次构建 manifest.json 字节不一致")
	}
}

func TestPublisherI18nDependency(t *testing.T) {
	p, store, _, _ := newPublisherEnv(t, publish.WithDependencies(
		func(context.Context, publish.BuildInput) []publish.Dependency {
			return []publish.Dependency{publish.I18NDependency("i18n-rev-7")}
		}))
	built, err := p.CompileArtifact(context.Background(), publish.BuildInput{
		PageID: "page-1", Lang: "zh-CN", Path: "/zh-CN/about", DocJSON: []byte(docV2),
	})
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	a, err := store.GetArtifact(publish.ArtifactLocator(built.Hash))
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	if len(a.Manifest.Dependencies) != 1 {
		t.Fatalf("依赖条目数错误: %+v", a.Manifest.Dependencies)
	}
	d := a.Manifest.Dependencies[0]
	if d.Kind != publish.DependencyKindI18N || d.Key != publish.I18NDependencyKey || d.Revision != "i18n-rev-7" {
		t.Fatalf("i18n 依赖条目错误: %+v", d)
	}
}
