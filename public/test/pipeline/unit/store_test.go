package unit

import (
	publish "go_wp/pkg/publish"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStorePutGetVerify(t *testing.T) {
	s := &publish.LocalStore{Root: t.TempDir()}
	a, err := publish.NewArtifact([]byte("<html>v1</html>"), baseManifest())
	if err != nil {
		t.Fatalf("构建产物失败: %v", err)
	}
	loc, err := s.PutArtifact(a)
	if err != nil {
		t.Fatalf("PutArtifact 失败: %v", err)
	}
	if got, err := s.GetArtifact(loc); err != nil {
		t.Fatalf("GetArtifact 失败: %v", err)
	} else if got.Hash != a.Hash || string(got.Entries["index.html"]) != "<html>v1</html>" {
		t.Errorf("读回的产物不一致: %+v", got)
	}
	if err := s.VerifyArtifact(loc, a.Hash); err != nil {
		t.Errorf("VerifyArtifact 失败: %v", err)
	}
	if err := s.VerifyArtifact(loc, "deadbeef"); err == nil {
		t.Error("错误 hash 校验应失败")
	}
}

func TestLocalStorePutIdempotent(t *testing.T) {
	root := t.TempDir()
	s := &publish.LocalStore{Root: root}
	a, _ := publish.NewArtifact([]byte("<html>v1</html>"), baseManifest())
	loc1, err := s.PutArtifact(a)
	if err != nil {
		t.Fatalf("PutArtifact 失败: %v", err)
	}
	loc2, err := s.PutArtifact(a)
	if err != nil {
		t.Fatalf("重复 PutArtifact 失败: %v", err)
	}
	if loc1 != loc2 {
		t.Errorf("幂等写入应返回相同定位器: %+v vs %+v", loc1, loc2)
	}

	data, err := os.ReadFile(filepath.Join(root, loc1.Key, "index.html"))
	if err != nil || string(data) != "<html>v1</html>" {
		t.Errorf("历史文件应保持不变: %v %q", err, data)
	}
}

func TestLocalStoreDeleteArtifact(t *testing.T) {
	s := &publish.LocalStore{Root: t.TempDir()}
	a, _ := publish.NewArtifact([]byte("<html>v1</html>"), baseManifest())
	loc, _ := s.PutArtifact(a)

	if err := s.DeleteArtifact(loc, "wrong-hash"); err == nil {
		t.Error("hash 不符删除应被拒绝")
	}
	if err := s.DeleteArtifact(loc, a.Hash); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if err := s.DeleteArtifact(loc, a.Hash); err != nil {
		t.Errorf("重复删除应幂等: %v", err)
	}
}

func TestLocalStoreRedirectRoundTrip(t *testing.T) {
	s := &publish.LocalStore{Root: t.TempDir()}
	r, _ := publish.NewRedirectArtifact("/new-url", 301)
	loc, err := s.PutRedirect(r)
	if err != nil {
		t.Fatalf("PutRedirect 失败: %v", err)
	}
	got, err := s.GetRedirect(loc)
	if err != nil {
		t.Fatalf("GetRedirect 失败: %v", err)
	}
	if got.Directive.TargetPath != "/new-url" || got.Directive.StatusCode != 301 || got.Hash != r.Hash {
		t.Errorf("读回重定向产物不一致: %+v", got)
	}
	if err := s.DeleteRedirect(loc, r.Hash); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if err := s.DeleteRedirect(loc, r.Hash); err != nil {
		t.Errorf("重复删除应幂等: %v", err)
	}
}

func TestLocalStoreDeleteObject(t *testing.T) {
	s := &publish.LocalStore{Root: t.TempDir()}
	a, _ := publish.NewArtifact([]byte("<html>x</html>"), baseManifest())
	loc, _ := s.PutArtifact(a)
	if err := s.DeleteArtifactObject(loc, "index.html"); err != nil {
		t.Fatalf("删除 index.html 失败: %v", err)
	}
	if err := s.DeleteArtifactObject(loc, "index.html"); err != nil {
		t.Errorf("重复删除应幂等: %v", err)
	}
	if err := s.DeleteArtifactObject(loc, "../escape"); err == nil {
		t.Error("路径穿越应被拒绝")
	}
}

func TestLocalStoreGetMissing(t *testing.T) {
	s := &publish.LocalStore{Root: t.TempDir()}
	if _, err := s.GetArtifact(publish.Locator{Provider: "local", Key: "artifacts/none"}); err == nil {
		t.Error("读取不存在产物应报错")
	}
}

func TestLocalStoreVerifiesExtraAndPrecompressedFiles(t *testing.T) {
	root := t.TempDir()
	s := &publish.LocalStore{Root: root}
	html := []byte("<html><body>" + strings.Repeat("hello world ", 200) + "</body></html>")
	extra := map[string][]byte{
		publish.GuardPageFileName: []byte("<html>guard</html>"),
		publish.GuardMetaFileName: []byte(`{"type":"password"}`),
	}
	a, err := publish.NewArtifactWithEntries(html, baseManifest(), extra)
	if err != nil {
		t.Fatalf("构造带附属文件产物失败: %v", err)
	}
	loc, err := s.PutArtifact(a)
	if err != nil {
		t.Fatalf("PutArtifact 失败: %v", err)
	}
	got, err := s.GetArtifact(loc)
	if err != nil {
		t.Fatalf("正常产物 GetArtifact 应成功: %v", err)
	}
	if string(got.Entries[publish.GuardPageFileName]) != string(extra[publish.GuardPageFileName]) {
		t.Fatalf("GetArtifact 未带回 %s", publish.GuardPageFileName)
	}

	dir := filepath.Join(root, filepath.FromSlash(loc.Key))
	// 1. 篡改 guard.html
	guardPath := filepath.Join(dir, publish.GuardPageFileName)
	if err := os.WriteFile(guardPath, []byte("<html>evil</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyArtifact(loc, a.Hash); err == nil {
		t.Fatal("guard.html 被篡改后 VerifyArtifact 必须失败")
	}
	if err := os.WriteFile(guardPath, extra[publish.GuardPageFileName], 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. 缺失 guard.json
	metaPath := filepath.Join(dir, publish.GuardMetaFileName)
	if err := os.Remove(metaPath); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetArtifact(loc); err == nil {
		t.Fatal("guard.json 缺失后 GetArtifact 必须失败")
	}
	if err := os.WriteFile(metaPath, extra[publish.GuardMetaFileName], 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. 篡改 index.html.gz
	gzPath := filepath.Join(dir, "index.html"+publish.PrecompressedSuffix)
	origGZ, err := os.ReadFile(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	badGZ, err := publish.GzipDeterministic([]byte("<html>tampered</html>"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gzPath, badGZ, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyArtifact(loc, a.Hash); err == nil {
		t.Fatal("index.html.gz 被篡改后 VerifyArtifact 必须失败")
	}

	// 4. 删除可预压缩 index.html 的 .gz
	if err := os.Remove(gzPath); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyArtifact(loc, a.Hash); err == nil {
		t.Fatal("可预压缩文件缺少 .gz 时 VerifyArtifact 必须失败")
	}
	if err := os.WriteFile(gzPath, origGZ, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyArtifact(loc, a.Hash); err != nil {
		t.Fatalf("恢复后 VerifyArtifact 应通过: %v", err)
	}
}

func TestListDiskArtifactHashesSkipsTempDirs(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "artifacts")
	for _, name := range []string{"abc123", "abc123.tmp-987654", "redirects"} {
		if err := os.MkdirAll(filepath.Join(base, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	hashes, err := publish.ListDiskArtifactHashes(root)
	if err != nil {
		t.Fatalf("ListDiskArtifactHashes 失败: %v", err)
	}
	if len(hashes) != 1 || hashes[0] != "abc123" {
		t.Fatalf("应只返回 [abc123]，实际 %v", hashes)
	}
}
