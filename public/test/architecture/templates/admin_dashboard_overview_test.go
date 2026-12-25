package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminDashboardFormActionMatchesRoute(t *testing.T) {
	src, err := os.ReadFile(filepath.FromSlash("admin/dashboard.html"))
	if err != nil {
		t.Fatalf("读取模板失败：%v", err)
	}
	src0 := src
	if !strings.Contains(string(src0), `action="/admin"`) {
		t.Error(`筛选条的 formAction 应为 "/admin"（仪表盘的真实路由）`)
	}

	if strings.Contains(string(src0), `"/admin/dashboard`) {
		t.Error(`模板里不该把 /admin/dashboard 写进属性值：那条路由不存在（点下去 404，页面不报错）`)
	}
}
