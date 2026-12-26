package aiservice_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestChatEffortFallbackAndContextLengthDetection(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	svc := aiservice.NewService(db, "test-secret-0123456789abcdef", nil)
	if _, err := svc.SaveProvider(ctx, &aidto.SaveProviderReq{
		ProviderKey: "openai",
		DisplayName: "OpenAI",
		BaseURL:     "https://93.184.216.34",
		Protocol:    aienums.ProtocolOpenAIChatCompletions,
		APIKey:      "sk-test",
	}); err != nil {
		t.Fatal(err)
	}

	calls := 0
	var seenBodies []string
	svc.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		seenBodies = append(seenBodies, string(raw))
		if calls == 1 {
			return &http.Response{
				StatusCode: 400,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"Unknown parameter: 'reasoning_effort'"}}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`)),
		}, nil
	})}})

	res, err := svc.Chat(ctx, &aidto.ChatReq{
		ProviderKey:     "openai",
		Model:           "deepseek-chat",
		Messages:        []aidto.ChatMessage{{Role: "user", Content: "ping"}},
		ReasoningEffort: "high",
	})
	if err != nil {
		t.Fatalf("expected fallback retry to succeed, got %v", err)
	}
	if calls != 2 || res.Output != "ok" {
		t.Fatalf("unexpected fallback result: calls=%d output=%q", calls, res.Output)
	}
	if !strings.Contains(seenBodies[0], "reasoning_effort") || strings.Contains(seenBodies[1], "reasoning_effort") {
		t.Fatalf("expected 1st call with reasoning_effort and 2nd without: %v", seenBodies)
	}

	svc.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 400,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":"context_length_exceeded","message":"maximum context length exceeded"}}`)),
		}, nil
	})}})
	_, err = svc.Chat(ctx, &aidto.ChatReq{
		ProviderKey: "openai",
		Model:       "deepseek-chat",
		Messages:    []aidto.ChatMessage{{Role: "user", Content: "huge"}},
	})
	if !errors.Is(err, aiservice.ErrContextLengthExceeded) {
		t.Fatalf("expected ErrContextLengthExceeded, got %v", err)
	}

	var prov aimodel.AIProviderEntity
	if err := db.First(&prov).Error; err != nil {
		t.Fatal(err)
	}
	if win := svc.ContextWindowOf(ctx, "nonexistent", "m"); win != 128000 {
		t.Fatalf("expected default 128000 window, got %d", win)
	}
}

type fakeWorkbenchChat struct {
	calls        int
	failFirstCtx bool
	summary      string
}

func (f *fakeWorkbenchChat) Chat(_ context.Context, _ *aidto.ChatReq) (*aidto.ChatResult, error) {
	f.calls++
	if f.summary != "" {
		return &aidto.ChatResult{Output: f.summary, Protocol: aienums.ProtocolOpenAIChatCompletions}, nil
	}
	if f.failFirstCtx {
		f.failFirstCtx = false
		return nil, aiservice.ErrContextLengthExceeded
	}
	return &aidto.ChatResult{Output: "recovered answer", Protocol: aienums.ProtocolOpenAIChatCompletions}, nil
}

func (f *fakeWorkbenchChat) ChatStream(ctx context.Context, req *aidto.ChatReq, onDelta func(aiservice.StreamDelta)) (*aidto.ChatResult, error) {
	res, err := f.Chat(ctx, req)
	if err != nil {
		return nil, err
	}
	if onDelta != nil {
		onDelta(aiservice.StreamDelta{Text: res.Output})
	}
	return res, nil
}

func (f *fakeWorkbenchChat) ContextWindowOf(context.Context, string, string) int64 { return 2000 }

