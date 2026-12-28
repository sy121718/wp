package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/public/lang"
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
	if !strings.Contains(out, "data-example=\"轻量旅行杯\n旅行杯怎么选\n旅行杯如何清洗\"") {
		t.Fatal("关键词示例需保留实际换行，以便分行填写")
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
	data["resource"] = postResources("/api/ai/token/revoke")
	data["HasRevoked"] = true
	token := map[string]any{"ID": "test-id", "Name": "test", "Prefix": "prefix", "Scopes": []string{}, "Status": 1, "CanRevoke": true, "LastUsed": nil, "ExpiresAt": nil}
	data["Tokens"] = []map[string]any{token}
	out, err := render(t, reviewSet(t), "admin/ai/components/mcp_tokens.html", data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, `name="csrf_token" value="request-token"`) != 2 {
		t.Fatalf("清理与撤销各自应提交当前请求令牌 %s", out)
	}
	data["resource"] = postResources()
	denied, err := render(t, reviewSet(t), "admin/ai/components/mcp_tokens.html", data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(denied, "/api/ai/token/revoke") || strings.Count(denied, `name="csrf_token" value="request-token"`) != 1 {
		t.Fatal("缺少撤销路由权限时仅保留清理表单")
	}
	data["resource"] = postResources("/api/ai/token/revoke")
	data["MineOnly"] = true
	data["Token"] = "one-time-token"
	for _, tpl := range []string{"admin/ai/mcp.html", "admin/ai/components/mcp_token_created.html"} {
		markup, err := render(t, reviewSet(t), tpl, data)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(markup, `id="mcp-token-panel"`) != 1 || strings.Count(markup, `id="mcp-token-row-test-id"`) != 1 || strings.Contains(markup, `id="mcp-token-panel" data-write-oob="outerHTML"`) != strings.HasSuffix(tpl, "_created.html") {
			t.Errorf("%s 必须只输出一次面板和令牌行，且仅创建后带区域替换标记", tpl)
		}
	}
	token["CanRevoke"] = false
	token["Status"] = 0
	data["Token"] = token
	row, err := render(t, reviewSet(t), "admin/ai/components/mcp_token_row.html", data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(row, `id="mcp-token-row-test-id"`) != 1 || strings.Contains(row, "/api/ai/token/revoke") || !strings.Contains(row, "已撤销") {
		t.Fatal("撤销响应应独立返回已撤销行并移除撤销入口")
	}
}

func TestAIReplicaFixture(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"zh-CN", "en-US"} {
		data := reviewBaseData(code)
		data["t"] = func(key, fallback string) string {
			entry, ok := seed.Lookup(code, key)
			if !ok {
				t.Errorf("%s 缺少词条 %s", code, key)
				return fallback
			}
			return entry.Value
		}
		out, err := render(t, reviewSet(t), "admin/ai/components/replica.html", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"data-wb-replica-result", "data-replica-browser", "go-wp-browser.zip", `action="/admin/ai/workbench/replica"`, `enctype="multipart/form-data"`, `name="mobileSnapshot"`, "12 MiB"} {
			if !strings.Contains(out, marker) {
				t.Fatal("缺少复刻预演字段", marker)
			}
		}
		if code == "en-US" {
			for _, marker := range []string{"Recreate as draft", "No model is required", "Changed pixels", "Some carousels", "Confirm draft creation", "unrecognized limitation"} {
				if !strings.Contains(out, marker) {
					t.Errorf("英文复刻表单缺少 %s", marker)
				}
			}
		}
		if file := os.Getenv("GOWP_AI_REPLICA_FIXTURE"); file != "" && code == "zh-CN" {
			if err := os.WriteFile(file, []byte(out), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
