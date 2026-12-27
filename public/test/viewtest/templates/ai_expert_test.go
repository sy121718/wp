package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/lang"
)

func TestExpertManagerFixture(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	item := aidto.ExpertProfile{ID: "52222222-2222-4222-8222-222222222222", Version: 3, Name: "日本站商品编辑", Base: "market_jp", Instructions: "仅使用已核实的商品规格 <script>secret()</script>", Triggers: "日语详情,日本站", Reviewer: "quality", Enabled: true, Auto: true}
	view := aiservice.ExpertManager{
		Scope: aidto.ManagerScope{ProjectID: "p"}, ProjectName: "品牌旗舰店",
		Profiles: []aidto.ExpertProfile{item}, Skills: []aidto.WorkbenchSkillItem{{Key: "knowledge_search", Name: "知识库检索"}}, Limit: 24,
	}
	preview := view
	preview.Preview = &aidto.ExpertProfile{Name: "隐私审查", Base: "privacy", Instructions: "检查脱敏后的字段清单"}
	preview.Source = "https://github.com/example/team/blob/main/privacy.md"
	for _, code := range []string{"zh-CN", "en-US"} {
		scope := groupDRenderScopeFor(code)
		scope.Translate = func(key, fallback string) string {
			e, ok := seed.Lookup(code, key)
			if !ok {
				t.Errorf("%s 未找到词条 %s", code, key)
				return fallback
			}
			return e.Value
		}
		for _, tc := range []struct {
			name, path string
			data       any
		}{
			{"panel", "drawers/experts", view},
			{"preview", "components/expert_preview", preview},
			{"match", "components/expert_match", aidto.RoleMatch{Base: item.Base, Name: item.Name, Source: "auto", Reason: "profile"}},
		} {
			out, err := render(t, reviewSet(t), "admin/ai/"+tc.path+".html", tc.data, scope)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "<script") || strings.Contains(out, "<svg") || strings.Contains(out, "<template") {
				t.Fatalf("受限标签 %s", tc.path)
			}
			if tc.name == "panel" && (!strings.Contains(out, "data-drawer-fragment") || !strings.Contains(out, "data-expert-create") || !strings.Contains(out, item.Name) || !strings.Contains(out, item.ID)) {
				t.Fatal("个人角色或操作缺失")
			}
			if dir := os.Getenv("GOWP_AI_EXPERT_FIXTURE"); dir != "" && code == "zh-CN" {
				if err := os.WriteFile(filepath.Join(dir, "expert-"+tc.name+".html"), []byte(out), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
