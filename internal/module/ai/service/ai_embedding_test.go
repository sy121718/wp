package aiservice_test

import (
	"context"
	"net/http"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
)

// TestEmbedRestoresIndexOrder 验证 embeddings 按上游 index 还原输入顺序。
func TestEmbedRestoresIndexOrder(t *testing.T) {
	svc, _ := newChatTestService(t)
	hits := fakeUpstream(t, svc, http.StatusOK,
		`{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]}],"usage":{"prompt_tokens":2,"total_tokens":2}}`)
	provider := newChatProvider(t, svc, "embedder", aienums.ProtocolOpenAIChatCompletions)

	res, err := svc.Embed(context.Background(), &aidto.EmbeddingReq{
		ProviderID: provider.ID, Model: "text-embedding-3-small", Input: []string{"甲", "乙"},
	})
	if err != nil {
		t.Fatalf("embedding 失败：%v", err)
	}
	if res.Dimensions != 2 || len(res.Vectors) != 2 {
		t.Fatalf("向量形状不符：%+v", res)
	}
	if res.Vectors[0][0] != 1 || res.Vectors[1][1] != 1 {
		t.Fatalf("向量未按 index 还原：%+v", res.Vectors)
	}
	if res.InputTokens != 2 || res.TotalTokens != 2 {
		t.Fatalf("用量不符：%+v", res)
	}
	h := awaitHit(t, hits)
	if h.method != http.MethodPost || h.path != "/embeddings" {
		t.Fatalf("出站请求期望 POST /embeddings，实际 %s %s", h.method, h.path)
	}
}