func TestContextStatusAndThreeCompactionModes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	fakeChat := &fakeWorkbenchChat{summary: "摘要：保留了订单与商品关键 ID"}
	sessSvc := aiservice.NewSessionService(db, fakeChat, nil, nil, nil, nil)

	sess, err := sessSvc.EnsureSession(ctx, "wb-compact-test", "openai", "gpt-5", "compact test", 1)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
			SessionID:   sess.ID,
			Kind:        string(aienums.EventKindUser),
			Content:     strings.Repeat("业务事实记录", 400),
			UserID:      1,
			ProviderKey: "openai",
			ModelID:     "gpt-5",
		}); err != nil {
			t.Fatal(err)
		}
	}

	cs, err := sessSvc.ContextStatus(ctx, sess.ID, 1, "openai", "gpt-5", 100000)
	if err != nil {
		t.Fatal(err)
	}
	if cs.ConversationTokens <= 0 || cs.UsedTokens != cs.SystemToolsTokens+cs.ConversationTokens {
		t.Fatalf("unexpected context breakdown: %+v", cs)
	}

	man, err := sessSvc.AutoCompactSession(ctx, sess.ID, 1, "openai", "gpt-5", "manual", 6, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if !man.Compacted || man.Trigger != "manual" || man.Context.CompactCount != 1 {
		t.Fatalf("expected manual compact to succeed, got %+v", man)
	}

	passiveChat := &fakeWorkbenchChat{failFirstCtx: true}
	sessSvc2 := aiservice.NewSessionService(db, passiveChat, nil, nil, nil, nil)
	autoOff := false
	var events []string
	res, err := sessSvc2.SendMessageStream(ctx, aidto.SendMessageReq{
		SessionID:   sess.ID,
		ProviderKey: "openai",
		Model:       "gpt-5",
		Input:       "继续分析刚才的结果",
		AutoCompact: &autoOff,
		UserID:      1,
	}, func(ev aiservice.StreamEvent) {
		events = append(events, ev.Kind)
	})
	if err != nil {
		t.Fatalf("expected passive compact retry to succeed, got %v", err)
	}
	if res.AssistantEvent.Content != "recovered answer" {
		t.Fatalf("unexpected assistant answer: %q", res.AssistantEvent.Content)
	}
	sawCompact := false
	for _, k := range events {
		if k == "compact" {
			sawCompact = true
		}
	}
	if !sawCompact {
		t.Fatalf("expected compact stream event during passive recovery, got %v", events)
	}
}

