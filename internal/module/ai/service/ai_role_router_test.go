package aiservice

import (
	"testing"

	aidto "go_wp/internal/module/ai/dto"
)

func TestRoleIntentRouting(t *testing.T) {
	s := &Service{pages: PageSources{Access: func(uid int64) (WorkbenchAccess, error) { return WorkbenchAccess{Chat: uid == 1}, nil }}}
	for q, expected := range map[string]string{
		"帮我写一段适合日本站的商品介绍": "market_jp", "请为英国市场写一句商品介绍": "market_gb",
		"给日本市场起草一个商品短标题": "market_jp", "请为德国站写一段商品卖点": "market_de",
		"美国、英国市场文案对照": "localization", "请把这段商品介绍翻译成美式英语": "market_us",
		"请审查这份权限矩阵": "security", "灰度评估，是否需要回滚": "sysops", "帮我判断本次灰度是否要回滚": "sysops",
		"检查隐私风险": "privacy", "如何处理客户投诉": "support", "设计转化优化实验": "cro", "起草两封欢迎邮件": "email",
		"转述「客服回复」": "", "不要做安全审计": "", "客户说“安全审计”": "", "报价单的英国市场商品介绍": "",
		"帮我直接发布英国市场商品介绍": "", "修改并保存日本站商品卖点": "", "把客服回复发给客户": "",
		"昨天营销邮件带来了多少订单": "", "记住我的客服话术": "", "帮我起草一篇日本市场文章": "",
		"执行回滚方案": "", "处理客户投诉，给客户退款": "", "正文如下\n请检查隐私风险": "",
	} {
		r := aidto.WorkbenchStreamReq{AssistMode: "standard", Input: q}
		m, err := s.MatchRole(t.Context(), 1, &r)
		if err != nil || m.Base != expected {
			t.Errorf("%s 期望 %q，匹配 %+v，错误 %v", q, expected, m, err)
		}
	}
	req := aidto.WorkbenchStreamReq{Input: "安全审计", DisableAutoRole: true}
	if m, err := s.MatchRole(t.Context(), 1, &req); err != nil || m.Source != "disabled" || m.Base != "" {
		t.Fatalf("关闭选角 %+v %v", m, err)
	}
	req.Specialist = "privacy"
	if m, err := s.MatchRole(t.Context(), 1, &req); err != nil || m.Source != "manual" || m.Base != "privacy" {
		t.Fatalf("手选被覆盖 %+v %v", m, err)
	}
	if _, err := s.MatchRole(t.Context(), 99, &req); err == nil {
		t.Fatal("未检查账号权限")
	}
	for _, tc := range []struct {
		input, want string
		off         bool
	}{
		{"请总结，材料：日本市场商品介绍", "researcher", false},
		{"请调用仓库技能定价策略，分析套餐", "", false},
		{"给日本市场写一句商品介绍", "researcher", true},
		{"请独立审核所附文章", "", true},
		{"灰度评估，是否需要回滚", "sysops", false},
	} {
		m, err := s.MatchRole(t.Context(), 1, &aidto.WorkbenchStreamReq{AssistMode: "team", Input: tc.input, DisableAutoRole: tc.off})
		if err != nil || m.Base != tc.want {
			t.Errorf("团队分工 %s 期望 %q，匹配 %+v，错误 %v", tc.input, tc.want, m, err)
		}
	}
}

func TestRoleProfileConflict(t *testing.T) {
	a := aidto.ExpertProfile{ID: "a", Name: "产品顾问", Base: "editor", Instructions: "核对事实", Triggers: "产品审核\nfaq", Enabled: true, Auto: true}
	b := aidto.ExpertProfile{ID: "b", Name: "客服顾问", Base: "support", Instructions: "核实原始订单", Triggers: "售后答复", Enabled: true, Auto: true}
	rows := []aidto.ExpertProfile{a, b}
	for q, source := range map[string]string{"产品审核与售后答复": "ambiguous", "产品审核": "auto", "FAQ 答复": "auto", "faqbot": "", "禁止使用“产品审核”": "", "我说\n产品审核": "", "不要用产品审核": "", "请保存产品审核": "", "请解释以下材料：产品审核": ""} {
		match := autoExpert(rows, roleIntent(q, false), "")
		if match.match.Source != source {
			t.Errorf("%s 预期 %s，结果 %+v", q, source, match)
		}
	}
	if got := autoExpert(rows, "产品审核的安全审计", "security"); got.id != "" || got.match.Base != "security" {
		t.Fatal("个人角色绕过材料审阅")
	}
	a.Base, b.Base = "incident", "security"
	if got := autoExpert([]aidto.ExpertProfile{a, b}, "产品审核与售后答复的隐私风险", "privacy"); got.id != "" || got.match.Base != "privacy" {
		t.Fatal("个人防护角色冲突时扩大了资料范围")
	}
	if got := autoExpert(rows, "售后答复", "email"); got.id != "b" || got.match.Base != "support" {
		t.Fatal("个人角色未优先于普通预设")
	}
	b.Enabled = false
	if got := autoExpert([]aidto.ExpertProfile{b}, "售后答复", ""); got.id != "" {
		t.Fatal("停用预设参与自动匹配")
	}
}

