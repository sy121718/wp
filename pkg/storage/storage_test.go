package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// RunDiskContract 是统一驱动契约：memory 与 local 都必须满足。
func RunDiskContract(t *testing.T, name string, newDisk func(t *testing.T) Disk) {
	t.Run(name, func(t *testing.T) {
		ctx := context.Background()
		disk := newDisk(t)

		object, err := disk.Put(ctx, "a/b/c.txt", strings.NewReader("hello"), 5)
		if err != nil {
			t.Fatalf("Put: %v", err)
		}
		if object.Size != 5 || object.Key != "a/b/c.txt" {
			t.Fatalf("Put 返回元数据不符: %+v", object)
		}

		exists, err := disk.Exists(ctx, "a/b/c.txt")
		if err != nil || !exists {
			t.Fatalf("Exists 应为 true: exists=%v err=%v", exists, err)
		}
		reader, err := disk.Get(ctx, "a/b/c.txt")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		data, _ := io.ReadAll(reader)
		_ = reader.Close()
		if string(data) != "hello" {
			t.Fatalf("Get 内容不符: %q", data)
		}

		stat, err := disk.Stat(ctx, "a/b/c.txt")
		if err != nil || stat.Size != 5 {
			t.Fatalf("Stat 不符: %+v err=%v", stat, err)
		}

		// 覆盖写。
		if _, err := disk.Put(ctx, "a/b/c.txt", strings.NewReader("hi"), 2); err != nil {
			t.Fatalf("覆盖 Put: %v", err)
		}
		reader, _ = disk.Get(ctx, "a/b/c.txt")
		data, _ = io.ReadAll(reader)
		_ = reader.Close()
		if string(data) != "hi" {
			t.Fatalf("覆盖后内容不符: %q", data)
		}

		if err := disk.Delete(ctx, "a/b/c.txt"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if exists, _ := disk.Exists(ctx, "a/b/c.txt"); exists {
			t.Fatal("删除后不应存在")
		}
		if err := disk.Delete(ctx, "a/b/c.txt"); err != nil {
			t.Fatalf("重复删除应幂等: %v", err)
		}
		if _, err := disk.Get(ctx, "a/b/c.txt"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("不存在应返回 ErrNotFound, got=%v", err)
		}

		// 非法 key 统一拒绝。
		for _, bad := range []string{"", "/abs", "../etc/passwd", "a/../../b", `a\b`, "a:b", "a//b"} {
			if _, err := disk.Put(ctx, bad, strings.NewReader("x"), 1); !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("非法 key %q 应拒绝, got=%v", bad, err)
			}
		}

		// 大小声明不符要报错。
		if _, err := disk.Put(ctx, "size.txt", strings.NewReader("abc"), 9); err == nil {
			t.Fatal("声明大小与实际不符应报错")
		}
	})
}

// TestMemoryDiskContract 内存驱动契约。
func TestMemoryDiskContract(t *testing.T) {
	RunDiskContract(t, "memory", func(*testing.T) Disk { return NewMemory() })
}

// TestLocalDiskContract 本地驱动契约。
func TestLocalDiskContract(t *testing.T) {
	RunDiskContract(t, "local", func(t *testing.T) Disk {
		disk, err := NewLocal(t.TempDir())
		if err != nil {
			t.Fatalf("NewLocal: %v", err)
		}
		t.Cleanup(func() { _ = disk.Close() })
		return disk
	})
}

// TestLocalRejectsSymlinkEscape 指向根目录外的符号链接读写删全部被拒。
func TestLocalRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatalf("准备外部文件: %v", err)
	}

	disk, err := NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	defer func() { _ = disk.Close() }()

	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}

	ctx := context.Background()
	if _, err := disk.Get(ctx, "escape/secret.txt"); !errors.Is(err, ErrEscape) {
		t.Fatalf("读符号链接逃逸应被拒, got=%v", err)
	}
	// 写入路径不存在时由 os.Root 在内核层拒绝（错误类型不是 ErrEscape，但同样不落盘）。
	if _, err := disk.Put(ctx, "escape/new.txt", strings.NewReader("x"), 1); err == nil {
		t.Fatal("写符号链接逃逸应被拒")
	}
	if err := disk.Delete(ctx, "escape/secret.txt"); !errors.Is(err, ErrEscape) {
		t.Fatalf("删符号链接逃逸应被拒, got=%v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); err == nil {
		t.Fatal("被拒的写入不应落到根目录外")
	}
}

