package templates

import (
	"strings"
	"testing"

	"go_wp/pkg/view"
)

func TestUserReceiptMailStatus(t *testing.T) {
	set := newAdminTestSet()
	for _, tc := range []struct {
		name          string
		facts         map[string]any
		attr, message string
	}{
		{"普通操作", map[string]any{}, "", "操作成功"},
		{"注册未发送", map[string]any{"MailQueued": false}, `data-user-mail-queued="false"`, "暂未发送"},
		{"注册已入队", map[string]any{"MailQueued": true}, `data-user-mail-queued="true"`, "已加入发送队列"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := render(t, set, "site/user_receipt.html", tc.facts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "data-user-mail-queued") != (tc.attr != "") || !strings.Contains(out, tc.attr) || !strings.Contains(out, tc.message) {
				t.Fatalf("邮件回执与操作结果不符：%s", out)
			}
		})
	}
}

func TestAdminShellEmptyProfileAndMissingCommandData(t *testing.T) {
	data := adminShellData()
	data["CurrentUser"] = view.CurrentUser{}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `data-popover-trigger`) || !strings.Contains(out, `id="admin-command-data">[]</script>`) {
		t.Fatal("用户资料为空时应保留个人菜单，缺少导航数据时应输出空数组")
	}
}

func TestLocaleRowsMissingCollection(t *testing.T) {
	out, err := render(t, newAdminTestSet(), "admin/partials/locale_rows.html", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, localeRowsEmptyText) || strings.Contains(out, `class="locale-row"`) {
		t.Fatalf("缺少语言清单时应只显示空态：%s", out)
	}
}

func TestWorkbenchOptionalTitleFacts(t *testing.T) {
	set := newAdminTitleSet(t)
	for _, tc := range []struct{ title, kind, subject, want string }{
		{"指定标题", "template", "商品", "指定标题"},
		{"", "template", "商品", "编辑模板：商品"},
		{"", "block", "页脚", "编辑块：页脚"},
		{"", "instance", "", "自定义本站页面"},
		{"", "", "首页", "编辑器 · 首页"},
		{"", "", "", "可视化编辑器"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			data := map[string]any{"csrf_token": "test", "jsVer": "test", "isBlock": false, "pageId": "test", "document": "{}", "meta": "{}", "schemas": "{}"}
			if tc.title != "" {
				data["title"] = tc.title
			}
			if tc.kind != "" {
				data["titleKind"] = tc.kind
			}
			if tc.subject != "" {
				data["titleSubject"] = tc.subject
			}
			out, err := render(t, set, "workbench/layout", data)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "<title>"+tc.want+" — 工作台</title>") {
				t.Errorf("标题应为 %q", tc.want)
			}
		})
	}
}
