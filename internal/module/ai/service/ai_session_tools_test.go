package aiservice_test

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	json "go_wp/pkg/jsonx"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
)

type stubToolProvider struct {
	specs  []aidto.ToolSpec
	text   string
	status aienums.ToolCallStatus
	err    error
	runs   []string
}

func (s *stubToolProvider) Specs() []aidto.ToolSpec { return s.specs }

func (s *stubToolProvider) Run(_ context.Context, _ int64, name, arguments string) (aiservice.ToolRunResult, error) {
	s.runs = append(s.runs, name+" "+arguments)
	if s.err != nil {
		return aiservice.ToolRunResult{}, s.err
	}
	return aiservice.ToolRunResult{Text: s.text, Status: s.status}, nil
}

func ordersSummarySpec() aidto.ToolSpec {
	return aidto.ToolSpec{
		Name:        "orders_summary",
		Description: "订单区间摘要",
		Parameters:  []byte(`{"type":"object","properties":{"projectId":{"type":"string"}},"required":["projectId"]}`),
	}
}

func responsesFunctionCall(callID, tool, args string) string {
	return `{"object":"response","status":"completed","output":[{"type":"function_call","call_id":"` +
		callID + `","name":"` + tool + `","arguments":` + jsonString(args) + `}]}`
}

func responsesAssistantText(text string) string {
	return `{"object":"response","status":"completed","output":[{"type":"message","role":"assistant",` +
		`"content":[{"type":"output_text","text":` + jsonString(text) + `}]}]}`
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func sessionChatUpstreamSeq(t *testing.T, svc *aiservice.Service, payloads ...string) <-chan string {
	t.Helper()
	bodies := make(chan string, 64)
	idx := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies <- string(raw)
		body := payloads[len(payloads)-1]
		if idx < len(payloads) {
			body = payloads[idx]
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	addr := srv.Listener.Addr().String()
	svc.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}})
	return bodies
}

func sendWithTools(t *testing.T, sess *aiservice.SessionService, key string) *aidto.SendMessageResult {
	t.Helper()
	res, err := sess.SendMessage(context.Background(), aidto.SendMessageReq{
		SessionKey:  key,
		ProviderKey: "sess-tools",
		Model:       "muse-spark-1.3-contributor",
		Input:       "今天有多少单",
		UserID:      testUserID,
	})
	if err != nil {
		t.Fatalf("发消息失败：%v", err)
	}
	return res
}

func TestSessionChatToolRoundTrip(t *testing.T) {
	tools := &stubToolProvider{specs: []aidto.ToolSpec{ordersSummarySpec()}, text: "区间内 120 单"}
	sess, svc := newSessionChatServiceWired(t, sessionChatWiring{Tools: tools})
	newChatProvider(t, svc, "sess-tools", aienums.ProtocolOpenAIResponses)

	bodies := sessionChatUpstreamSeq(t, svc,
		responsesFunctionCall("call_1", "orders_summary", `{"projectId":"p1"}`),
		`{"object":"response","status":"completed","output_text":"今天有 120 单"}`,
	)

	res := sendWithTools(t, sess, "tools-key-1")

	if len(tools.runs) != 1 {
		t.Fatalf("工具应被调用 1 次，实际 %v", tools.runs)
	}
	if tools.runs[0] != `orders_summary {"projectId":"p1"}` {
		t.Fatalf("工具入参被改动：%q", tools.runs[0])
	}

	first := waitBody(t, bodies)
	if !strings.Contains(first, `"tools"`) || !strings.Contains(first, "orders_summary") {
		t.Fatalf("第一次请求应带工具声明：%s", first)
	}
	second := waitBody(t, bodies)
	for _, want := range []string{`"function_call"`, `"call_id":"call_1"`, `"function_call_output"`, "区间内 120 单"} {
		if !strings.Contains(second, want) {
			t.Fatalf("第二次请求应含 %s，实得：%s", want, second)
		}
	}

	events := listSessionEvents(t, sess, res.Session.ID)
	slices.SortFunc(events, func(a, b aidto.SessionEventItem) int { return cmp.Compare(a.Seq, b.Seq) })
	got := make([]string, 0, len(events))
	for _, e := range events {
		got = append(got, e.Kind)
	}
	want := []string{"user", "tool", "tool", "assistant"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("事件序列 = %v，期望 %v", got, want)
	}
	if !strings.Contains(events[1].Content, "orders_summary") {
		t.Fatalf("调用事件的正文应写明调了哪个工具：%q", events[1].Content)
	}
	if events[2].Content != "区间内 120 单" {
		t.Fatalf("结果事件正文 = %q", events[2].Content)
	}

	if len(res.ToolEvents) != 2 || res.ToolEvents[0].Kind != "tool" {
		t.Fatalf("ToolEvents = %+v", res.ToolEvents)
	}
}

