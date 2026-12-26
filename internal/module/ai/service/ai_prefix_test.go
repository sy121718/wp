package aiservice

import (
	"context"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	json "go_wp/pkg/jsonx"
	"reflect"
	"strings"
	"testing"
)

func TestWirePrefixIsolation(t *testing.T) {
	ctx := WithOverview(context.Background(), 1, "p", "s")
	req := aidto.SendMessageReq{UserID: 1, ProviderKey: "a", Model: "deepseek-flash"}
	items := []aidto.SessionItem{{Seq: 1}}
	key, ok := prefixIdentity(ctx, req, 1, items, nil)
	if !ok {
		t.Fatal("普通会话未启用前缀")
	}
	check := func(c context.Context, r aidto.SendMessageReq, id int64, history []aidto.SessionItem) {
		t.Helper()
		if k, valid := prefixIdentity(c, r, id, history, nil); valid && k == key {
			t.Fatal("前缀未隔离")
		}
	}
	check(WithOverview(ctx, 1, "p", "s2"), req, 1, items)
	check(WithOverview(ctx, 1, "p2", "s"), req, 1, items)
	check(ctx, req, 2, items)
	check(WithWorkbenchAccess(ctx, WorkbenchAccess{ReadKnowledge: true}), req, 1, items)
	check(WithOverview(ctx, 2, "p", "s"), req, 1, items)
	for _, source := range []string{"personal_memory", "knowledge_search", "file", "csv_skus"} {
		check(ctx, req, 1, []aidto.SessionItem{{Seq: 1, Content: WrapUntrustedData(source, "private")}})
	}
	if other, valid := prefixIdentity(ctx, req, 1, items, []aidto.ToolSpec{toolSpec("test")}); !valid || other == key {
		t.Fatal("工具变更未隔离")
	}
	check(ctx, req, 1, []aidto.SessionItem{{Seq: 2}})
	check(ctx, req, 1, []aidto.SessionItem{{Seq: 1, Folded: true}})
	for _, mutate := range []func(*aidto.SendMessageReq){
		func(r *aidto.SendMessageReq) { r.UserID++ },
		func(r *aidto.SendMessageReq) { r.Model = "other" },
		func(r *aidto.SendMessageReq) { r.ReasoningEffort = "high" },
		func(r *aidto.SendMessageReq) { r.ProviderKey = "b" },
		func(r *aidto.SendMessageReq) { r.ExecutionMode = "other" },
		func(r *aidto.SendMessageReq) { r.Images = []string{"x"} },
	} {
		other := req
		mutate(&other)
		check(ctx, other, 1, items)
	}
}

