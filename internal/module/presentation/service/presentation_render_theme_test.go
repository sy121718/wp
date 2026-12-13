package presentationservice

import (
	"context"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

type stubThemeProject struct {
	projectcontract.ProjectService
	theme *projectdto.ThemeResp
}

func (s stubThemeProject) GetActiveTheme(context.Context, string) (*projectdto.ThemeResp, error) {
	return s.theme, nil
}

func TestEffectiveDocumentMergesActiveThemeMobileToolbar(t *testing.T) {
	svc := &Service{
		project: stubThemeProject{
			theme: &projectdto.ThemeResp{
				ID:        "theme-1",
				ProjectID: "p1",
				IsActive:  true,
				Settings:  json.RawMessage(`{"mobileToolbar":{"enabled":"mobile","scheme":"dark"}}`),
			},
		},
	}

	raw := json.RawMessage(`{"root":[],"settings":{"theme":{"colors":{"primary":"#111827"}}}}`)
	merged := svc.effectiveDocument(context.Background(), "p1", raw)
	page, err := builder.ParsePage(merged)
	if err != nil {
		t.Fatalf("解析合并文档失败: %v", err)
	}
	if page.Settings.Theme == nil {
		t.Fatal("期望合并后包含主题设置")
	}
	if page.Settings.Theme.MobileToolbar.Enabled != "mobile" || page.Settings.Theme.MobileToolbar.Scheme != "dark" {
		t.Fatalf("期望继承最新活动主题 mobileToolbar，实际 %+v", page.Settings.Theme.MobileToolbar)
	}
}
