package projectservice_test

import (
	"context"
	"errors"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestModuleSettingsIsolationAndPreserve(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := context.Background()
	svc := projectservice.NewService(db)
	created, err := svc.Create(ctx, &projectdto.CreateReq{Name: "模块设置测试站点"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}

	if raw, gerr := svc.GetModuleSettings(ctx, created.ID, "content"); gerr != nil || raw != nil {
		t.Fatalf("未设置前应返回 nil, nil；实际 raw=%s err=%v", string(raw), gerr)
	}

	if err := svc.SaveModuleSettings(ctx, created.ID, "content", json.RawMessage(`{"article_page_size":35}`)); err != nil {
		t.Fatalf("保存 content 模块设置失败: %v", err)
	}
	if err := svc.SaveModuleSettings(ctx, created.ID, "cart", json.RawMessage(`{"abandon_after_minutes":45,"tracking_enabled":true}`)); err != nil {
		t.Fatalf("保存 cart 模块设置失败: %v", err)
	}

	gotContent, err := svc.GetModuleSettings(ctx, created.ID, "content")
	if err != nil {
		t.Fatalf("读取 content 模块设置失败: %v", err)
	}
	var cObj map[string]int
	if uerr := json.Unmarshal(gotContent, &cObj); uerr != nil || cObj["article_page_size"] != 35 {
		t.Fatalf("content 模块设置失真: %s err=%v", string(gotContent), uerr)
	}

	// 站点整份设置更新（未带 modules 键）不能擦除已保存的模块设置。
	if _, err := svc.Update(ctx, &projectdto.UpdateReq{
		ID: created.ID, Name: "模块设置测试站点-重命名", Settings: json.RawMessage(`{"siteName":"MyShop"}`),
	}); err != nil {
		t.Fatalf("更新站点设置失败: %v", err)
	}
	afterCart, err := svc.GetModuleSettings(ctx, created.ID, "cart")
	if err != nil {
		t.Fatalf("更新站点设置后读取 cart 模块设置失败: %v", err)
	}
	var cartObj map[string]any
	if uerr := json.Unmarshal(afterCart, &cartObj); uerr != nil || cartObj["abandon_after_minutes"] != float64(45) {
		t.Fatalf("cart 模块设置被误覆盖: %s err=%v", string(afterCart), uerr)
	}
}

func TestApplyThemePresetMergesAndResets(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := context.Background()
	svc := projectservice.NewService(db)
	created, err := svc.Create(ctx, &projectdto.CreateReq{Name: "主题预设测试站点"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	themes, err := svc.ListThemes(ctx, created.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("读取默认主题失败: %v", err)
	}
	theme := &themes[0]
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.ApplyThemePreset(cancelled, theme.ID, "minimal"); !errors.Is(err, context.Canceled) {
		t.Fatalf("读取主题时取消请求不应被改报主题不存在，实际 %v", err)
	}

	updated, err := svc.ApplyThemePreset(ctx, theme.ID, "minimal")
	if err != nil {
		t.Fatalf("套用极简预设失败: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(updated.Settings, &doc); err != nil {
		t.Fatalf("反序列化主题设置失败: %v", err)
	}
	colors, _ := doc["colors"].(map[string]any)
	if colors["primary"] != "#111827" {
		t.Fatalf("minimal 预设主色预期 #111827，实际 %v", colors["primary"])
	}

	resetTheme, err := svc.ApplyThemePreset(ctx, theme.ID, "reset")
	if err != nil {
		t.Fatalf("套用 reset 预设失败: %v", err)
	}
	var resetDoc map[string]any
	_ = json.Unmarshal(resetTheme.Settings, &resetDoc)
	resetColors, _ := resetDoc["colors"].(map[string]any)
	if _, exists := resetColors["primary"]; exists {
		t.Fatalf("reset 后应移除 colors.primary，实际仍存在: %v", resetColors["primary"])
	}

	if _, err := svc.ApplyThemePreset(ctx, theme.ID, "unknown-preset"); err == nil {
		t.Fatal("未知预设应返回错误")
	}
}
