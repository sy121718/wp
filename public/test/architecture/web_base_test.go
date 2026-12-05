package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pkg/web 是控制面 HTTP 底座（T56）：只用标准库 net/http，
// 既不引入第三方路由框架，也不在意 Gin 时代之后被别的包反向依赖。
//
// 这两条现在就该红：底座一旦 import gin 或 internal/**，
// 「去 Gin」的迁移就又绑回旧栈，而 internal 反向引用会让 pkg 失去通用性。
func TestWebBasePackageIsFrameworkFree(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "pkg", "web")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取 pkg/web 失败：%v", err)
	}
	seen := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		seen++
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("读取 %s 失败：%v", entry.Name(), err)
		}
		src := string(raw)
		if strings.Contains(src, "github.com/gin-gonic/gin") {
			t.Errorf("pkg/web/%s 不得依赖 gin：底座的存在意义就是替换它", entry.Name())
		}
		if strings.Contains(src, `"go_wp/internal/`) {
			t.Errorf("pkg/web/%s 不得 import internal/**：pkg 是通用基础设施", entry.Name())
		}
	}
	if seen == 0 {
		t.Fatal("pkg/web 下没有非测试 Go 文件，门禁形同虚设")
	}
}
