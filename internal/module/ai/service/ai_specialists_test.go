package aiservice

import (
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
)

func TestSpecialistAssignmentAndSingleTurn(t *testing.T) {
	roles := map[string]string{
		"检查最小权限": "security", "个人信息脱敏检查": "privacy", "运维回滚方案": "sysops", "安全事件响应": "incident",
		"结账键盘导航": "accessibility", "客服话术": "support", "转化率优化": "cro", "欢迎邮件": "email",
		"翻译成美式英语": "market_us", "英国市场": "market_gb", "日本本地化": "market_jp", "德国市场": "market_de",
		"美国和英国市场对比": "localization", "不要做隐私检查，核对库存": "supply",
	}
	for input, role := range roles {
		r := workflowRun{kind: "team", req: aidto.SendMessageReq{UserText: input}, scope: overviewScope{Project: "p"}}
		reviewer := r.specialist("reviewer")
		if got := r.specialist("planner"); got != role || reviewer == role || specialistInstruction(reviewer) == "" {
			t.Errorf("主责 %s 期望 %s，复核 %s", got, role, reviewer)
		}
		if materialsOnly(role) && len(r.specialistSources()) != 0 {
			t.Fatalf("材料审阅额外读取数据 %s", role)
		}
		if !validTeamRequest(false, role, "", "", "", "", "", "") || validTeamRequest(false, role, "latest", "p", "", "", "", "") {
			t.Errorf("单角色请求范围错误 %s", role)
		}
		base := []aidto.ChatMessage{{Role: roleSystem, Content: "基础规范"}, {Role: roleUser, Content: "目标"}}
		got := specialistMessages(base, role)
		if base[0].Content != "基础规范" || len(got) != 2 || got[0].Role != roleSystem || !strings.Contains(got[0].Content, specialistInstruction(role)) || got[1].Content != "目标" {
			t.Fatal("角色指令被丢弃或污染前缀", role)
		}
	}
}

func TestSpecialistMaterialsOnly(t *testing.T) {
	s := &Service{pages: PageSources{Access: func(uid int64) (WorkbenchAccess, error) {
		return WorkbenchAccess{Chat: uid == 12}, nil
	}}}
	req := aidto.WorkbenchStreamReq{AssistMode: "team", Input: "安全审计，记住 password=LEAK", ExecutionMode: "full", ContextNote: "无关上下文"}
	turn, err := s.WorkbenchInput(t.Context(), 12, &req)
	if err != nil || turn.Specialist != "security" || turn.ExecutionMode != ExecModeReadOnly || turn.Memory != "" || turn.MemoryCommand != "" || strings.Contains(turn.Input+turn.Goal, "LEAK") || strings.Contains(turn.Input, req.ContextNote) {
		t.Fatalf("自动复核越界 %+v %v", turn, err)
	}
	if _, err := s.WorkbenchInput(t.Context(), 13, &req); err == nil {
		t.Fatal("专家选择绕过对话授权")
	}
	for _, conflict := range []aidto.WorkbenchStreamReq{
		{AssistMode: "canvas"}, {AssistMode: "team", Workflow: "seo"}, {AssistMode: "team", ResearchID: "latest"},
		{AssistMode: "team", SkillKey: "knowledge_search"}, {BrowserKey: strings.Repeat("a", 64)}, {OperationMode: "preview"},
	} {
		conflict.Input, conflict.Specialist = req.Input, "privacy"
		if _, err := s.WorkbenchInput(t.Context(), 12, &conflict); err == nil {
			t.Fatalf("越界组合 %+v", conflict)
		}
	}
}

func TestSpecialistMarketMatch(t *testing.T) {
	for _, tc := range []struct{ role, country, lang string }{
		{"market_us", "United States", "en"}, {"market_gb", "United Kingdom", "en"},
		{"market_jp", "Japan", "ja"}, {"market_de", "Germany", "de"},
	} {
		if !researchMarketMatches(tc.role, tc.country, tc.lang) || researchMarketMatches(tc.role, "Canada", tc.lang) ||
			researchMarketMatches(tc.role, tc.country, "fr") || researchMarketMatches(tc.role, "", tc.lang) {
			t.Error("未同时核对国家和语种", tc)
		}
	}
}
