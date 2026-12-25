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