func TestSessionChatToolRoundsCapped(t *testing.T) {
	tools := &stubToolProvider{specs: []aidto.ToolSpec{ordersSummarySpec()}, text: "又一轮"}
	sess, svc := newSessionChatServiceWired(t, sessionChatWiring{Tools: tools})
	newChatProvider(t, svc, "sess-tools", aienums.ProtocolOpenAIResponses)

	bodies := sessionChatUpstreamSeq(t, svc, responsesFunctionCall("call_x", "orders_summary", `{}`))

	_, err := sess.SendMessage(context.Background(), aidto.SendMessageReq{
		SessionKey:  "tools-key-cap",
		ProviderKey: "sess-tools",
		Model:       "muse-spark-1.3-contributor",
		Input:       "一直查",
		UserID:      testUserID,
	})
	if !errors.Is(err, aiservice.ErrSessionToolRoundsExceeded) {
		t.Fatalf("应回轮次超限，实得 %v", err)
	}

	events := listSessionEvents(t, sess, 1)
	toolEvents := 0
	for _, e := range events {
		if e.Kind == "tool" {
			toolEvents++
		}
	}
	if toolEvents != 50 {
		t.Fatalf("工具事件应为 25 轮 × 2 = 50 条，实际 %d 条（事件：%d）", toolEvents, len(events))
	}

	for _, e := range events {
		if e.Kind == "assistant" {
			t.Fatal("超限时不该写入 assistant 事件")
		}
	}

	var last string
	for {
		select {
		case b := <-bodies:
			last = b
			continue
		default:
		}
		break
	}
	if last == "" {
		t.Fatal("没有捕获到末轮请求体")
	}
	if strings.Contains(last, `"tools"`) {
		t.Errorf("末轮必须收回工具，实得请求体：%s", last)
	}
}

func TestSessionChatManyToolsStillAnswers(t *testing.T) {
	tools := &stubToolProvider{specs: []aidto.ToolSpec{ordersSummarySpec()}, text: "查到了"}
	sess, svc := newSessionChatServiceWired(t, sessionChatWiring{Tools: tools})
	newChatProvider(t, svc, "sess-tools", aienums.ProtocolOpenAIResponses)

	payloads := make([]string, 0, 6)
	for i := 0; i < 5; i++ {
		payloads = append(payloads, responsesFunctionCall("call_x", "orders_summary", `{}`))
	}
	payloads = append(payloads, responsesAssistantText("今天 5 单"))
	sessionChatUpstreamSeq(t, svc, payloads...)

	res, err := sess.SendMessage(context.Background(), aidto.SendMessageReq{
		SessionKey:  "tools-key-many",
		ProviderKey: "sess-tools",
		Model:       "muse-spark-1.3-contributor",
		Input:       "今天有多少单",
		UserID:      testUserID,
	})
	if err != nil {
		t.Fatalf("5 步任务不该失败：%v", err)
	}
	if !strings.Contains(res.AssistantEvent.Content, "今天 5 单") {
		t.Errorf("没有拿到最终回答：%+v", res.AssistantEvent)
	}
	if len(res.ToolEvents) != 10 {
		t.Errorf("5 次工具往返应有 10 条事件，实得 %d", len(res.ToolEvents))
	}
}