func TestWirePrefixCustomModel(t *testing.T) {
	ctx := WithOverview(context.Background(), 1, "p", "s")
	const runtime = "工程 p，站点 s，模式只读\n"
	req := aidto.SendMessageReq{UserID: 1, ProviderKey: "my-provider", Model: "custom-alias", RuntimeContext: runtime, Input: runtime + "有多少单"}
	s := SessionService{prefixes: newPrefixes()}
	items := []aidto.SessionItem{{Seq: 1, Kind: roleUser, Content: req.Input}}
	specs := []aidto.ToolSpec{toolSpec("orders_summary")}
	first, plan := s.turnHistory(ctx, req, 1, 1, items, specs)
	if !plan.reusable {
		t.Fatal("未启用普通自定义模型")
	}
	round := toolRoundMessages()
	round[1].ReasoningContent = "查询订单"
	second := append(first[:len(first):len(first)], round[1:]...)
	s.rememberPrefix(plan, 4, runtime, second, &aidto.ChatResult{Output: "120 单", Reasoning: "汇总完成"})
	req.Input = runtime + runtime + "用户自己重复的上下文"
	items = append(items, aidto.SessionItem{Seq: 2, Kind: roleTool, Content: "调用 orders_summary"}, aidto.SessionItem{Seq: 3, Kind: roleTool, Content: "120 单"}, aidto.SessionItem{Seq: 4, Kind: roleAssistant, Content: "120 单"}, aidto.SessionItem{Seq: 5, Kind: roleUser, Content: req.Input})
	before := sessionPrefix(items, req.Input, nil)
	after, nextPlan := s.turnHistory(ctx, req, 1, 5, items, specs)
	if !nextPlan.reusable || after[len(after)-1].Content != runtime+"用户自己重复的上下文" || after[len(after)-2].ReasoningContent != "汇总完成" {
		t.Fatal("上下文未去重、误删用户输入或遗漏推理")
	}
	common := func(a, b []byte) int {
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		return i
	}
	for protocol, field := range map[string]string{aienums.ProtocolOpenAIChatCompletions: "messages", aienums.ProtocolOpenAIResponses: "input"} {
		body := func(msgs []aidto.ChatMessage) []byte {
			raw, err := buildProtocolBody(protocol, req.Model, msgs, specs, 4096, true)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		legacy := func(raw []byte) []byte {
			// 重现原先顶层 map 的字段顺序。
			v, err := json.Marshal(decodeBody(t, raw))
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		a, b, c, d := body(first), body(second), body(before), body(after)
		same := func(x, y []byte) int {
			left := decodeBody(t, x)[field].([]any)
			right := decodeBody(t, y)[field].([]any)
			i := 0
			for i < len(left) && i < len(right) && reflect.DeepEqual(left[i], right[i]) {
				i++
			}
			return i
		}
		count := func(body []byte) int { return len(decodeBody(t, body)[field].([]any)) }
		old, newBytes := common(legacy(b), legacy(c)), common(b, d)
		t.Logf("%s 共同前缀 %d → %d 字节，完整一致消息 %d → %d（上一请求共 %d 条）", field, old, newBytes, same(b, c), same(b, d), count(b))
		if newBytes <= old || newBytes != len(b)-2 || same(a, b) != count(a) || same(b, d) != count(b) || !reflect.DeepEqual(decodeBody(t, b)["instructions"], decodeBody(t, d)["instructions"]) || same(b, c) >= same(b, d) || !strings.Contains(string(d), "call_1") {
			t.Fatal("未保留完整协议前缀")
		}
	}
	req.RuntimeContext = "新的上下文\n"
	req.Input = req.RuntimeContext + "第二轮"
	changed, _ := s.turnHistory(ctx, req, 1, 5, items, specs)
	if changed[len(changed)-1].Content != req.Input {
		t.Fatal("上下文改变未追加")
	}
}

func TestWirePrefixProjectionReset(t *testing.T) {
	ctx := context.Background()
	s := SessionService{prefixes: newPrefixes()}
	req := aidto.SendMessageReq{UserID: 1, ProviderKey: "p", Model: "m", Input: "继续"}
	for _, folded := range []bool{false, true} {
		items := []aidto.SessionItem{{Kind: roleUser, Seq: 1, Content: "可见", Folded: folded, FoldedFrom: 1, FoldedTo: 2}, {Kind: roleUser, Seq: 4, Content: req.Input}}
		old, _ := prefixIdentity(ctx, req, 1, []aidto.SessionItem{{Seq: 1}}, nil)
		s.rememberPrefix(prefixPlan{key: old}, 3, "", nil, &aidto.ChatResult{Output: "旧快照"})
		prev, plan := s.turnHistory(ctx, req, 1, 4, items, nil)
		if prev[len(prev)-2].Content == "旧快照" {
			t.Fatal("复用了旧快照")
		}
		if !plan.reusable {
			t.Fatal("重建后仍禁用缓存")
		}
		memory := WrapUntrustedData("personal_memory", "本轮私密资料")
		transient := withTurnContext(prev, len(prev)-1, memory)
		if transient[len(transient)-2].Content != memory {
			t.Fatal("未向本轮注入记忆")
		}
		s.rememberPrefix(plan, 5, "", prev, &aidto.ChatResult{Output: "答复", Reasoning: "保存了结构"})
		items = append(items, aidto.SessionItem{Seq: 5, Kind: roleAssistant, Content: "答复"}, aidto.SessionItem{Seq: 6, Kind: roleUser, Content: req.Input})
		next, _ := s.turnHistory(ctx, req, 1, 6, items, nil)
		if next[len(next)-2].ReasoningContent != "保存了结构" {
			t.Fatal("重建后未恢复缓存")
		}
		for _, msg := range next {
			if strings.Contains(msg.Content, "本轮私密资料") {
				t.Fatal("跨轮保留了记忆")
			}
		}
	}
}

func TestWirePrefixMemoryRecall(t *testing.T) {
	ctx := context.Background()
	s := SessionService{prefixes: newPrefixes()}
	req := aidto.SendMessageReq{UserID: 1, ProviderKey: "p", Model: "custom", Input: "问"}
	var items []aidto.SessionItem
	var previous []aidto.ChatMessage
	for i, memory := range []string{"喜好一", "喜好一", "喜好一", "喜好二", ""} {
		seq := int64(i*2 + 1)
		items = append(items, aidto.SessionItem{Seq: seq, Kind: roleUser, Content: req.Input})
		history, plan := s.turnHistory(ctx, req, 1, seq, items, nil)
		req.MemoryContext = memory
		req.TurnAdvice = WrapUntrustedData("current_page", "临时页面")
		if i == 4 {
			req.TurnAdvice = WrapUntrustedData("page_selection", "新的引用")
		}
		wire := plan.requestMessages(history, len(history)-1, req, "")
		if i == 4 && (wire[len(wire)-1].Content != req.TurnAdvice || wire[len(wire)-2].Content != req.Input) {
			t.Fatal("新引用未进入本轮")
		}
		if i == 4 {
			for _, msg := range wire {
				if strings.Contains(msg.Content, "临时页面") {
					t.Fatal("重发了旧引用")
				}
			}
		}
		if i == 1 || i == 2 {
			if !reflect.DeepEqual(previous, wire[:len(previous)]) {
				t.Fatal("连续召回的记忆改变了前缀")
			}
		}
		if i == 3 && wire[len(wire)-2].Content != memory {
			t.Fatal("新记忆未移至新轮")
		}
		for _, msg := range wire {
			if strings.HasPrefix(msg.Content, "喜好") && msg.Content != memory {
				t.Fatal("召回了已删除的记忆")
			}
		}
		s.rememberPrefix(plan, seq+1, "", history, &aidto.ChatResult{Output: "答"})
		cached, ok := s.prefixes.Get(plan.key)
		if !ok {
			t.Fatal("未保存结构快照")
		}
		for _, msg := range cached.messages {
			if strings.Contains(msg.Content, "喜好") || strings.Contains(msg.Content, "临时页面") || strings.Contains(msg.Content, "新的引用") {
				t.Fatal("快照保存了记忆原文")
			}
		}
		previous = wire
		items = append(items, aidto.SessionItem{Seq: seq + 1, Kind: roleAssistant, Content: "答"})
	}
	for _, source := range []string{"knowledge_search", "personal_memory"} {
		secret := WrapUntrustedData(source, "已撤销的资料")
		items := []aidto.SessionItem{{Seq: 1, Kind: roleUser, Content: secret + "\n旧问题"}, {Seq: 2, Kind: roleTool, Content: "调用 " + source + "：已撤销的资料"}, {Seq: 3, Kind: roleTool, Content: secret}, {Seq: 4, Kind: roleUser, Content: "新问题"}}
		for _, msg := range sessionPrefix(items, "新问题", nil) {
			if strings.Contains(msg.Content, "已撤销的资料") {
				t.Fatal("重新发送了旧的临时召回")
			}
		}
	}
}

func TestWirePrefixRebuildAfterPrivateTools(t *testing.T) {
	for _, tool := range []string{"personal_memory", "knowledge_search"} {
		ctx := context.Background()
		s := SessionService{prefixes: newPrefixes()}
		req := aidto.SendMessageReq{UserID: 1, ProviderKey: "p", Model: "private-alias", Input: "本轮"}
		items := []aidto.SessionItem{{Seq: 1, Kind: roleUser, Content: req.Input}}
		history, plan := s.turnHistory(ctx, req, 1, 1, items, nil)
		secret := "私有工具内容"
		s.rememberPrefix(plan, 4, "", append(history, aidto.ChatMessage{Role: roleTool, Name: tool, Content: secret}), &aidto.ChatResult{Output: "答复"})
		if _, ok := s.prefixes.Get(plan.key); ok {
			t.Fatal("保存了私有工具轮次")
		}
		result := sessionItemOf(aimodel.AIEventEntity{Seq: 3, Kind: roleTool, Content: secret, Meta: map[string]any{"tool": tool}}, false)
		items = append(items, aidto.SessionItem{Seq: 2, Kind: roleTool, Content: "调用 " + tool + "：私有工具参数"}, result,
			aidto.SessionItem{Seq: 4, Kind: roleAssistant, Content: "答复"}, aidto.SessionItem{Seq: 5, Kind: roleUser, Content: req.Input})
		clean, plan := s.turnHistory(ctx, req, 1, 5, items, nil)
		if !plan.reusable {
			t.Fatal("历史工具请求永久禁用了前缀")
		}
		s.rememberPrefix(plan, 6, "", clean, &aidto.ChatResult{Output: "新答复", Reasoning: "结构保留"})
		items = append(items, aidto.SessionItem{Seq: 6, Kind: roleAssistant, Content: "新答复"}, aidto.SessionItem{Seq: 7, Kind: roleUser, Content: req.Input})
		next, _ := s.turnHistory(ctx, req, 1, 7, items, nil)
		if next[len(next)-2].ReasoningContent != "结构保留" {
			t.Fatal("重建后未复用")
		}
		for _, msg := range next {
			if strings.Contains(msg.Content, "私有工具") {
				t.Fatal("私有工具原文被复用")
			}
		}
	}
}
