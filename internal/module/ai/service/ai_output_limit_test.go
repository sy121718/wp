package aiservice

import (
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	"testing"
)

func TestOutputLimitCatalog(t *testing.T) {
	provider := &aimodel.AIProviderEntity{ConfigData: modelsToConfig(nil, []aidto.ModelEntry{{ID: "small", MaxOutputTokens: 1024}, {ID: "large", MaxOutputTokens: 256000}})}
	for _, tc := range []struct {
		model         string
		request, want int64
	}{{"large", 0, 4096}, {"large", specialistOutputBudget, 8192}, {"small", specialistOutputBudget, 1024}, {"large", 16384, 16384}, {"small", 16384, 1024}, {"small", 0, 1024}, {"small", 256, 256}} {
		if got := chatOutputBudget(provider, tc.model, tc.request); got != tc.want {
			t.Fatalf("%+v 实际 %d", tc, got)
		}
	}
}

func TestOutputLimitBothProtocols(t *testing.T) {
	responses := []byte(`{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output_text":"未完成","usage":{"output_tokens":4000}}`)
	completion := []byte(`{"choices":[{"message":{"reasoning_content":"仅有思考"},"finish_reason":"length"}],"usage":{"completion_tokens":4000}}`)
	reply, err := parseResponsesReply(responses)
	if err != nil || !reply.Truncated || reply.Usage.OutputTokens != 4000 {
		t.Fatal(err, reply)
	}
	reply, err = parseChatCompletionsReply(completion)
	if err != nil || !reply.Truncated || reply.Usage.OutputTokens != 4000 {
		t.Fatal(err, reply)
	}
	acc := newStreamAccumulator()
	feedResponsesEvent("response.incomplete", responses, acc)
	if !acc.Reply().Truncated || acc.Reply().Usage.OutputTokens != 4000 {
		t.Fatal(acc.Reply())
	}
	acc = newStreamAccumulator()
	feedChatChunk([]byte(`{"choices":[{"finish_reason":"length"}]}`), acc)
	feedChatChunk([]byte(`{"choices":[],"usage":{"completion_tokens":4000}}`), acc)
	if !acc.Reply().Truncated || acc.Reply().Usage.OutputTokens != 4000 {
		t.Fatal(acc.Reply())
	}
}

func TestOutputLimitPartialFallback(t *testing.T) {
	responses, err := parseResponsesReply([]byte(`{"status":"incomplete","output_text":"partial","incomplete_details":{"reason":"content_filter"}}`))
	if err != nil || !responses.Incomplete {
		t.Fatal(responses, err)
	}
	chat, err := parseChatCompletionsReply([]byte(`{"choices":[{"message":{"content":"partial"},"finish_reason":"content_filter"}]}`))
	if err != nil || !chat.Incomplete {
		t.Fatal(chat, err)
	}
	for _, reply := range []ProtocolReply{responses, chat} {
		acc := newStreamAccumulator()
		acc.adoptProtocolReply(reply)
		if restored := acc.Reply(); !restored.Incomplete || restored.Content != "partial" || restored.Truncated {
			t.Fatalf("降级后不得把已中止的片段解释为完整报告 %+v", restored)
		}
	}
}
