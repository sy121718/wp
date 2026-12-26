package feature

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 仅替换模型网络传输。生产供应商目录、工具循环、策略、任务与计量都走模块装配。
type workbenchTransport struct {
	calls int
}

func (up *workbenchTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err = errors.Join(err, r.Body.Close()); err != nil {
		return nil, err
	}
	var body struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
		Tools  []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if r.Method != "POST" || r.URL.Host != "93.184.216.34" || !strings.HasSuffix(r.URL.Path, "/chat/completions") ||
		r.Header.Get("Authorization") != "Bearer "+testPlainKey || body.Model != "native-model" || !body.Stream {
		return nil, errors.New("供应商、密钥、模型或流式请求不匹配")
	}
	found := false
	for _, tool := range body.Tools {
		if tool.Function.Name == "personal_memory" {
			found = true
		}
	}
	if !found {
		return nil, errors.New("未向模型提供记忆工具")
	}
	up.calls++
	var delta string
	switch up.calls {
	case 1:
		delta = `{"tool_calls":[{"index":0,"id":"read_memory","type":"function","function":{"name":"personal_memory","arguments":"{\"action\":\"list\"}"}}]}`
	case 2:
		if !strings.Contains(string(raw), "当前范围还没有个人记忆") {
			return nil, errors.New("未收到真实工具结果")
		}
		delta = `{"content":"当前没有个人记忆。"}`
	case 3:
		if !strings.Contains(string(raw), "当前没有个人记忆。") || !strings.Contains(string(raw), "总结上一轮") {
			return nil, errors.New("未复用同一会话上下文")
		}
		delta = `{"content":"摘要已完成。"}`
	default:
		return nil, errors.New("额外模型请求")
	}
	stream := `data: {"choices":[{"delta":` + delta + `}]}

data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":8,"total_tokens":128,"prompt_tokens_details":{"cached_tokens":96}}}

data: [DONE]

`
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
}