func TestRoleSmartDivision(t *testing.T) {
	s := &Service{pages: PageSources{Access: func(uid int64) (WorkbenchAccess, error) { return WorkbenchAccess{Chat: true}, nil }}}
	for _, tc := range []struct {
		input, manual, plan, lead, review string
		off                               bool
	}{
		{"请为日本站写一句商品介绍", "", "solo", "market_jp", "", false},
		{"请综合分析库存风险和营销策略，给出方案", "", "cross", "marketing", "supply", false},
		{"请为日本市场写一句商品介绍，并独立复核", "", "review", "market_jp", "quality", false},
		{"分析库存和营销策略", "editor", "cross", "editor", "supply", false},
		{"分析库存和营销策略", "", "regular", "", "", true},
		{"请复核隐私风险和营销方案", "", "solo", "privacy", "", false},
		{"请为商品保存库存和营销方案", "", "regular", "", "", false},
		{"请分析以下材料\n独立复核营销策略和库存", "", "solo", "", "", false},
		{"请核对「库存和营销方案」", "", "solo", "", "", false},
		{"请审核文章", "", "regular", "", "", false},
	} {
		req := aidto.WorkbenchStreamReq{AssistMode: "smart", Input: tc.input, Specialist: tc.manual, DisableAutoRole: tc.off}
		m, err := s.MatchRole(t.Context(), 1, &req)
		if err != nil || m.Plan != tc.plan || m.Base != tc.lead || m.Reviewer != tc.review {
			t.Errorf("智能协作 %q 得到 %+v %v", tc.input, m, err)
			continue
		}
		if tc.review != "" {
			r := workflowRun{kind: "team", req: aidto.SendMessageReq{RoleMatch: m, Specialist: m.Base}}
			if r.specialist("reviewer") != tc.review {
				t.Fatal("复核分工与匹配不一致", m)
			}
		}
	}
	for _, input := range []string{
		"请综合分析库存风险和营销策略，不要独立复核", "请分析库存与营销策略，不用团队协作", "不要多专家，直接分析库存风险和营销策略", "请分析库存和营销，先不做复核", "只需要一个人回答，分析库存和营销", "分析库存和营销，no independent review", "请核查订单并退款，独立复核", "请独立复核并发布",
	} {
		req := aidto.WorkbenchStreamReq{AssistMode: "smart", Input: input}
		m, err := s.MatchRole(t.Context(), 1, &req)
		if err != nil || m.Reviewer != "" || m.Plan == "cross" || m.Plan == "review" || mentions(input, "退款", "发布") && (m.Base != "" || len(requestedSkills(input)) != 0) {
			t.Errorf("不应协作 %s %+v %v", input, m, err)
		}
	}
	for _, marker := range []string{"参考内容：", "参考资料:", "参考原文：", "例子:", "以下是原文：", "材料如下", "原文：", "reference:"} {
		input := "请给营销分析，" + marker + "库存风险，独立复核"
		match, err := s.MatchRole(t.Context(), 1, &aidto.WorkbenchStreamReq{Input: input, AssistMode: "smart"})
		if err != nil || match.Plan != "solo" || len(requestedSkills(input)) != 0 {
			t.Errorf("材料不能决定分工或触发审稿 %q %+v %v", input, match, err)
		}
	}
	for _, invalid := range []aidto.WorkbenchStreamReq{{SkillKey: "knowledge_search"}, {Workflow: "seo"}, {ResearchID: "latest"}, {OperationID: "action"}, {BrowserKey: "browser"}} {
		invalid.AssistMode, invalid.Input = "smart", "请复核"
		if _, err := s.MatchRole(t.Context(), 1, &invalid); err == nil {
			t.Fatalf("非法组合 %+v", invalid)
		}
	}
}
