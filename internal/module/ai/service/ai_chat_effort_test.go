package aiservice

import (
	"context"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
)

func TestReasoningEffortSerializationAndNormalization(t *testing.T) {
	msgs := []aidto.ChatMessage{{Role: "user", Content: "hi"}}

	bAuto, err := buildChatCompletionsBodyWithEffort("gpt-5", msgs, nil, 0, false, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bAuto), "reasoning_effort") {
		t.Fatalf("auto effort must omit reasoning_effort: %s", string(bAuto))
	}

	bHigh, err := buildChatCompletionsBodyWithEffort("gpt-5", msgs, nil, 0, false, "xhigh")
	if err != nil {
		t.Fatal(err)
	}
	var chatPayload map[string]any
	if err := json.Unmarshal(bHigh, &chatPayload); err != nil {
		t.Fatal(err)
	}
	if chatPayload["reasoning_effort"] != "high" {
		t.Fatalf("expected reasoning_effort=high for xhigh, got %v", chatPayload["reasoning_effort"])
	}

	bResp, err := buildResponsesBodyWithEffort("gpt-5", msgs, nil, 0, false, "medium")
	if err != nil {
		t.Fatal(err)
	}
	var respPayload map[string]any
	if err := json.Unmarshal(bResp, &respPayload); err != nil {
		t.Fatal(err)
	}
	rObj, _ := respPayload["reasoning"].(map[string]any)
	if rObj["effort"] != "medium" {
		t.Fatalf("expected reasoning.effort=medium, got %v", respPayload["reasoning"])
	}
}

func TestExecutionModeGuardsWriteRoutes(t *testing.T) {
	p := NewOpenAPIToolProvider(nil, nil)

	res, err := p.runCallAPI(WithToolExecutionMode(context.Background(), ExecModeReadOnly), 1,
		`{"method":"POST","path":"/api/v1/pages/123","body":{"title":"x"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != aienums.ToolCallStatusForbidden || !strings.Contains(res.Text, "READONLY_MODE") {
		t.Fatalf("expected READONLY_MODE block, got status=%s text=%s", res.Status, res.Text)
	}

	res, err = p.runCallAPI(WithToolExecutionMode(context.Background(), ExecModeDraftOnly), 1,
		`{"method":"POST","path":"/api/v1/pages/123/publish","body":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != aienums.ToolCallStatusForbidden || !strings.Contains(res.Text, "DRAFT_ONLY_MODE") {
		t.Fatalf("expected DRAFT_ONLY_MODE block on publish, got status=%s text=%s", res.Status, res.Text)
	}

	res, err = p.runCallAPI(WithToolExecutionMode(context.Background(), ExecModeDraftOnly), 1,
		`{"method":"DELETE","path":"/api/v1/pages/123","body":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != aienums.ToolCallStatusForbidden || !strings.Contains(res.Text, "DRAFT_ONLY_MODE") {
		t.Fatalf("expected DRAFT_ONLY_MODE block on DELETE, got status=%s text=%s", res.Status, res.Text)
	}
}

func TestBuildChatCompletionsEchoesReasoningContent(t *testing.T) {
	msgs := []aidto.ChatMessage{
		{Role: "user", Content: "创建商品"},
		{
			Role:             "assistant",
			Content:          "",
			ReasoningContent: "先查询品牌列表",
			ToolCalls: []aidto.ToolCall{
				{ID: "call_1", Name: "call_api", Arguments: `{"method":"GET","path":"/api/v1/product-brands"}`},
				{ID: "call_2", Name: "call_api", Arguments: `{"method":"GET","path":"/api/v1/product-categories"}`},
			},
		},
		{Role: "tool", ToolCallID: "call_1", Name: "call_api", Content: "ok1"},
		{Role: "tool", ToolCallID: "call_2", Name: "call_api", Content: "ok2"},
		{Role: "assistant", Content: "已查到", ReasoningContent: "   "},
	}

	raw, err := buildChatCompletionsBodyWithEffort("deepseek-flash", msgs, nil, 0, true, "")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Messages) != 5 {
		t.Fatalf("expected 5 messages, got %d", len(payload.Messages))
	}
	if got := payload.Messages[1]["reasoning_content"]; got != "先查询品牌列表" {
		t.Fatalf("expected reasoning_content on assistant tool_calls msg, got %#v", got)
	}
	if _, exists := payload.Messages[4]["reasoning_content"]; exists {
		t.Fatalf("expected blank reasoning_content to be omitted, got %#v", payload.Messages[4]["reasoning_content"])
	}
}
