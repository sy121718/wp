package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/lang"
	"golang.org/x/net/html"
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
		set := reviewSet(t)
		set.AddGlobal("canAccess", func(path, method string) bool {
			return path == "/api/ai/chat" && method == "POST"
		})
		for _, tc := range []struct {
			name, path string
			data       any
		}{
			{"panel", "drawers/experts", view},
			{"preview", "components/expert_preview", preview},
			{"match", "components/expert_match", aidto.RoleMatch{Base: item.Base, Name: item.Name, Source: "auto", Reason: "profile"}},
		} {
			out, err := render(t, set, "admin/ai/"+tc.path+".html", tc.data, scope)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "<script") || strings.Contains(out, "<svg") || strings.Contains(out, "<template") {
				t.Fatalf("受限标签 %s", tc.path)
			}
			if tc.name == "panel" && (!strings.Contains(out, "data-drawer-fragment") || !strings.Contains(out, "data-expert-create") || !strings.Contains(out, item.Name) || !strings.Contains(out, item.ID)) {
				t.Fatal("个人角色或操作缺失")
			}
			if tc.name == "panel" {
				doc, err := html.Parse(strings.NewReader(out))
				if err != nil {
					t.Fatal(err)
				}
				for name, value := range map[string]string{"base": item.Base, "reviewer": item.Reviewer} {
					id := "expert-" + name + "-" + item.ID
					fields := peAll(doc, func(n *html.Node) bool { return peEl(n, "select") && peAttr(n, "id") == id })
					if len(fields) != 1 {
						t.Fatalf("%s 需要唯一角色字段", id)
					}
					selected := peAll(fields[0], func(n *html.Node) bool { return peEl(n, "option") && peHasAttr(n, "selected") })
					if len(selected) != 1 || peAttr(selected[0], "value") != value || peAttr(selected[0], "data-example") == "" || strings.TrimSpace(peText(selected[0])) == "" {
						t.Errorf("%s 应选中 %q 并保留示例与角色名", id, value)
					}
					restricted := peAll(fields[0], func(n *html.Node) bool { return peHasAttr(n, "data-materials-only") })
					if len(restricted) != 4 || peAttr(restricted[0], "value") != "security" {
						t.Errorf("%s 应保留安全运维组的材料限制", id)
					}
				}
			}
			if dir := os.Getenv("GOWP_AI_EXPERT_FIXTURE"); dir != "" && code == "zh-CN" {
				if err := os.WriteFile(filepath.Join(dir, "expert-"+tc.name+".html"), []byte(out), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestExpertWritePermissions(t *testing.T) {
	item := aidto.ExpertProfile{ID: "p1", Name: "独立角色", Base: "market_jp"}
	view := aiservice.ExpertManager{Profiles: []aidto.ExpertProfile{item}}
	for _, tc := range []struct {
		path    string
		data    aiservice.ExpertManager
		actions []string
	}{
		{"drawers/experts", view, []string{"save", "change", "match", "preview"}},
		{"components/expert_preview", aiservice.ExpertManager{Preview: &item}, []string{"save"}},
		{"components/expert_preview", aiservice.ExpertManager{Files: []aidto.ExpertFile{{Path: "role.md", URL: "https://example.org/role.md"}}}, []string{"preview"}},
	} {
		for _, allow := range []bool{false, true} {
			set := reviewSet(t)
			set.AddGlobal("canAccess", func(path, method string) bool { return allow && path == "/api/ai/chat" && method == "POST" })
			out, err := render(t, set, "admin/ai/"+tc.path+".html", tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if !allow && (strings.Contains(out, "<form") || strings.Contains(out, "data-expert-create")) {
				t.Errorf("%s 拒绝聊天权限后仍能操作", tc.path)
			}
			for _, action := range tc.actions {
				if strings.Contains(out, `action="/admin/ai/workbench/manage/experts/`+action+`"`) != allow {
					t.Errorf("%s %s 权限与入口不一致，允许=%v", tc.path, action, allow)
				}
			}
		}
	}
}
