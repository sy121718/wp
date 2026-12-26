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
	}{{"large", 0, 4096}, {"large", 16384, 16384}, {"small", 16384, 1024}, {"small", 0, 1024}, {"small", 256, 256}} {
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