func TestWorkbenchNativeHTTP(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	for _, rule := range [][4]string{{"1", "/api/ai/chat", "POST", "ai:chat"}, {"1", "/api/ai/session/events", "GET", "ai:history"}, {"2", "/api/ai/session/events", "GET", "ai:history"}} {
		if _, err := enforcer.AddPolicy(rule[0], rule[1], rule[2], rule[3]); err != nil {
			t.Fatal(err)
		}
	}
	router := web.New(nil)
	view.InstallOnRouter(router)
	uid := int64(1)
	router.Use(func(c *web.Ctx) { c.Set("user_id", uid); c.Next() })
	module := aihttp.NewAIModule(aihttp.AIDeps{Platform: &platform.Platform{
		DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin"),
	}, Secret: testCipherSecret})
	module.Setup()
	module.LinkOpenAPIRuntime(router)
	up := new(workbenchTransport)
	module.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: up}})
	provider, err := module.Service.SaveProvider(ctx, &aidto.SaveProviderReq{
		ProviderKey: "native-gateway", DisplayName: "自接网关", BaseURL: sessionSendBaseURL,
		Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = module.Service.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version,
		Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000}}}); err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		var payload string
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			payload = string(raw)
		}
		request := httptest.NewRequest(method, "/admin/ai/workbench/"+path, strings.NewReader(payload))
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, request)
		if rec.Code != status || strings.Contains(rec.Body.String(), testPlainKey) || strings.Contains(rec.Body.String(), sessionSendBaseURL) {
			t.Fatalf("%s %s 预期 %d，实际 %d，或返回了私有供应商配置", method, path, status, rec.Code)
		}
		return rec
	}
	uid = 2
	serve("GET", "bootstrap", nil, 403)
	uid = 1
	serve("GET", "bootstrap?projectId=forbidden", nil, 403)
	var boot struct {
		Data aidto.WorkbenchBootstrapResp `json:"data"`
	}
	if err := json.Unmarshal(serve("GET", "bootstrap", nil, 200).Body.Bytes(), &boot); err != nil {
		t.Fatal(err)
	}
	tools := map[string]bool{}
	for _, tool := range boot.Data.Tools {
		tools[tool.Name] = true
	}
	if boot.Data.DefaultProvider != "native-gateway" || boot.Data.DefaultModel != "native-model" ||
		!tools["personal_memory"] || !tools["reference_page"] || tools["knowledge_search"] || up.calls != 0 {
		t.Fatalf("初始化目录或工具范围不符 %+v", boot.Data)
	}

	req := aidto.WorkbenchStreamReq{ProviderKey: boot.Data.DefaultProvider, Model: boot.Data.DefaultModel,
		ExecutionMode: "readonly", AssistMode: "standard", Input: "列出我的记忆"}
	for round := 1; round <= 2; round++ {
		rec := serve("POST", "stream", req, 200)
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") || !rec.Flushed {
			t.Fatal("不是已刷新的 SSE 响应")
		}
		var frames []aidto.WorkbenchStreamChunk
		var text strings.Builder
		var toolCalls int
		for _, frame := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n\n") {
			var ev aidto.WorkbenchStreamChunk
			if err := json.Unmarshal([]byte(strings.TrimPrefix(frame, "data: ")), &ev); err != nil {
				t.Fatal(err)
			}
			if ev.Kind == "error" || ev.Kind == "assist_error" {
				t.Fatalf("第 %d 轮异常 %s，上游请求数 %d", round, ev.Text, up.calls)
			}
			if ev.Kind == "text" {
				text.WriteString(ev.Text)
			}
			if ev.Kind == "tool" && strings.Contains(ev.Text, "personal_memory") {
				toolCalls++
			}
			frames = append(frames, ev)
		}
		first, last := frames[0], frames[len(frames)-1]
		if first.Kind != "meta" || last.Kind != "done" || first.TaskID == "" || first.TaskID != last.TaskID || last.SessionID <= 0 ||
			last.ProviderKey != req.ProviderKey || last.Model != req.Model || last.Text != text.String() || last.Text == "" ||
			last.Telemetry == nil || last.Telemetry.Turns != round || last.Telemetry.ToolSteps != 1 || toolCalls != 2-round ||
			last.Telemetry.CallCount != round+1 || last.Telemetry.TotalTokens != int64(round+1)*128 || last.Telemetry.CacheHitPct != 80 {
			t.Fatalf("第 %d 轮流式帧不完整 %+v", round, frames)
		}
		if round == 2 && (req.TaskID != last.TaskID || req.SessionID != last.SessionID) {
			t.Fatal("续问切换了会话或任务")
		}
		req.TaskID, req.SessionID, req.Input = last.TaskID, last.SessionID, "总结上一轮"
	}
	path := "tasks/" + req.TaskID + "/turns"
	uid = 2
	denied := serve("GET", path, nil, 403)
	if strings.Contains(denied.Body.String(), "摘要已完成") {
		t.Fatal("跨账号返回了会话正文")
	}
	uid = 1
	var data struct {
		Data aidto.WorkbenchTurnsResp `json:"data"`
	}
	if err = json.Unmarshal(serve("GET", path, nil, 200).Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	out := data.Data
	if out.Task == nil || out.Task.ID != req.TaskID || out.Task.Status != "completed" || out.SessionID != req.SessionID ||
		!out.CanSend || len(out.Items) == 0 || out.Items[len(out.Items)-1].Content != "摘要已完成。" || out.Telemetry == nil || up.calls != 3 {
		t.Fatalf("恢复对话不符 %+v", out)
	}
	tel := out.Telemetry
	if tel.Turns != 2 || tel.ToolSteps != 1 || tel.CallCount != 3 || tel.TotalTokens != 384 || tel.TotalInputTokens != 360 ||
		tel.TotalOutputTokens != 24 || tel.CachedTokens != 288 || tel.UncachedTokens != 72 || tel.CacheHitPct != 80 {
		t.Fatalf("用量统计不符 %+v", tel)
	}
}
