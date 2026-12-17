package builtin

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"go_wp/pkg/auth"
	"go_wp/pkg/builder"
	pub "go_wp/pkg/publish"
)

func writeGuardMetaForTest(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建守卫元数据测试目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, pub.GuardMetaFileName), []byte(body), 0o644); err != nil {
		t.Fatalf("写守卫元数据测试文件失败: %v", err)
	}
}

func TestGuardMetaCacheRepeatedReadsReuseParsedMeta(t *testing.T) {
	dir := t.TempDir()
	writeGuardMetaForTest(t, dir, `{"version":1,"type":"password","passwordHash":"h","fingerprint":"fp-a"}`)
	loads := 0
	c := newGuardMetaCache(8, func(d string) (*pub.GuardMeta, error) {
		loads++
		return pub.ReadGuardMeta(d)
	})

	first, err := c.read(dir)
	if err != nil || first == nil {
		t.Fatalf("首次读取守卫元数据失败: meta=%+v err=%v", first, err)
	}
	// 删掉磁盘上的 guard.json：再次读取仍成功且返回同一指针，说明没有重复读盘解析。
	if err := os.Remove(filepath.Join(dir, pub.GuardMetaFileName)); err != nil {
		t.Fatalf("删除 guard.json 失败: %v", err)
	}
	second, err := c.read(dir + string(os.PathSeparator))
	if err != nil || second == nil {
		t.Fatalf("缓存命中读取失败: meta=%+v err=%v", second, err)
	}
	if second != first {
		t.Fatal("缓存命中应返回同一 *GuardMeta（只读共享）")
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, gerr := c.read(dir)
			if gerr != nil || got != first {
				t.Errorf("并发命中应返回同一指针: meta=%p err=%v", got, gerr)
			}
		}()
	}
	wg.Wait()
	if loads != 1 {
		t.Fatalf("同一真实目录只应回源一次，实际 %d 次", loads)
	}
}

func TestGuardMetaCacheDoesNotCacheErrors(t *testing.T) {
	dir := t.TempDir()
	writeGuardMetaForTest(t, dir, `{"version":1}`)
	loads := 0
	c := newGuardMetaCache(8, func(d string) (*pub.GuardMeta, error) {
		loads++
		return pub.ReadGuardMeta(d)
	})

	for i := 0; i < 2; i++ {
		meta, err := c.read(dir)
		if err == nil || meta != nil {
			t.Fatalf("第 %d 次读取损坏元数据期望报错且 meta 为 nil，实际 meta=%+v err=%v", i+1, meta, err)
		}
	}
	if loads != 2 {
		t.Fatalf("错误不得写入缓存，期望回源 2 次，实际 %d 次", loads)
	}
	if c.entries.Len() != 0 {
		t.Fatalf("错误不得写入缓存，实际缓存条目 %d", c.entries.Len())
	}

	writeGuardMetaForTest(t, dir, `{"version":1,"type":"password","passwordHash":"h","fingerprint":"fp-fixed"}`)
	meta, err := c.read(dir)
	if err != nil || meta == nil || meta.Fingerprint != "fp-fixed" {
		t.Fatalf("修复元数据后应读取成功: meta=%+v err=%v", meta, err)
	}
	if loads != 3 {
		t.Fatalf("修复后应重新回源读盘，期望 3 次，实际 %d 次", loads)
	}
}

func TestGuardMetaCacheKeysByResolvedDir(t *testing.T) {
	dirA, dirB, dirPublic := t.TempDir(), t.TempDir(), t.TempDir()
	writeGuardMetaForTest(t, dirA, `{"version":1,"type":"password","passwordHash":"h","fingerprint":"fp-a"}`)
	writeGuardMetaForTest(t, dirB, `{"version":1,"type":"members","fingerprint":"fp-b"}`)
	loads := map[string]int{}
	c := newGuardMetaCache(8, func(d string) (*pub.GuardMeta, error) {
		loads[d]++
		return pub.ReadGuardMeta(d)
	})

	a, err := c.read(dirA)
	if err != nil || a == nil || a.Fingerprint != "fp-a" {
		t.Fatalf("目录 A 元数据不符: meta=%+v err=%v", a, err)
	}
	b, err := c.read(dirB)
	if err != nil || b == nil || b.Fingerprint != "fp-b" || b.Type != builder.AccessMembers {
		t.Fatalf("目录 B 元数据不符: meta=%+v err=%v", b, err)
	}
	if a == b {
		t.Fatal("不同目录不得共享同一 *GuardMeta")
	}

	// 没有 guard.json 的目录是公开页面（nil, nil），同样缓存但不与其它目录混淆。
	for i := 0; i < 2; i++ {
		m, rerr := c.read(dirPublic)
		if rerr != nil || m != nil {
			t.Fatalf("无守卫目录第 %d 次读取期望 (nil, nil)，实际 meta=%+v err=%v", i+1, m, rerr)
		}
	}
	for _, dir := range []string{dirA, dirB, dirPublic} {
		if got := loads[filepath.Clean(dir)]; got != 1 {
			t.Fatalf("目录 %s 期望回源 1 次，实际 %d 次（%v）", dir, got, loads)
		}
	}
}

func TestAccessGuardMiddlewareReusesCachedGuardMeta(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatalf("初始化会话密钥失败: %v", err)
	}
	newGuardTestSite(t, map[string]guardTestEntry{
		"about": {HTML: "<html><body>SECRET-ABOUT</body></html>", Access: passwordGuard(t, "s3cret")},
	})
	r := newGuardTestRouter()

	if rec := guardGet(r, "/about"); rec.Code != http.StatusForbidden {
		t.Fatalf("首次请求期望 403，实际 %d", rec.Code)
	}
	target, err := os.Readlink(filepath.Join(pub.ActiveRoot(), "about"))
	if err != nil {
		t.Fatalf("读取激活链接失败: %v", err)
	}
	dir := filepath.Clean(filepath.Join(pub.ActiveRoot(), target))
	if err := os.Remove(filepath.Join(dir, pub.GuardMetaFileName)); err != nil {
		t.Fatalf("移除 guard.json 失败: %v", err)
	}
	if rec := guardGet(r, "/about"); rec.Code != http.StatusForbidden {
		t.Fatalf("重复请求应命中缓存继续 403，实际 %d（若为 200 说明又读了盘）", rec.Code)
	}
}
