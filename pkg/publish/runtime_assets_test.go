package publish

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const runtimeTestSource = "window.runtimeTest=true;"

func TestRuntimeAssetReuseAndRecovery(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	if url, err := EnsureRuntimeAsset(""); err != nil || url != "" {
		t.Fatalf("空脚本: %q %v", url, err)
	}
	if _, err := os.Stat(SharedAssetRoot()); !os.IsNotExist(err) {
		t.Fatal("空脚本不应创建资产目录")
	}
	url, err := EnsureRuntimeAsset(runtimeTestSource)
	if err != nil || url != RuntimeScriptURL(runtimeTestSource) {
		t.Fatalf("内容寻址不一致: %q %v", url, err)
	}
	base := filepath.Join(SharedAssetRoot(), url)
	for _, suffix := range []string{"", ".gz", ".br"} {
		t.Run("校验和补齐"+suffix, func(t *testing.T) {
			path := base + suffix
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := EnsureRuntimeAsset(runtimeTestSource); err != nil || got != url {
				t.Fatalf("复用失败: %q %v", got, err)
			}
			if after, err := os.Stat(path); err != nil || !os.SameFile(before, after) {
				t.Fatal("不应覆盖既有资产")
			}
			wrong := []byte(strings.Repeat("x", len(runtimeTestSource)))
			switch suffix {
			case ".gz":
				wrong, err = GzipDeterministic(wrong)
			case ".br":
				wrong, err = BrotliDeterministic(wrong)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, wrong, 0o644); err != nil {
				t.Fatal(err)
			}
			if got, err := EnsureRuntimeAsset(runtimeTestSource); err == nil || got != "" {
				t.Fatal("不能复用内容不匹配的文件")
			}
			if err := os.WriteFile(path, data[:len(data)-1], 0o644); err != nil {
				t.Fatal(err)
			}
			if got, err := EnsureRuntimeAsset(runtimeTestSource); err == nil || got != "" {
				t.Fatal("不能复用截断文件")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if got, err := EnsureRuntimeAsset(runtimeTestSource); err != nil || got != url {
				t.Fatalf("补齐失败: %q %v", got, err)
			}
			if repaired, err := os.ReadFile(path); err != nil || string(repaired) != string(data) {
				t.Fatal("补齐文件与首次写入不一致")
			}
		})
	}
	if other, err := EnsureRuntimeAsset(runtimeTestSource + "//new"); err != nil || other == url {
		t.Fatal("内容改变必须更新地址")
	}
	if data, err := os.ReadFile(base); err != nil || string(data) != runtimeTestSource {
		t.Fatal("旧地址必须继续可用")
	}
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	if got, err := EnsureRuntimeAsset(runtimeTestSource); err != nil || got != url {
		t.Fatalf("新资产池写入失败: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(SharedAssetRoot(), url+".br")); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeAssetConcurrentPublish(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 6 {
		wg.Go(func() {
			<-start
			if url, err := EnsureRuntimeAsset(runtimeTestSource); err != nil || url != RuntimeScriptURL(runtimeTestSource) {
				t.Errorf("并发写入失败: %q %v", url, err)
			}
		})
	}
	close(start)
	wg.Wait()
	entries, err := os.ReadDir(filepath.Join(SharedAssetRoot(), RuntimeAssetURLDir))
	if err != nil || len(entries) != 3 {
		t.Fatalf("应仅保留三个文件: %v %v", entries, err)
	}
}
