package mailhttp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readMailTemplate(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "templates", "admin", "mail", name))
	if err != nil {
		t.Fatalf("读模板 %s 失败：%v", name, err)
	}
	return string(raw)
}

// 分群条件不能再退化成裸 JSON 文本域：抽屉里必须是构建器 + 提交载体 + 原始 JSON 兜底。
func TestSegmentDrawerHasConditionBuilder(t *testing.T) {
	src := readMailTemplate(t, "drawers/mail_segment_form.html")
	for _, want := range []string{
		// data-drawer-fragment 由 drawer_shell 的 drawerOpen 产出，抽屉文件本身不重复写。
		`{{yield drawerOpen(`,
		"data-seg-builder",
		"data-seg-tree",
		"data-seg-json",
		`name="condition_json"`,
		"data-seg-submit",
		"data-seg-add-leaf",
		"data-seg-add-group",
		"data-seg-labels",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("抽屉缺 %q", want)
		}
	}
	// 条件字段只有 hidden 载体提交，文本域是 data-seg-json（不进表单，避免提交两份）。
	if strings.Contains(src, `name="condition_json" rows=`) {
		t.Error("文本域不该再直接以 condition_json 提交")
	}
}

// 列表页：新建/编辑都走抽屉，行内表单移出表格（HTML 不允许 form 嵌在 td 里）。
func TestSegmentListUsesDrawersAndTableOutsideForms(t *testing.T) {
	src := readMailTemplate(t, "mail_segments.html")
	if !strings.Contains(src, "data-drawer-open") || !strings.Contains(src, `hx-target="#admin-drawer-body"`) {
		t.Error("分群新建/编辑入口应为抽屉按钮")
	}
	if !strings.Contains(src, `route("admin.mail.segmentsNew")`) ||
		!strings.Contains(src, `route("admin.mail.segmentsForm", "id", sg.ID)`) {
		t.Error("抽屉入口应指到分群新建 / 编辑片段路由")
	}
	if strings.Contains(src, `id="mail-seg-form"`) {
		t.Error("页面内不该再有常驻新建表单")
	}
	start := strings.Index(src, "tableHeadClose()")
	end := strings.Index(src, "tableClose()")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("分群列表应使用 tableHeadClose / tableClose 声明表格区")
	}
	tbody := src[start:end]
	if strings.Contains(tbody, "<form") {
		t.Error("表单不能出现在表格行区间里：解析器会提前闭合表格")
	}
	if !strings.Contains(src, `form="seg-del-{{sg.ID}}"`) {
		t.Error("删除按钮要用 form=<id> 关联表外的隐藏表单")
	}
}