func TestSessionChatToolFailureKeepsConversation(t *testing.T) {
	tools := &stubToolProvider{
		specs: []aidto.ToolSpec{ordersSummarySpec()},
		err:   errors.New("db down: password=xxx"),
	}
	sess, svc := newSessionChatServiceWired(t, sessionChatWiring{Tools: tools})
	newChatProvider(t, svc, "sess-tools", aienums.ProtocolOpenAIResponses)

	bodies := sessionChatUpstreamSeq(t, svc,
		responsesFunctionCall("call_1", "orders_summary", `{}`),
		`{"object":"response","status":"completed","output_text":"查询失败了，请稍后再试"}`,
	)

	res := sendWithTools(t, sess, "tools-key-fail")

	_ = waitBody(t, bodies)
	second := waitBody(t, bodies)

	if strings.Contains(second, "db down") || strings.Contains(second, "password") {
		t.Fatalf("工具失败原文不该回灌给模型：%s", second)
	}
	if !strings.Contains(second, "tool orders_summary failed: status=failed, error="+aienums.ErrToolRunFailed) {
		t.Fatalf("应回灌工具失败事实，实得：%s", second)
	}

	events := listSessionEvents(t, sess, res.Session.ID)
	slices.SortFunc(events, func(a, b aidto.SessionEventItem) int { return cmp.Compare(a.Seq, b.Seq) })
	if events[2].Content != "tool orders_summary failed: status=failed, error="+aienums.ErrToolRunFailed {
		t.Fatalf("结果事件正文 = %q", events[2].Content)
	}
}

func TestSessionChatWithoutToolsOmitsToolsField(t *testing.T) {
	sess, svc := newSessionChatService(t)
	newChatProvider(t, svc, "sess-tools", aienums.ProtocolOpenAIResponses)
	bodies := sessionChatUpstreamSeq(t, svc, `{"object":"response","status":"completed","output_text":"好的"}`)

	sendWithTools(t, sess, "tools-key-none")

	body := waitBody(t, bodies)
	if strings.Contains(body, `"tools"`) {
		t.Fatalf("未接工具时不该带 tools：%s", body)
	}
	if strings.Contains(body, "orders_summary") {
		t.Fatalf("未接工具时不该出现工具名：%s", body)
	}
}

func TestFabGuideHistoryAndToolIsolation(t *testing.T) {
	ctx := context.Background()
	tools := &stubToolProvider{specs: []aidto.ToolSpec{ordersSummarySpec()}}
	sess, svc := newSessionChatServiceWired(t, sessionChatWiring{Tools: tools})
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Access: func(uid int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: uid == testUserID}, nil
	}}})
	newChatProvider(t, svc, "fab-guide", aienums.ProtocolOpenAIResponses)
	bodies := sessionChatUpstreamSeq(t, svc,
		responsesAssistantText("已进入商品列表"),
		responsesAssistantText("核对商品类型"),
		responsesFunctionCall("a", "orders_summary", "{}"),
		responsesFunctionCall("b", "orders_summary", "{}"),
	)
	form := &aidto.FabAskFormReq{Guide: true, CtxTitle: "商品列表的筛选区", Quote: "这次临时选区"}
	req, _, err := svc.FabInput(ctx, testUserID, form, "如何添加第一件商品")
	if err != nil {
		t.Fatal(err)
	}
	req.ProviderKey, req.Model = "fab-guide", "muse"
	_, err = sess.AppendEvent(ctx, aidto.AppendEventReq{SessionKey: req.SessionKey, UserID: testUserID, Kind: "user", Content: "之前业务内容", ProviderKey: req.ProviderKey, ModelID: req.Model})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if i == 1 {
			form.CtxTitle, form.Quote = "新建商品的操作区", ""
			req, _, err = svc.FabInput(ctx, testUserID, form, "接下来呢")
			if err != nil {
				t.Fatal(err)
			}
			req.ProviderKey, req.Model = "fab-guide", "muse"
		} else if i == 3 {
			form.Guide, form.Writing = false, true
			req, _, err = svc.FabInput(ctx, testUserID, form, "起草一段文案")
			if err != nil {
				t.Fatal(err)
			}
			req.ProviderKey, req.Model = "fab-guide", "muse"
		}
		_, err = sess.SendMessage(ctx, req)
		if i < 2 && err != nil || i >= 2 && !errors.Is(err, aiservice.ErrSessionChatEmptyReply) {
			t.Fatalf("第 %d 轮结果异常 %v", i, err)
		}
		raw := waitBody(t, bodies)
		if strings.Contains(raw, `"tools"`) || len(tools.runs) > 0 {
			t.Fatalf("第 %d 轮不应声明或执行工具 %v", i, tools.runs)
		}
		if i == 3 && (strings.Contains(raw, "之前业务内容") || strings.Contains(raw, "如何添加第一件商品") || strings.Contains(raw, "这次临时选区") || !strings.Contains(raw, "起草一段文案")) {
			t.Fatal("填表不应回放历史业务内容、先前讲解或旧选区")
		}
		if i == 0 && (!strings.Contains(raw, "这次临时选区") || !strings.Contains(raw, "库存预警") || strings.Contains(raw, "之前业务内容")) {
			t.Fatal("讲解应携带选区和后台手册，并隔离普通历史")
		}
		if i == 1 && (!strings.Contains(raw, "已进入商品列表") || !strings.Contains(raw, "如何添加第一件商品") || !strings.Contains(raw, "新建商品的操作区") || strings.Contains(raw, "这次临时选区") || strings.Contains(raw, "商品列表的筛选区")) {
			t.Fatal("跨页仅应保留讲解问答，位置及引用必须更新")
		}
	}
}

