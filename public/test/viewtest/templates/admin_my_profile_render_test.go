package templates

import (
	admindto "go_wp/internal/module/admin/dto"
	"strings"
	"testing"
)

func myProfileTestData(buttons map[string]bool) (map[string]any, func(string, string) string) {
	tr := func(key, fallback string) string {
		switch key {
		case "myProfile":
			return "我的资料"
		case "myProfileAvatar":
			return "头像"
		case "uiActSave":
			return "保存"
		default:
			return fallback
		}
	}
	data := adminTitleData(tr, titleLangZh)
	data["Profile"] = admindto.AdminProfileResp{
		ID:       7,
		Username: "alice",
		Name:     "Alice",
		Email:    "alice@example.com",
		Phone:    "13800000000",
		Avatar:   "/static/avatar.png",
	}
	data["canAccess"] = func(path string, method ...string) bool {
		return buttons["myProfileSave"] && path == "/admin/my/profile/update"
	}
	return data, tr
}

func TestMyProfilePageRendersOwnFieldsAndActions(t *testing.T) {
	set := newAdminTitleSet(t)
	data, tr := myProfileTestData(map[string]bool{"myProfileSave": true})

	out, err := render(t, set, "admin/my/profile.html", data, titleScope(tr, titleLangZh))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}

	for _, want := range []string{
		"我的资料",
		`action="/admin/my/profile/update"`,
		`data-write-feedback="inline"`,
		`<noscript><p class="form-hint">保存设置需要启用 JavaScript。</p></noscript>`,
		`data-requires-js hidden disabled`,
		`id="my-profile-username"`,
		`name="name"`,
		`name="email"`,
		`name="phone"`,
		`name="avatar"`,
		`value="alice"`,
		"保存",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}

	for _, forbidden := range []string{
		`name="id"`,
		`name="user_id"`,
		"<table",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("页面不应出现 %q", forbidden)
		}
	}
}

func TestMyProfilePageReadOnlyWithoutSavePermission(t *testing.T) {
	set := newAdminTitleSet(t)
	data, tr := myProfileTestData(map[string]bool{})

	out, err := render(t, set, "admin/my/profile.html", data, titleScope(tr, titleLangZh))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(out, "保存设置需要启用 JavaScript。") {
		t.Fatal("只读页面不应显示保存说明")
	}
	if strings.Contains(out, "myProfileSave") {
		t.Fatal("无保存权限时不应渲染保存按钮")
	}
	if !strings.Contains(out, `name="email"`) || !strings.Contains(out, "readonly") {
		t.Fatal("无保存权限时字段应为只读")
	}
}
