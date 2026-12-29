package projectservice

import (
	"context"
	"errors"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"testing"
)

type structureRepo struct {
	*stubThemeFormRepo
	err error
}

func (s structureRepo) StructureTemplateOptions(context.Context, string) ([]projectcontract.StructureTemplateOption, error) {
	return []projectcontract.StructureTemplateOption{{ID: "default", EntityType: "header", Name: "默认", IsDefault: true}, {ID: "actual", EntityType: "header", Name: "当前"}}, s.err
}
func (s structureRepo) ListThemeCopySources(context.Context, string) ([]projectdto.ThemeCopySourceResp, error) {
	return nil, nil
}
func TestThemeSettingsBindingLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := structureRepo{stubThemeFormRepo: &stubThemeFormRepo{theme: &projectdto.ThemeResp{ID: "theme", ProjectID: "p", Settings: json.RawMessage(`{"headerTemplateId":"actual","slotTemplates":{"custom":"extra","popup":"popup-id"}}`)}}}
	req := projectdto.SettingsPanelReq{ProjectID: "p", ThemeID: "theme"}
	repo.err = errors.New("候选不可用")
	if v, err := ThemeSettings(ctx, repo, "theme", nil); v != nil || !errors.Is(err, repo.err) {
		t.Fatalf("后台未拒绝缺失的候选：%v", err)
	}
	if v, err := WorkbenchSettings(ctx, repo, nil, req); v != nil || !errors.Is(err, repo.err) {
		t.Fatalf("工作台未拒绝缺失的候选：%v", err)
	}
	repo.err = nil
	settings, err := ThemeSettings(ctx, repo, "theme", nil)
	if err != nil || !settings.TemplateMatched["header"] || settings.TemplateMatched["popup"] || settings.TemplateMatched["footer"] {
		t.Fatalf("主题候选匹配错误 %v %v", settings, err)
	}
	v, err := WorkbenchSettings(ctx, repo, nil, req)
	if err != nil || v.Settings.ThemeHeaderName != "当前" {
		t.Fatalf("工作台应展示实际绑定：%+v %v", v, err)
	}
	req.ProjectID = "other"
	if v, err := WorkbenchSettings(ctx, repo, nil, req); v != nil || err == nil {
		t.Fatal("不应返回其他工程主题")
	}
	for _, tc := range []struct {
		id   *string
		want string
	}{{nil, "actual"}, {new(string), ""}} {
		saved, err := SaveThemeForm(ctx, repo, "theme", &projectdto.ThemeSettingsFormReq{ID: "theme", ColorPrimary: "#111827", HeaderTemplateID: tc.id})
		if err != nil {
			t.Fatal(err)
		}
		var b builder.StructureBindings
		if err = json.Unmarshal(saved, &b); err != nil || b.HeaderTemplateID != tc.want || b.SlotTemplates["custom"] != "extra" || b.SlotTemplates["popup"] != "popup-id" {
			t.Fatalf("未按字段存在性保存绑定：%+v %v", b, err)
		}
	}
}

type themeCatalogFixture struct{}

func (themeCatalogFixture) List(context.Context) ([]projectdto.ProjectResp, error) {
	return []projectdto.ProjectResp{{ID: "p1"}}, nil
}
func (themeCatalogFixture) ListThemes(_ context.Context, project string) ([]projectdto.ThemeResp, error) {
	return []projectdto.ThemeResp{
		{ProjectID: project, Settings: json.RawMessage(`{"colors":{"primary":"#123456"},"headerTemplateId":"a","slotTemplates":{"popup":"b"}}`)},
		{ProjectID: project, Settings: json.RawMessage(`{}`)},
	}, nil
}
func TestThemeManagementUsesPublishedPaletteAndBindingCount(t *testing.T) {
	page, err := ThemeManagement(t.Context(), themeCatalogFixture{}, "p1", nil)
	if err != nil || len(page.Themes) != 2 {
		t.Fatalf("主题列表读取失败 %+v %v", page, err)
	}
	rows := page.Themes
	if rows[0].BindingCount != 2 || rows[1].BindingCount != 0 || len(rows[0].Palette) != 5 || len(rows[1].Palette) != 5 || rows[0].Palette[0] != "#123456" || rows[1].Palette[0] != builder.DefaultThemeSettings().Colors.Primary || rows[0].Palette[1] != rows[1].Palette[1] {
		t.Fatalf("主题列表颜色或结构数不符 %+v", rows)
	}
}
