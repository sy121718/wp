package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestComponentRecursiveIncludesUseWrapper(t *testing.T) {
	roots := []string{"../../pkg/builder/components", "../builder/extensions"}
	dynamic := regexp.MustCompile(`include\s+[A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*`)
	found := 0
	for _, root := range roots {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".html") {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range dynamic.FindAllString(string(body), -1) {
				found++
				t.Errorf("%s 仍直接 include 动态模板（应经 _nodewrap）: %s", path, match)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s: %v", root, err)
		}
	}
	if found != 0 {
		t.Fatalf("仍有 %d 处绕过统一包装", found)
	}
}
