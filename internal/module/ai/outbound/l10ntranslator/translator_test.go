package l10ntranslator

import (
	"context"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/l10n"
)

type stubAI struct {
	providers []aidto.Provider
	gotReq    *aidto.ChatReq
}

func (s *stubAI) ListProviders(context.Context) ([]aidto.Provider, error) {
	return s.providers, nil
}

func (s *stubAI) Chat(_ context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error) {
	s.gotReq = req
	return &aidto.ChatResult{Output: "Hello"}, nil
}

func TestTranslatorSkipsNoKeyAndUnsupportedProtocol(t *testing.T) {
	ai := &stubAI{providers: []aidto.Provider{
		{ProviderKey: "nokey", Status: 1, HasAPIKey: false, Protocol: aienums.ProtocolOpenAIChatCompletions, Models: []aidto.ModelEntry{{ID: "m1"}}},
		{ProviderKey: "unsupported", Status: 1, HasAPIKey: true, Protocol: aienums.ProtocolAnthropicMessages, Models: []aidto.ModelEntry{{ID: "claude"}}},
		{ProviderKey: "ok", Status: 1, HasAPIKey: true, Protocol: aienums.ProtocolOpenAIResponses, Models: []aidto.ModelEntry{{ID: "gpt-4o-mini"}}},
	}}
	tr := New(ai)
	out, err := tr.TranslateSlot(context.Background(), l10n.TranslateInput{
		Lang: "en-US", FieldKind: l10n.KindPlain, SourceText: "你好",
	})
	if err != nil {
		t.Fatalf("翻译失败：%v", err)
	}
	if out.ProviderKey != "ok" || out.Model != "gpt-4o-mini" {
		t.Fatalf("应跳过无密钥和未实现协议供应商，实际选中 %s/%s", out.ProviderKey, out.Model)
	}
	if ai.gotReq == nil || ai.gotReq.ProviderKey != "ok" {
		t.Fatalf("实际请求未打到 ok 供应商：%+v", ai.gotReq)
	}
}
