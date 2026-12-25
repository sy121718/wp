// site-backfill-gz 为缺少 .gz 的历史产物补预压缩文件。
//
// 为什么需要：预压缩是后来才加的，之前的产物只有 index.html。它们仍能正常访问
// （运行时 gzip 兜底），但每个请求都要现压一次 —— 这是纯 CPU 浪费。
// 本命令一次性补齐，之后新产物由发布流程自己生成 .gz。
//
// 用法：
//
//	go run ./cmd/site-backfill-gz            # 只报告
//	go run ./cmd/site-backfill-gz -apply     # 实际写入
//
// 只处理访问面正在使用的产物（active 软链指向的目录），不碰历史归档。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	publish "go_wp/pkg/publish"
)

func main() {
	apply := flag.Bool("apply", false, "实际写入 .gz（默认只报告）")
	flag.Parse()

	root := publish.ActiveRoot()
	sorted, walkErr := collectActiveArtifactDirs(root)
	if walkErr != nil {
		fail(fmt.Errorf("遍历站点根 %s: %w", root, walkErr))
	}

	missing, written, skipped, bytes := 0, 0, 0, 0
	for _, dir := range sorted {
		html := filepath.Join(dir, "index.html")
		data, rerr := os.ReadFile(html)
		if rerr != nil {
			skipped++
			continue
		}
		gzPath := html + publish.PrecompressedSuffix
		if _, serr := os.Stat(gzPath); serr == nil {
			continue
		}
		missing++
		bytes += len(data)
		if !*apply {
			fmt.Printf("缺 .gz  %s（%d B）\n", shortDirName(dir), len(data))
			continue
		}
		if !publish.IsPrecompressible("index.html", len(data)) {
			skipped++
			continue
		}
		gz, gerr := publish.GzipDeterministic(data)
		if gerr != nil {
			fail(fmt.Errorf("压缩 %s: %w", html, gerr))
		}
		if werr := writeFileAtomic(gzPath, gz, 0o644); werr != nil {
			fail(fmt.Errorf("写入 %s: %w", gzPath, werr))
		}
		written++
	}

	mode := "只报告"
	if *apply {
		mode = "已写入"
	}
	fmt.Printf("\n%s：活跃产物 %d 个，缺 .gz %d 个（原始 %.1f MB）",
		mode, len(sorted), missing, float64(bytes)/1024/1024)
	if *apply {
		fmt.Printf("，已补 %d 个", written)
	}
	if skipped > 0 {
		fmt.Printf("，跳过 %d 个", skipped)
	}
	fmt.Println()
	if !*apply && missing > 0 {
		fmt.Println("加 -apply 实际写入")
	}
}

// collectActiveArtifactDirs 递归收集 active 软链指向的真实产物目录并去重排序。
// 兼容绝对软链与相对软链（/en/about 等多级路径同样纳入）。
func collectActiveArtifactDirs(root string) ([]string, error) {
	dirs := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		target, rerr := os.Readlink(path)
		if rerr != nil {
			return nil
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		dirs[filepath.Clean(target)] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	sorted := make([]string, 0, len(dirs))
	for d := range dirs {
		sorted = append(sorted, d)
	}
	sort.Strings(sorted)
	return sorted, nil
}

func shortDirName(dir string) string {
	base := filepath.Base(dir)
	if len(base) > 12 {
		return base[:12]
	}
	return base
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gz-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "site-backfill-gz: %v\n", strings.TrimSpace(err.Error()))
	os.Exit(1)
}
