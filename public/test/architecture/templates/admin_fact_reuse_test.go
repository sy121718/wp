package templates

import (
	"regexp"
	"strings"
	"testing"
)

// 根据真实消费者检查跨结果匹配和重复表单。保留按站点或词条不同的字段和确认语义。
func TestAdminResolvedFactsAndSharedActions(t *testing.T) {
	for _, tc := range []struct {
		path, pattern, reason string
	}{
		{"project/theme_settings", `\{\{\s*(?:matched\s*[:]?=\s*(true|false)|if\s+\w+\.ID\s*==\s*chosen)`, "结构绑定是否仍有效由候选分组时确定"},
		{"partials/publish_targets", `\bTargetSiteIDs\b`, "按站点查投放集合，避免逐站重扫 ID 列表"},
		{"system/components/grant_menu_tree", `\b(topDepth|curGroup)\b|\{\{\s*range[^}]*\.Rows`, "管理员与角色复用按根资源分组的授权事实"},
		{"system/i18n", `\b(foundLang|editLang)\s*:?=|\{\{\s*range[^}]*\.Cells`, "词条服务交付首个已有译文，单元格只遍历一次"},
	} {
		src := readTemplateFile(t, "admin/"+tc.path+".html")
		if regexp.MustCompile(tc.pattern).MatchString(src) {
			t.Errorf("%s %s", tc.path, tc.reason)
		}
	}
	panel := readTemplateFile(t, "admin/project/components/sites_panel.html")
	if _, rows, ok := strings.Cut(panel, "<table "); !ok || strings.Contains(rows, "<form ") {
		t.Error("站点操作按动作共用表单，提交按钮提供站点 ID")
	}
}
