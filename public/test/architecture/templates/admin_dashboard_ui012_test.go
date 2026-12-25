package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDashboardListCardTitleIsNotAFilterBar(t *testing.T) {
	src, err := os.ReadFile(filepath.FromSlash("admin/dashboard.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(src)

	if strings.Contains(html, `class="filter-bar"`) {
		t.Error("dashboard 的列表卡标题行仍借 .filter-bar（那类名承诺的是筛选栏，本页没有筛选控件）")
	}
	if !strings.Contains(html, `class="card-header"`) {
		t.Error("列表卡标题行应改用 .card-header（与 admin/analytics.html 的列表卡标题同形）")
	}
}
