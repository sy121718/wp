package feature

import (
	"context"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func newProjectThemeService(t *testing.T) *projectservice.Service {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	return projectservice.NewService(db)
}

func TestThemeSkinCRUD(t *testing.T) {
	svc := newProjectThemeService(t)
	ctx := context.Background()

	project, err := svc.Create(ctx, &projectdto.CreateReq{Name: "官网"})
	if err != nil {
		t.Fatalf("创建工程失败: %v", err)
	}

	themes, err := svc.ListThemes(ctx, project.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("新工程应已有初始皮肤: %v", err)
	}
	seeded := themes[0]
	if seeded.Name != builder.DefaultThemeName {
		t.Fatalf("默认皮肤名称不符: %+v", seeded)
	}

	first, err := svc.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: project.ID, Name: "基础白"})
	if err != nil {
		t.Fatalf("创建皮肤失败: %v", err)
	}
	settings, _ := json.Marshal(map[string]any{
		"colors": map[string]string{"primary": "#2563eb"},
	})
	updated, err := svc.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: first.ID, Settings: settings})
	if err != nil {
		t.Fatalf("更新皮肤失败: %v", err)
	}
	if updated.Name != first.Name {
		t.Fatalf("未传名称时不应改名: %+v", updated)
	}
	got, err := svc.GetTheme(ctx, first.ID)
	if err != nil || !strings.Contains(string(got.Settings), "#2563eb") {
		t.Fatalf("设置未持久化: %+v err=%v", got, err)
	}
	// 皮肤不再有工程激活锁，可直接删除。
	if err := svc.DeleteTheme(ctx, seeded.ID); err != nil {
		t.Fatalf("删除皮肤应成功: %v", err)
	}
}

func TestThemeRejectsDuplicateName(t *testing.T) {
	svc := newProjectThemeService(t)
	ctx := context.Background()
	project, _ := svc.Create(ctx, &projectdto.CreateReq{Name: "官网"})
	if _, err := svc.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: project.ID, Name: "皮肤A"}); err != nil {
		t.Fatalf("首个皮肤创建失败: %v", err)
	}
	if _, err := svc.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: project.ID, Name: "  皮肤A "}); err == nil {
		t.Fatalf("同名皮肤应被拒绝")
	}
}
