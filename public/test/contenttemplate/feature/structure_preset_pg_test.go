package feature

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"go_wp/internal/builder/extensions/presets"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	masterdataservice "go_wp/internal/module/masterdata/service"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
)

// 所有目录项走真实创建与版本回读；仅使用迁移模板克隆的隔离PG库。
func TestStructurePresetsCreateReopenAndThemeOptions(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	ctx := t.Context()
	projects := projectservice.NewService(env.db)
	products := productservice.NewService(env.db, projects, masterdataservice.NewService(env.db, projects), nil)
	registry := source.NewRegistry()
	if err := products.RegisterEntityTypes(registry); err != nil {
		t.Fatal(err)
	}
	svc := contenttemplateservice.NewService(env.db, projects, registry)
	projects.Link(projectservice.ProjectLinkDeps{StructureTemplates: svc, TemplateExistence: svc})
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "预设隔离对照工程"})
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	options, err := presets.StructurePresetOptions()
	if err != nil || len(options) == 0 {
		t.Fatalf("预设目录不可用: %v", err)
	}
	selected := map[string]string{}
	for _, option := range options {
		form := contenttemplatedto.TemplateCreateFormReq{ProjectID: env.projectID, Name: option.Key, EntityType: option.Role}
		value := fmt.Sprintf("%s@%d", option.Key, option.Version)
		if option.Role == "header" {
			form.HeaderPreset = value
		} else {
			form.FooterPreset = value
		}
		req, err := contenttemplateservice.PresetRequestOf(&form)
		if err != nil {
			t.Fatal(err)
		}
		created, err := svc.Create(ctx, req)
		if err != nil {
			t.Fatalf("%s创建失败: %v", option.Key, err)
		}
		stored, err := svc.GetScoped(ctx, env.projectID, created.ID)
		if err != nil || stored.EntityType != option.Role {
			t.Fatalf("模板回读失败: %v", err)
		}
		first, err := builder.ParsePage(req.DraftDocument)
		if err != nil {
			t.Fatal(err)
		}
		again, err := builder.ParsePage(stored.DraftDocument)
		if err != nil {
			t.Fatal(err)
		}
		a, err := json.Marshal(first.Root)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(again.Root)
		if err != nil {
			t.Fatal(err)
		}
		var left, right any
		if err := json.Unmarshal(a, &left); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &right); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(left, right) {
			t.Fatalf("%s回读节点发生变化", option.Key)
		}
		published, err := svc.ResolveStructureDocument(ctx, env.projectID, created.ID)
		if err != nil {
			t.Fatalf("发布文档端口不可用: %v", err)
		}
		doc, err := builder.ParsePage(published)
		if err != nil {
			t.Fatal(err)
		}
		compiled, err := builder.Compile(doc, builder.WithContext(core.WithBuildProjectID(ctx, env.projectID)), builder.WithComponentSet(set), builder.WithProjectID(env.projectID), builder.WithCollectionResolver(products), builder.WithLanguage("zh-CN"))
		if err != nil || compiled == nil || compiled.HTML == "" {
			t.Fatalf("%s回读后编译失败: %v", option.Key, err)
		}
		if _, err := svc.GetScoped(ctx, other.ID, created.ID); err == nil {
			t.Fatal("跨工程读取模板未拒绝")
		}
		selected[option.Role] = created.ID
	}
	candidates, err := svc.ListStructureTemplateOptions(ctx, env.projectID)
	if err != nil {
		t.Fatal(err)
	}
	for role, id := range selected {
		if !slices.ContainsFunc(candidates, func(c projectcontract.StructureTemplateOption) bool { return c.ID == id && c.EntityType == role }) {
			t.Fatalf("新模板未进入%s真实候选", role)
		}
	}
	raw, err := json.Marshal(map[string]string{"headerTemplateId": selected["header"], "footerTemplateId": selected["footer"]})
	if err != nil {
		t.Fatal(err)
	}
	theme, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: env.projectID, Name: "预设绑定验收", Settings: raw})
	if err != nil {
		t.Fatalf("真实主题绑定失败: %v", err)
	}
	view, err := projectservice.ThemeSettings(ctx, projects, theme.ID, nil)
	if err != nil || view.HeaderTemplateID != selected["header"] || view.FooterTemplateID != selected["footer"] {
		t.Fatalf("主题槽位回读不一致: %v", err)
	}
	raw, err = json.Marshal(map[string]string{"headerTemplateId": selected["header"]})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projects.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: other.ID, Name: "跨工程绑定拒绝", Settings: raw}); err == nil {
		t.Fatal("跨工程模板绑定未拒绝")
	}
	t.Logf("真实PG创建/版本回读/发布端口/编译/跨工程拒绝共%d项，页眉页脚进入主题候选并绑定回读", len(options))
}