// TestLocalRejectsTraversalToOutside 纯路径穿越（未越界文件系统层）也被拒。
func TestLocalRejectsTraversalToOutside(t *testing.T) {
	disk, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	defer func() { _ = disk.Close() }()

	ctx := context.Background()
	for _, key := range []string{"../outside.txt", "a/../../outside.txt", "/tmp/outside.txt"} {
		if _, err := disk.Put(ctx, key, strings.NewReader("x"), 1); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("key %q 应被 ValidateKey 拒绝, got=%v", key, err)
		}
	}
}

// TestSignedURLCapabilities 能力声明与不支持时的 ErrUnsupported。
func TestSignedURLCapabilities(t *testing.T) {
	ctx := context.Background()

	local, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	defer func() { _ = local.Close() }()
	if local.Capabilities().SupportsSignedURL {
		t.Fatal("local 不应声明支持签名 URL")
	}
	if _, err := local.SignedURL(ctx, "a.txt", time.Minute); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("local 应返回 ErrUnsupported, got=%v", err)
	}

	memory := NewMemory()
	if !memory.Capabilities().SupportsSignedURL {
		t.Fatal("memory 默认应声明支持签名 URL")
	}
	url, err := memory.SignedURL(ctx, "a.txt", time.Minute)
	if err != nil || !strings.HasPrefix(url, "memory://a.txt") {
		t.Fatalf("签名 URL 不符: %q err=%v", url, err)
	}

	disabled := NewMemory().WithSignedURL(false)
	if _, err := disabled.SignedURL(ctx, "a.txt", time.Minute); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("关闭能力后应返回 ErrUnsupported, got=%v", err)
	}
}

// TestValidateKeyAcceptsLogicalKeys 合法 key 的规范化结果。
func TestValidateKeyAcceptsLogicalKeys(t *testing.T) {
	for _, key := range []string{"a.txt", "a/b/c.png", "nested/中文.md", "./a/b.txt"} {
		if _, err := ValidateKey(key); err != nil {
			t.Fatalf("合法 key %q 被拒: %v", key, err)
		}
	}
	clean, err := ValidateKey("./a/b.txt")
	if err != nil || clean != "a/b.txt" {
		t.Fatalf("规范化不符: %q err=%v", clean, err)
	}
	// 显式拒绝 ".." 段，而不是靠 Clean 静默归一。
	if _, err := ValidateKey("a/../b.txt"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("含 .. 段应被拒, got=%v", err)
	}
}

// TestManagerResolvesDisks 多磁盘管理器按名取盘。
func TestManagerResolvesDisks(t *testing.T) {
	manager := NewManager("local")
	manager.Add("local", NewMemory())
	manager.Add("cdn", NewMemory())

	disk, err := manager.Disk("")
	if err != nil || disk == nil {
		t.Fatalf("默认磁盘应可解析: %v", err)
	}
	if _, err := manager.Disk("nope"); err == nil {
		t.Fatal("未注册磁盘应报错")
	}
	if len(manager.Names()) != 2 {
		t.Fatalf("应注册 2 个磁盘, got=%v", manager.Names())
	}
}

// TestConcurrentPutGetIsRaceFree 并发读写无竞态。
func TestConcurrentPutGetIsRaceFree(t *testing.T) {
	disk := NewMemory()
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := "k/" + string(rune('a'+i%26)) + ".txt"
			if _, err := disk.Put(ctx, key, bytes.NewReader([]byte("v")), 1); err != nil {
				t.Errorf("Put: %v", err)
				return
			}
			if reader, err := disk.Get(ctx, key); err == nil {
				_, _ = io.Copy(io.Discard, reader)
				_ = reader.Close()
			}
		}(i)
	}
	wg.Wait()
}