func TestRewindTelemetryAndExportSession(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	callPort := aiservice.NewCallLogPort(db)
	toolPort := aiservice.NewToolCallLogPort(db)
	sessSvc := aiservice.NewSessionService(db, &fakeWorkbenchChat{}, nil, callPort, toolPort, toolPort)

	sess, err := sessSvc.EnsureSession(ctx, "wb-rewind-export", "deepseek", "deepseek-flash", "rewind test", 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindUser), Content: "第一轮提问",
		UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindAssistant), Content: "第一轮回答",
		UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindUser), Content: "（内部上下文）\n第二轮提问",
		Meta: map[string]any{"userText": "第二轮提问"}, UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindTool), Content: "调用 call_api",
		Meta: map[string]any{"phase": "call", "tool": "call_api"}, UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessSvc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindAssistant), Content: "第二轮回答",
		UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
	}); err != nil {
		t.Fatal(err)
	}
	visible, err := sessSvc.VisibleEvents(ctx, sess.ID, 7)
	if err != nil || len(visible) != 5 || visible[2].Content != "第二轮提问" {
		t.Fatalf("会话回放应返回原始提问，事件数 %d，错误 %v", len(visible), err)
	}
	if err := callPort.Insert(ctx, &aimodel.AICallLogEntity{
		SessionID: sess.ID, UserID: 7, ProviderKey: "deepseek", ModelID: "deepseek-flash",
		Protocol: "openai_chat_completions", InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200,
		CachedTokens: 800, CachedReported: true, UsageReported: true, LatencyMs: 2000, Status: "ok",
	}); err != nil {
		t.Fatal(err)
	}

	tel, err := sessSvc.SessionTelemetry(ctx, sess.ID, 7)
	if err != nil {
		t.Fatal(err)
	}
	if tel.Turns != 2 || tel.ToolSteps != 1 || tel.CallCount != 1 || tel.CacheHitPct != 80 || tel.TokensPerSec != 100 {
		t.Fatalf("unexpected telemetry: %+v", tel)
	}

	rw, err := sessSvc.RewindLastTurn(ctx, sess.ID, 7, "deepseek", "deepseek-flash", 1000000)
	if err != nil {
		t.Fatal(err)
	}
	if !rw.Rewound || rw.RestoredInput != "第二轮提问" {
		t.Fatalf("unexpected rewind resp: %+v", rw)
	}
	if len(rw.Items) != 2 || rw.Items[0].Content != "第一轮提问" || rw.Items[1].Content != "第一轮回答" {
		t.Fatalf("rewind should hide last turn cleanly, got %+v", rw.Items)
	}
	if rw.Telemetry == nil || rw.Telemetry.Turns != 1 || rw.Telemetry.ToolSteps != 0 || rw.Telemetry.TotalTokens != 0 {
		t.Fatalf("rewind should exclude rewound turn telemetry, got %+v", rw.Telemetry)
	}

	rw2, err := sessSvc.RewindLastTurn(ctx, sess.ID, 7, "deepseek", "deepseek-flash", 1000000)
	if err != nil {
		t.Fatal(err)
	}
	if !rw2.Rewound || rw2.Telemetry == nil || rw2.Telemetry.Turns != 0 || rw2.Telemetry.TotalTokens != 0 || rw2.Telemetry.TokensPerSec != 0 || rw2.Telemetry.HasCacheStats {
		t.Fatalf("rewinding all visible turns should zero telemetry, got %+v", rw2)
	}

	exp, err := sessSvc.ExportSession(ctx, sess.ID, 7, nil, 1000000)
	if err != nil {
		t.Fatal(err)
	}
	// 原始审计日志不删库：5 条业务事件 + 2 条 rewind note = 7 条。
	if len(exp.Events) != 7 || len(exp.Calls) != 1 || exp.Session.ID != sess.ID {
		t.Fatalf("unexpected export payload: events=%d calls=%d", len(exp.Events), len(exp.Calls))
	}
}

func TestTaskSessionArchiveAndRestore(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	taskSvc := aiservice.NewTaskService(db)

	created, err := taskSvc.Create(ctx, 42, &aidto.TaskCreateReq{Goal: "测试归档会话", Lang: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}

	active, err := taskSvc.ListWithCounts(ctx, 42, "", "", "", "0", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(active.Tasks) != 1 || active.ArchivedCount != 0 || active.Tasks[0].Archived {
		t.Fatalf("expected 1 active unarchived session, got %+v", active)
	}

	archResp, err := taskSvc.SetArchived(ctx, 42, created.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !archResp.Archived || archResp.SessionID <= 0 {
		t.Fatalf("expected archived=true and session created, got %+v", archResp)
	}

	afterArchActive, err := taskSvc.ListWithCounts(ctx, 42, "", "", "", "0", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterArchActive.Tasks) != 0 || afterArchActive.ArchivedCount != 1 {
		t.Fatalf("archived session should leave active list, got %+v", afterArchActive)
	}

	archList, err := taskSvc.ListWithCounts(ctx, 42, "", "", "", "1", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(archList.Tasks) != 1 || !archList.Tasks[0].Archived {
		t.Fatalf("expected 1 session in archived list, got %+v", archList)
	}

	restored, err := taskSvc.SetArchived(ctx, 42, created.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Archived {
		t.Fatalf("expected archived=false after restore, got %+v", restored)
	}

	afterRestore, err := taskSvc.ListWithCounts(ctx, 42, "", "", "", "0", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterRestore.Tasks) != 1 || afterRestore.ArchivedCount != 0 {
		t.Fatalf("expected session restored to active list, got %+v", afterRestore)
	}
}
