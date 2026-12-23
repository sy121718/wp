package projectservice

import (
	"context"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

type stubThemeFormRepo struct {
	theme *projectdto.ThemeResp
}

func (s *stubThemeFormRepo) GetTheme(context.Context, string) (*projectdto.ThemeResp, error) {
	return s.theme, nil
}

func (s *stubThemeFormRepo) UpdateTheme(_ context.Context, req *projectdto.ThemeUpdateReq) (*projectdto.ThemeResp, error) {
	s.theme.Settings = req.Settings
	return s.theme, nil
}

func TestSaveThemeFormMobileToolbarCustomAndPreserve(t *testing.T) {
	repo := &stubThemeFormRepo{
		theme: &projectdto.ThemeResp{
			ID:        "theme-1",
			ProjectID: "proj-1",
			Name:      "Test",
			Settings:  json.RawMessage(`{}`),
		},
	}

	// 1. 通过后台表单开启底部栏、关闭首页与我的、启用商店与购物车，并追加 1 个自定义按钮 + 关闭下滑隐藏
	saved, err := SaveThemeForm(context.Background(), repo, "theme-1", &projectdto.ThemeSettingsFormReq{
		ID:                       "theme-1",
		MobileToolbarEnabled:     "mobile",
		MobileToolbarAutoHide:    "off",
		MobileToolbarShowLabels:  "on",
		MobileToolbarScheme:      "dark",
		MobileToolbarFields:      "1",
		MobileToolbarBuiltin:     []string{"shop", "cart"},
		MobileToolbarCustomLabel: []string{"客服", ""},
		MobileToolbarCustomURL:   []string{"/contact", ""},
		MobileToolbarCustomIcon:  []string{"message-circle", "star"},
	})
	if err != nil {
		t.Fatalf("保存底部栏自定义菜单失败: %v", err)
	}
	parsed, err := builder.ParseThemeSettings(saved)
	if err != nil {
		t.Fatalf("解析保存后主题设置失败: %v", err)
	}
	if parsed.MobileToolbar.Items != "shop,cart" || parsed.MobileToolbar.AutoHide != "off" ||
		len(parsed.MobileToolbar.Custom) != 1 || parsed.MobileToolbar.Custom[0].Label != "客服" {
		t.Fatalf("保存结果不符合预期: %+v", parsed.MobileToolbar)
	}

	// 2. 不带 mobileToolbarFields 哨兵提交（例如工作台全局面板修改颜色与开启下滑隐藏）时保留已有菜单与自定义项
	savedWB, err := SaveThemeForm(context.Background(), repo, "theme-1", &projectdto.ThemeSettingsFormReq{
		ID:                      "theme-1",
		ColorPrimary:            "#111827",
		MobileToolbarEnabled:    "mobile",
		MobileToolbarAutoHide:   "on",
		MobileToolbarShowLabels: "on",
		MobileToolbarScheme:     "dark",
	})
	if err != nil {
		t.Fatalf("工作台保存应保留既有底部栏菜单与自定义按钮: %v", err)
	}
	parsedWB, err := builder.ParseThemeSettings(savedWB)
	if err != nil {
		t.Fatal(err)
	}
	if parsedWB.MobileToolbar.Items != "shop,cart" || parsedWB.MobileToolbar.AutoHide != "on" ||
		len(parsedWB.MobileToolbar.Custom) != 1 || parsedWB.MobileToolbar.Custom[0].URL != "/contact" {
		t.Fatalf("未带哨兵保存意外覆盖菜单项: %+v", parsedWB.MobileToolbar)
	}

	// 3. 关闭全部 4 个内置项，仅保留自定义按钮应正常通过
	savedCustomOnly, err := SaveThemeForm(context.Background(), repo, "theme-1", &projectdto.ThemeSettingsFormReq{
		ID:                       "theme-1",
		MobileToolbarEnabled:     "mobile",
		MobileToolbarAutoHide:    "on",
		MobileToolbarFields:      "1",
		MobileToolbarBuiltin:     nil,
		MobileToolbarCustomLabel: []string{"优惠专区"},
		MobileToolbarCustomURL:   []string{"/deals"},
		MobileToolbarCustomIcon:  []string{"tag"},
	})
	if err != nil {
		t.Fatalf("关闭全部默认内置项只留自定义按钮应合法: %v", err)
	}
	parsedOnly, err := builder.ParseThemeSettings(savedCustomOnly)
	if err != nil {
		t.Fatal(err)
	}
	if parsedOnly.MobileToolbar.Items != builder.MobileToolbarNoBuiltins || len(parsedOnly.MobileToolbar.Custom) != 1 {
		t.Fatalf("期望 items=none 且保留自定义项，实际 %+v", parsedOnly.MobileToolbar)
	}
}

func TestSaveThemeFormResetsColorSchemeAndThemeToggleToDefault(t *testing.T) {
	repo := &stubThemeFormRepo{
		theme: &projectdto.ThemeResp{
			ID:        "theme-1",
			ProjectID: "proj-1",
			Name:      "Test",
			Settings:  json.RawMessage(`{"colors":{"colorSchemeMode":"dark"},"mobileToolbar":{"themeToggle":"on"}}`),
		},
	}

	saved, err := SaveThemeForm(context.Background(), repo, "theme-1", &projectdto.ThemeSettingsFormReq{
		ID:                       "theme-1",
		ColorSchemeMode:          "",
		MobileToolbarThemeToggle: "",
	})
	if err != nil {
		t.Fatalf("重置亮暗模式与切换按钮失败: %v", err)
	}
	parsed, err := builder.ParseThemeSettings(saved)
	if err != nil {
		t.Fatalf("解析设置失败: %v", err)
	}
	if parsed.Colors.ColorSchemeMode != "" {
		t.Fatalf("colorSchemeMode 应可切回默认空串，实际 %q", parsed.Colors.ColorSchemeMode)
	}
	if parsed.MobileToolbar.ThemeToggle != "" {
		t.Fatalf("mobileToolbar.themeToggle 应可切回默认空串，实际 %q", parsed.MobileToolbar.ThemeToggle)
	}
}
