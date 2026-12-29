package publish

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/andybalholm/brotli"
)

func TestHTMLBrotliArtifact(t *testing.T) {
	html := bytes.Repeat([]byte("<main>可视化页面</main>"), 160)
	build := func() *Artifact {
		a, err := NewArtifact(html, &Manifest{SourceID: "sample", CanonicalPath: "/sample"})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a, b := build(), build()
	const name = "index.html.br"
	encoded := a.Entries[name]
	if len(encoded) == 0 || !bytes.Equal(encoded, b.Entries[name]) || a.Hash != b.Hash || a.Manifest.Files[name] != "" {
		t.Fatal("Brotli 派生字节不确定或错误参与内容哈希")
	}
	if decoded, err := io.ReadAll(brotli.NewReader(bytes.NewReader(encoded))); err != nil || !bytes.Equal(decoded, html) {
		t.Fatalf("Brotli 还原错误 %v", err)
	}
	store := &LocalStore{Root: t.TempDir()}
	loc, err := store.PutArtifact(a)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.GetArtifact(loc)
	if err != nil || !bytes.Equal(got.Entries[name], encoded) {
		t.Fatalf("缺少预压缩文件 %v", err)
	}
	base := filepath.Join(store.Root, loc.Key, name)
	if err := os.WriteFile(base, encoded[:len(encoded)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.VerifyArtifact(loc, a.Hash); err == nil {
		t.Fatal("损坏的 br 表示被接受")
	}
	if err := os.Remove(base); err != nil {
		t.Fatal(err)
	}
	if err := store.VerifyArtifact(loc, a.Hash); err == nil {
		t.Fatal("缺少 br 表示的新产物被接受")
	}
}

func TestHTMLGzipLegacyArtifact(t *testing.T) {
	html := bytes.Repeat([]byte("hello"), 320)
	m := Manifest{CanonicalPath: "/test", SourceID: "p", Files: map[string]string{"index.html": SHA256(html)}}
	meta, err := EncodeManifest(&m)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := GzipDeterministic(html)
	if err != nil {
		t.Fatal(err)
	}
	store := &LocalStore{Root: t.TempDir()}
	old := &Artifact{Manifest: m, Hash: artifactPayloadHash(meta, html), Entries: map[string][]byte{"index.html": html, "manifest.json": meta, "index.html.gz": gz}}
	loc, err := store.PutArtifact(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.VerifyArtifact(loc, old.Hash); err != nil {
		t.Fatal(err)
	}
	fresh, err := NewArtifact(html, &m)
	if err != nil || fresh.Hash == old.Hash {
		t.Fatalf("应创建独立的双编码产物 %v", err)
	}
}

func TestReservedHTMLEncodings(t *testing.T) {
	for _, name := range []string{"index.html.br", "index.html.gz", "./index.html.br", "dir/../index.html.gz"} {
		if _, err := NewArtifactWithEntries([]byte("html"), &Manifest{SourceID: "sample", CanonicalPath: "/sample"}, map[string][]byte{name: []byte("extra")}); err == nil {
			t.Errorf("允许额外文件覆盖派生编码 %s", name)
		}
	}
}
