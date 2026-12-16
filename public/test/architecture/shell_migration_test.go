package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLegacyShellPackagesStayRetired 锁住 internal/shell、internal/backref 退役后的终局：
// 目录不得复活，不得重新 import，模板/样式不得出现 meta refresh 或旧 jump-page 跳转页。
func TestLegacyShellPackagesStayRetired(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"internal/shell", "internal/backref"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Fatalf("旧包目录仍在：%s —— 它已在终局删除，不得恢复", rel)
		}
	}
	importRe := regexp.MustCompile(`"go_wp/internal/(shell|backref)"`)
	refreshRe := regexp.MustCompile(`(?i)http-equiv=["']?refresh`)
	jumpRe := regexp.MustCompile(`jump-page|jump-[a-z]`)
	for _, walkRoot := range []string{"internal", "pkg", "public"} {
		err := filepath.WalkDir(filepath.Join(root, walkRoot), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skipArchScanDir(d.Name()) || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			body, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			text := string(body)
			switch ext {
			case ".go":
				if importRe.MatchString(text) {
					t.Errorf("%s 重新 import 了已删除的旧包", path)
				}
			case ".html", ".jet":
				if refreshRe.MatchString(text) {
					t.Errorf("%s 出现 meta refresh 整页跳转", path)
				}
				if jumpRe.MatchString(text) {
					t.Errorf("%s 出现旧整页跳转页标记 jump-page", path)
				}
			case ".css":
				if jumpRe.MatchString(text) {
					t.Errorf("%s 出现旧整页跳转页样式 jump-page", path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", walkRoot, err)
		}
	}
	for _, rel := range []string{"pkg/web/safepath/backpath.go", "pkg/web/safepath/safepath.go"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("安全回跳解析正式属主缺失：%s", rel)
		}
	}
	found := false
	_ = filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, rerr := os.ReadFile(path)
		if rerr == nil && strings.Contains(string(body), "safepath.FromRequest") {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("没有生产消费者使用 safepath.FromRequest —— 回跳解析被误删")
	}
}
