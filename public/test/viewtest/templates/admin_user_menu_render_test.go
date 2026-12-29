package templates

import (
	"go_wp/pkg/view"
	"strings"
	"testing"
)

// TestAdminUserMenuRendersThreeAccountEntries 钉住顶栏用户菜单的三项与身份展示。
func TestAdminUserMenuRendersThreeAccountEntries(t *testing.T) {
	data := adminShellData()
	data["canAccess"] = func(string, ...string) bool { return true }
	data["CurrentUser"] = view.CurrentUser{
		Username: "admin",
		Name:     "超级管理员",
		Email:    "admin@example.com",
	}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染后台外壳失败: %v", err)
	}
	for _, want := range []string{
		"data-popover-trigger", "data-popover-panel",
		"admin@example.com",
		`href="/admin/my/profile"`,
		`href="/admin/my/ai-tokens"`,
		`href="/admin/my/password"`,
		`method="post" action="/admin/logout"`,
		`data-write-next="/admin/login"`,
		"个人中心",
		"修改密码",
		"退出登录",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("顶栏用户菜单缺少 %q", want)
		}
	}
}

// TestAdminLayoutNeverStartsSubnavCollapsed 钉住侧栏初始态：
// 即使数据里带着已退役的 SidebarOpen=false，落到有二级栏的页面也必须默认展开。
func TestAdminLayoutNeverStartsSubnavCollapsed(t *testing.T) {
	data := adminShellData()
	data["SidebarOpen"] = false
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染后台外壳失败: %v", err)
	}
	if strings.Contains(out, "sidebar-collapsed") {
		t.Fatal("侧栏不应按 cookie 首绘收起：有二级栏的页面必须默认展开")
	}
}

// TestMyPasswordPageRendersForm 钉住改密页的表单字段、写端点与成功提示。
func TestMyPasswordPageRendersForm(t *testing.T) {
	data := adminShellData()
	data["CurrentUser"] = view.CurrentUser{Username: "admin"}
	data["PasswordChanged"] = true
	out, err := render(t, newAdminTestSet(), "admin/my/password", data)
	if err != nil {
		t.Fatalf("渲染改密页失败: %v", err)
	}
	for _, want := range []string{
		`action="/admin/my/password/update"`,
		`name="old_password"`,
		`name="new_password"`,
		`name="confirm_password"`,
		`data-write-next="/admin/my/password?changed=1"`,
		"密码已修改",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("改密页缺少 %q", want)
		}
	}
}

func TestAdminUserMenuOmitsDeniedLinks(t *testing.T) {
	data := adminShellData()
	data["canAccess"] = func(path string, _ ...string) bool { return path == "/admin/my/profile" }
	data["CurrentUser"] = view.CurrentUser{Username: "reader"}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `href="/admin/my/profile"`) || strings.Contains(out, `href="/admin/my/password"`) || strings.Contains(out, `href="/admin/my/ai-tokens"`) {
		t.Fatal("用户菜单未按授权结果裁剪")
	}
}
