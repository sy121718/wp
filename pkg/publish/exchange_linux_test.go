package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

func switchFixture(t testing.TB) (*LocalPublicationStore, Locator, Locator) {
	t.Helper()
	root := t.TempDir()
	makeTarget := func(name string) Locator {
		loc := ArtifactLocator(name)
		dir := filepath.Join(root, loc.Key)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		return loc
	}
	return &LocalPublicationStore{ActiveRoot: filepath.Join(root, "public", "active")}, makeTarget("old"), makeTarget("new")
}

func TestAtomicDirectorySwitch(t *testing.T) {
	s, old, next := switchFixture(t)
	ctx := t.Context()
	if err := s.Switch(ctx, []PathChange{{Path: "/a", After: old}, {Path: "/en/b", After: old}, {Path: "/other", After: old}}); err != nil {
		t.Fatal(err)
	}
	read := func(path, want string) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(s.ActiveRoot, path)); err != nil || string(got) != want {
			t.Fatalf("%s=%s，预期 %s：%v", path, got, want, err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.ActiveRoot, "robots.txt"), []byte("site"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(s.ActiveRoot)
	if err != nil {
		t.Fatal(err)
	}
	// 第一项已经写入候选目录，第二项的产物不存在，旧树必须完整保留。
	changes := []PathChange{{Path: "/a", Before: old}, {Path: "/en/b", Before: old, After: ArtifactLocator("missing")}}
	if err := s.Switch(ctx, changes); err == nil {
		t.Fatal("缺失的候选产物不能上线")
	}
	read("a/index.html", "old")
	read("en/b/index.html", "old")
	if info, err := os.Stat(s.ActiveRoot); err != nil || !os.SameFile(before, info) {
		t.Fatal("失败时不应切换目录")
	}
	for _, bad := range [][]PathChange{
		{{Path: "/", After: next}, {Path: "/index", After: next}},
		{{Path: "/a", Before: old}, {Path: "/a/nested", After: next}},
		{{Path: "/a", After: next}}, {{Path: "/robots.txt", After: next}},
	} {
		if err := s.Switch(ctx, bad); err == nil {
			t.Fatalf("应拒绝冲突：%v", bad)
		}
	}
	changes[1].After = next
	// 模拟文件系统在最后一次交换才报告不支持，此时完整的候选树已写好。
	unsupported := errors.New("文件系统不支持交换")
	err = WithRootWrite(s.ActiveRoot, func() error {
		return s.switchLocked(ctx, s.ActiveRoot, changes, func(stage, root string, exists bool) error {
			data, err := os.ReadFile(filepath.Join(stage, "en/b/index.html"))
			if err != nil || string(data) != "new" || !exists || root != s.ActiveRoot {
				t.Fatalf("交换前候选树不完整：%s %v", data, err)
			}
			read("a/index.html", "old")
			read("en/b/index.html", "old")
			return unsupported
		})
	})
	if !errors.Is(err, unsupported) {
		t.Fatalf("未报告交换失败：%v", err)
	}
	read("a/index.html", "old")
	read("en/b/index.html", "old")
	if err := s.Switch(ctx, changes); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(s.ActiveRoot)
	if err != nil || os.SameFile(before, after) {
		t.Fatal("应通过目录交换生效")
	}
	if _, err := os.Lstat(filepath.Join(s.ActiveRoot, "a")); !os.IsNotExist(err) {
		t.Fatal("下线入口仍在")
	}
	read("en/b/index.html", "new")
	read("other/index.html", "old")
	read("robots.txt", "site")
	// 模拟交换已成功但进程在清理退役目录前退出，重放不能交换回去。
	journal := filepath.Join(filepath.Dir(s.ActiveRoot), ".active.exchange")
	id := uuid.NewString()
	if err := os.Symlink(id, journal); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(journal+"-"+id, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Switch(ctx, changes); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(s.ActiveRoot); err != nil || !os.SameFile(after, info) {
		t.Fatal("重放重复切换了目录")
	}
	if _, err := os.Stat(journal + "-" + id); !os.IsNotExist(err) {
		t.Fatal("仍有退役目录")
	}
}

func TestAtomicSwitchSerializesWriters(t *testing.T) {
	s, old, next := switchFixture(t)
	if err := s.Activate("/a", old); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := WithRootWrite(s.ActiveRoot, func() error {
		return s.Switch(ctx, []PathChange{{Path: "/a", Before: old, After: next}})
	}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("根锁未生效或没有超时：%v", err)
	}
	start := make(chan struct{})
	done := make(chan error, 3)
	go func() { <-start; done <- s.Switch(t.Context(), []PathChange{{Path: "/a", Before: old, After: next}}) }()
	go func() { <-start; done <- s.Activate("/other", old) }()
	go func() {
		<-start
		done <- WithRootWrite(s.ActiveRoot, func() error { return SyncNotFoundPage(s.ActiveRoot, "404") })
	}()
	close(start)
	for range 3 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if state, err := s.Inspect("/other"); err != nil || state.Locator == nil || *state.Locator != old {
		t.Fatal("并发发布丢失")
	}
	if body, ok := ReadNotFoundPage(s.ActiveRoot); !ok || string(body) != "404" {
		t.Fatal("站点文件更新丢失")
	}
}

func BenchmarkAtomicSwitch(b *testing.B) {
	for _, n := range []int{10, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s, old, next := switchFixture(b)
			for i := range n {
				if err := s.Activate(fmt.Sprintf("/entry/%d", i), old); err != nil {
					b.Fatal(err)
				}
			}
			for b.Loop() {
				if err := s.Switch(b.Context(), []PathChange{{Path: "/entry/0", Before: old, After: next}, {Path: "/entry/1", Before: old, After: next}}); err != nil {
					b.Fatal(err)
				}
				old, next = next, old
			}
		})
	}
}

// TestAtomicSwitchAcrossProcesses 子进程独立打开同一访问根，父进程写入期间必须等待或超时。
func TestAtomicSwitchAcrossProcesses(t *testing.T) {
	const key = "WP_TEST_EXCHANGE_CHILD_ROOT"
	if root := os.Getenv(key); root != "" {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		fs := &LocalPublicationStore{ActiveRoot: root}
		if err := fs.Switch(ctx, []PathChange{{Path: "/a", Before: ArtifactLocator("old"), After: ArtifactLocator("new")}}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("独立进程未等待根锁：%v", err)
		}
		return
	}
	s, old, _ := switchFixture(t)
	if err := s.Activate("/a", old); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := WithRootWrite(s.ActiveRoot, func() error {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAtomicSwitchAcrossProcesses$")
		cmd.Env = append(os.Environ(), key+"="+s.ActiveRoot)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("子进程失败：%w %s", err, out)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
