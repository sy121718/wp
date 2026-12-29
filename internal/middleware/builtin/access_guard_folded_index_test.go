package builtin

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// addFoldedTestEntry 在 root 下创建指向独立产物目录的软链条目，返回产物目录。
func addFoldedTestEntry(t *testing.T, root, entry string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "artifact")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建产物目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatalf("写产物失败: %v", err)
	}
	link := filepath.Join(root, filepath.FromSlash(entry))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatalf("建条目父目录失败: %v", err)
	}
	rel, err := filepath.Rel(filepath.Dir(link), dir)
	if err != nil {
		t.Fatalf("计算激活链接相对路径失败: %v", err)
	}
	if err := os.Symlink(rel, link); err != nil {
		t.Fatalf("建激活链接失败: %v", err)
	}
	return dir
}

func newFoldedTestRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "active")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("建激活目录失败: %v", err)
	}
	return root
}

func TestResolveEntryFoldedPreservesTraversalSemantics(t *testing.T) {
	root := newFoldedTestRoot(t)
	addFoldedTestEntry(t, root, "Blog")
	addFoldedTestEntry(t, root, "About")
	addFoldedTestEntry(t, root, "About-Us")
	addFoldedTestEntry(t, root, "Alpha")
	addFoldedTestEntry(t, root, "alpha")
	addFoldedTestEntry(t, root, "Docs/Sub")
	docsDir := addFoldedTestEntry(t, root, "Private")
	sub := filepath.Join(docsDir, "Sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("建子目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "index.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatalf("写子目录索引失败: %v", err)
	}

	cases := []struct {
		name  string
		clean string
		want  string
		ok    bool
	}{
		{"首段大小写折叠", "BLOG", "Blog", true},
		{"连字符条目不被更短条目吞掉", "ABOUT-US", "About-Us", true},
		{"后续片段保留请求大小写", "docs/Sub", "Docs/Sub", true},
		{"不把父页产物内的文件当作子入口", "private/Sub", "", false},
		{"显式 index.html 经软链条目命中", "blog/index.html", "Blog", true},
		{"非完整段前缀不命中", "blo", "", false},
		{"非完整段前缀不误配", "blogg", "", false},
		{"首段存在但子路径不存在", "blog/missing", "", false},
		{"折叠后多候选歧义不命中", "ALPHA", "", false},
		{"空路径不命中", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := resolveEntryFolded(root, tc.clean)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("resolveEntryFolded(%q) = (%q, %v)，期望 (%q, %v)", tc.clean, got, ok, tc.want, tc.ok)
			}
		})
	}

	// 根目录读取失败时 fail closed，且不得污染已建好的有效快照。
	if got, ok := resolveEntryFolded(filepath.Join(root, "missing-root"), "BLOG"); ok || got != "" {
		t.Fatalf("缺失 root 应 fail closed，实际 (%q, %v)", got, ok)
	}
	if got, ok := resolveEntryFolded(root, "BLOG"); !ok || got != "Blog" {
		t.Fatalf("失败重建后旧有效快照应仍可用，实际 (%q, %v)", got, ok)
	}
}

func TestActiveEntrySnapshotFoldedCandidates(t *testing.T) {
	root := newFoldedTestRoot(t)
	for _, name := range []string{"Alpha", "alpha", "Blog", "About", "About-Us", "a b"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatalf("建目录 %s 失败: %v", name, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读取目录失败: %v", err)
	}
	snap := newActiveEntrySnapshot(root, time.Now(), entries)

	cases := []struct {
		clean string
		want  []string
	}{
		{"ALPHA", []string{"Alpha", "alpha"}},
		{"BLOG/Post", []string{"Blog"}},
		{"about-us/x", []string{"About-Us"}},
		{"a b/child", []string{"a b"}},
		{"blo", nil},
		{"missing", nil},
		{"/blog", nil},
	}
	for _, tc := range cases {
		got := slices.Clone(snap.foldedCandidates(tc.clean))
		slices.Sort(got)
		want := slices.Clone(tc.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("foldedCandidates(%q) = %v，期望 %v", tc.clean, got, want)
		}
	}
}

func TestResolveEntryFoldedSnapshotTTLAndConcurrentReads(t *testing.T) {
	root := newFoldedTestRoot(t)
	addFoldedTestEntry(t, root, "Blog")
	if got, ok := resolveEntryFolded(root, "BLOG"); !ok || got != "Blog" {
		t.Fatalf("预热失败: (%q, %v)", got, ok)
	}

	addFoldedTestEntry(t, root, "Fresh")
	if _, ok := resolveEntryFolded(root, "FRESH"); ok {
		t.Fatal("TTL 内的新条目不应立即可见（应沿用旧快照）")
	}

	time.Sleep(activeEntryCacheTTL + 20*time.Millisecond)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers*2)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, ok := resolveEntryFolded(root, "fresh"); !ok || got != "Fresh" {
				errs <- fmt.Errorf("过期后并发重建未看到新条目: (%q, %v)", got, ok)
				return
			}
			for j := 0; j < 100; j++ {
				if got, ok := resolveEntryFolded(root, "blog/index.html"); !ok || got != "Blog" {
					errs <- fmt.Errorf("并发读折叠别名失败: (%q, %v)", got, ok)
					return
				}
				if got, ok := resolveEntryFolded(root, "ABOUT"); ok || got != "" {
					errs <- fmt.Errorf("不存在条目应未命中: (%q, %v)", got, ok)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestResolveEntryFoldedReadPathDoesNotWaitForRebuild(t *testing.T) {
	root := newFoldedTestRoot(t)
	addFoldedTestEntry(t, root, "Blog")
	if _, ok := resolveEntryFolded(root, "BLOG"); !ok {
		t.Fatal("预热查找失败")
	}

	activeEntryRebuildMu.Lock()
	locked := true
	defer func() {
		if locked {
			activeEntryRebuildMu.Unlock()
		}
	}()

	done := make(chan error, 1)
	go func() {
		got, ok := resolveEntryFolded(root, "BRAND-NEW")
		if got != "" || ok {
			done <- fmt.Errorf("缺失条目应未命中，实际 (%q, %v)", got, ok)
			return
		}
		done <- nil
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		activeEntryRebuildMu.Unlock()
		locked = false
		t.Fatal("TTL 内的索引查找不应等待重建锁")
	}
	activeEntryRebuildMu.Unlock()
	locked = false
}

func BenchmarkResolveEntryFoldedMiss(b *testing.B) {
	root := filepath.Join(b.TempDir(), "active")
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatalf("建激活目录失败: %v", err)
	}
	for i := 0; i < 4096; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("entry-%04d", i)), 0o755); err != nil {
			b.Fatalf("建条目目录失败: %v", err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := resolveEntryFolded(root, "not-found-entry"); ok {
			b.Fatal("缺失路径不应命中")
		}
	}
}