// 在 HTTP 传输边界检查两种真实供应商协议的流式请求，不依靠模型能否恰好说中某一句文案。
func TestFabWritingPolicyOnStreamWire(t *testing.T) {
	ctx := context.Background()
	sess, svc := newSessionChatService(t)
	for _, protocol := range []string{aienums.ProtocolOpenAIChatCompletions, aienums.ProtocolOpenAIResponses} {
		key := "write-" + strings.ReplaceAll(protocol, "_", "-")
		newChatProvider(t, svc, key, protocol)
		var wire []byte
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var err error
			wire, err = io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			data := "data: " + `{"choices":[{"delta":{"content":"建议值"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
			if protocol == aienums.ProtocolOpenAIResponses {
				data = "event: response.output_text.delta\ndata: " + `{"type":"response.output_text.delta","delta":"建议值"}` + "\n\nevent: response.completed\ndata: " + `{"type":"response.completed","response":{"status":"completed"}}` + "\n\n"
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
		})}
		svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Access: func(int64) (aiservice.WorkbenchAccess, error) { return aiservice.WorkbenchAccess{Chat: true}, nil }}, HTTPClient: client})
		for _, tc := range []struct{ input, quote string }{
			{"润色商品标题，保留已有功能", "自动浇水花盆"},
			{"仅返回 12 至 96 的整数像素值并带 px 单位，例如 24px。", ""},
			{"仅返回 100 至 900 之间的一个整百数字，例如 600。", ""},
		} {
			wire = nil
			req, _, err := svc.FabInput(ctx, testUserID, &aidto.FabAskFormReq{Writing: true, Block: true, Quote: tc.quote}, tc.input)
			if err != nil {
				t.Fatal(err)
			}
			req.ProviderKey, req.Model = key, "muse"
			if _, err = sess.SendMessageStream(ctx, req, func(aiservice.StreamEvent) {}); err != nil {
				t.Fatalf("%s 写作流请求失败 %v", protocol, err)
			}
			var body struct {
				Stream       bool   `json:"stream"`
				Instructions string `json:"instructions"`
				Messages     []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err = json.Unmarshal(wire, &body); err != nil || !body.Stream || !strings.Contains(string(wire), tc.input) || strings.Contains(string(wire), `"tools"`) {
				t.Fatalf("%s 流式请求或字段要求不正确 %v", protocol, err)
			}
			policy := body.Instructions
			if protocol == aienums.ProtocolOpenAIChatCompletions {
				if len(body.Messages) < 2 || body.Messages[0].Role != "system" {
					t.Fatal("缺少首条系统指令")
				}
				policy = body.Messages[0].Content
			}
			for _, want := range []string{"明确提供的事实", "不增加事实", "免维护", "免打理", "时效", "效果", "促销", "认证", "字号", "字重", "单个合法值"} {
				if !strings.Contains(policy, want) {
					t.Fatalf("%s 最终系统指令缺少 %q", protocol, want)
				}
			}
			if strings.Contains(policy, "自动浇水花盆") || strings.Contains(string(wire), "自动浇水花盆") != (tc.quote != "") || strings.Contains(string(wire), "建议值") {
				t.Fatalf("%s 当前素材必须与系统约束隔离，不得回传上次原文或回复", protocol)
			}
		}
	}
}
