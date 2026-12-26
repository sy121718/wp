package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 浏览器夹具使用真实取词和权限分支，避免脚本另行解释 Jet 指令。
func TestAIFabPermissions(t *testing.T) {
	for _, tc := range []struct {
		name          string
		chat, history bool
	}{{"denied", false, true}, {"chat", true, false}, {"history", true, true}} {
		data := reviewBaseData("zh-CN")
		data["canAccess"] = func(path string, method ...string) bool {
			return path == "/api/ai/chat" && tc.chat || path == "/api/ai/session/events" && tc.history
		}
		out, err := render(t, reviewSet(t), "admin/partials/ai_fab.html", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "data-ai-fab-stale=") != tc.chat || strings.Contains(out, "data-ai-fab-history-url=") != (tc.chat && tc.history) {
			t.Fatalf("%s 助手权限或取词异常", tc.name)
		}
		if dir := os.Getenv("GOWP_AI_FAB_FIXTURE"); dir != "" && tc.chat {
			if err := os.WriteFile(filepath.Join(dir, tc.name+".html"), []byte(out), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAISkillFieldsFixture(t *testing.T) {
	out, err := render(t, reviewSet(t), "admin/ai/components/skill_fields.html", reviewBaseData("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `data-goal="`) {
		t.Fatal("缺少技能示例")
	}
	if file := os.Getenv("GOWP_AI_SKILL_FIXTURE"); file != "" {
		if err := os.WriteFile(file, []byte(out), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMCPPanelCSRFUsesRequestScope(t *testing.T) {
	data := reviewBaseData("zh-CN")
	data["csrf_token"] = "request-token"
	data["canAccess"] = func(path string, method ...string) bool {
		return path == "/api/ai/token/revoke" || path == "/api/ai/token/purge-revoked"
	}
	data["HasRevoked"] = true
	data["Tokens"] = []map[string]any{{"ID": "row", "Name": "test", "Prefix": "prefix", "Scopes": []string{}, "Status": 1, "CanRevoke": true, "LastUsed": nil, "ExpiresAt": nil}}
	out, err := render(t, reviewSet(t), "admin/ai/components/mcp_tokens.html", data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, `name="csrf_token" value="request-token"`) != 2 {
		t.Fatalf("清理与撤销各自应提交当前请求令牌 %s", out)
	}
}
