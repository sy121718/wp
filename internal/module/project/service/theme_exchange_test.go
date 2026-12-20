package projectservice_test

import (
	"context"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestThemeExportImportAndCopy(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	ctx := context.Background()
	svc := projectservice.NewService(db)
	src, err := svc.Create(ctx, &projectdto.CreateReq{Name: "主题源工程"})
	if err != nil {
		t.Fatal(err)
	}
	dst, err := svc.Create(ctx, &projectdto.CreateReq{Name: "主题目标工程"})
	if err != nil {
		t.Fatal(err)
	}
	themes, err := svc.ListThemes(ctx, src.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("默认主题缺失: %v", err)
	}
	theme := &themes[0]
	if _, err := svc.ImportTheme(ctx, theme.ID, json.RawMessage(`{"colors":{"primary":"#0f766e"},"typography":{"customFonts":[{"family":"Inter","url":"/storage/fonts/inter.woff2","weight":"400"}]}}`)); err != nil {
		t.Fatalf("合法主题导入失败: %v", err)
	}
	if _, err := svc.ImportTheme(ctx, theme.ID, json.RawMessage(`{"button":{"background":"red;background:url(x)"}}`)); err == nil {
		t.Fatal("导入必须经 ParseThemeSettings 全量安全校验并拒绝注入值")
	}
	name, exported, err := svc.ExportTheme(ctx, theme.ID)
	if err != nil || name == "" || !strings.Contains(string(exported), "#0f766e") || !strings.Contains(string(exported), "inter.woff2") {
		t.Fatalf("导出主题失败: name=%q raw=%s err=%v", name, exported, err)
	}
	copied, err := svc.CopyTheme(ctx, &projectdto.ThemeCopyReq{ProjectID: dst.ID, SourceID: theme.ID, Name: "复制主题"})
	if err != nil {
		t.Fatalf("跨工程复制主题失败: %v", err)
	}
	if copied.ProjectID != dst.ID || copied.Name != "复制主题" || !strings.Contains(string(copied.Settings), "#0f766e") {
		t.Fatalf("复制结果不符: %+v", copied)
	}
	sources, err := svc.ListThemeCopySources(ctx, dst.ID)
	if err != nil || len(sources) == 0 {
		t.Fatalf("应列出其他工程可复制主题: %+v err=%v", sources, err)
	}
}
