package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	l10ndto "go_wp/internal/module/l10n/dto"
)

func TestL10nEntityAI(t *testing.T) {
	data := productEditPageData()
	data["CurrentUser"] = map[string]any{"ID": "u1", "Username": "editor"}
	data["ProjectID"], data["EntityType"], data["EntityID"] = "pr1", "product", "p1"
	data["DefaultLang"], data["Lang"], data["Title"], data["Path"] = "zh-CN", "en-US", "花盆", "/pot"
	data["TargetLangs"] = []string{"en-US", "fr"}
	data["AITargetLangs"], data["AILangEnabled"] = []string{"en-US", "fr"}, true
	data["AIReady"], data["AIEligible"], data["AIEligibleAll"], data["AIBatchLimit"] = true, 3, 8, 5
	data["Slots"] = l10ndto.EditorSlots{Todo: 1, Rows: []l10ndto.EditorRow{{Path: "title", Source: "花盆", Kind: "text", Missing: true}}}
	set := groupDSet(t)
	editor := func() string {
		t.Helper()
		body, err := render(t, set, "admin/l10n/translation_editor", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	body := editor()
	for _, want := range []string{"AI 翻译此商品", "翻译到 en-US（3 条）", "翻译到全部启用语言（8 条）", "每次最多排队 5 条", `name="mode" value="entity"`, `name="mode" value="all"`, `data-read-target="#l10n-project-progress"`} {
		if !strings.Contains(body, want) {
			t.Errorf("整篇翻译页缺少 %q", want)
		}
	}
	if dir := os.Getenv("GOWP_AI_FAB_FIXTURE"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "translation.html"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for entity, label := range map[string]string{"article": "AI 翻译本篇文章", "page": "AI 翻译本页", "block": "AI 翻译此区块", "navigation": "AI 翻译当前内容"} {
		data["EntityType"] = entity
		if !strings.Contains(editor(), label) {
			t.Errorf("缺少 %s 入口", entity)
		}
	}
	data["AILangEnabled"] = false
	if strings.Contains(editor(), `name="mode" value="entity"`) {
		t.Error("不可翻译来源语言")
	}
	data["AITargetLangs"] = []string{}
	if out := editor(); strings.Contains(out, `name="mode" value="all"`) || !strings.Contains(out, "当前工程尚未启用其他语言") {
		t.Error("未启用目标语言时不能排队")
	}
	data["AILangEnabled"], data["AITargetLangs"] = true, []string{"en-US", "fr"}
	data["AIRoles"] = []string{"market_jp"}
	data["AIRoleFields"] = []l10ndto.EditorRow{{Path: "title", Source: "花盆"}}
	data["AIExperts"], data["AIRoleMaxRunes"] = []any{}, 500
	for _, rights := range []struct{ read, write bool }{{true, true}, {true, false}, {false, true}, {false, false}} {
		data["canAccess"] = func(path string, method ...string) bool {
			return len(method) == 1 && (path == "/api/translations/ai" && method[0] == "POST" && rights.write || path == "/api/translations/list" && method[0] == "GET" && rights.read)
		}
		part, err := render(t, set, "admin/l10n/components/entity_ai", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		for _, html := range []string{part, editor()} {
			for _, marker := range []string{`name="mode" value="entity"`, `name="mode" value="all"`, `action="/api/translations/ai/role-preview"`} {
				if strings.Contains(html, marker) != (rights.read && rights.write) {
					t.Errorf("读写权限 %+v 与翻译入口 %s 不一致", rights, marker)
				}
			}
		}
	}
}
