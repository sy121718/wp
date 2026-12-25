package aicontract

import (
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
)

func TestPickDefaultChatModel(t *testing.T) {
	providers := []aidto.Provider{
		{
			ProviderKey: "disabled",
			Status:      0,
			HasAPIKey:   true,
			Protocol:    aienums.ProtocolOpenAIChatCompletions,
			Models:      []aidto.ModelEntry{{ID: "gpt-4o"}},
		},
		{
			ProviderKey: "no-key",
			Status:      1,
			HasAPIKey:   false,
			Protocol:    aienums.ProtocolOpenAIChatCompletions,
			Models:      []aidto.ModelEntry{{ID: "gpt-4o"}},
		},
		{
			ProviderKey: "bad-proto",
			Status:      1,
			HasAPIKey:   true,
			Protocol:    "anthropic_messages",
			Models:      []aidto.ModelEntry{{ID: "claude-3"}},
		},
		{
			ProviderKey: " openai ",
			Status:      1,
			HasAPIKey:   true,
			Protocol:    aienums.ProtocolOpenAIChatCompletions,
			Models: []aidto.ModelEntry{
				{ID: "  "},
				{ID: "text-embedding-3-small"},
				{ID: " gpt-4o-mini "},
				{ID: "gpt-4o"},
			},
		},
	}

	pk, mid, ok := PickDefaultChatModel(providers, "", "")
	if !ok || pk != "openai" || mid != "gpt-4o-mini" {
		t.Fatalf("got (%q, %q, %v), want (openai, gpt-4o-mini, true)", pk, mid, ok)
	}

	pk, mid, ok = PickDefaultChatModel(providers, "openai", "gpt-4o")
	if !ok || pk != "openai" || mid != "gpt-4o" {
		t.Fatalf("explicit match got (%q, %q, %v)", pk, mid, ok)
	}

	if _, _, ok := PickDefaultChatModel(providers, "openai", "text-embedding-3-small"); ok {
		t.Fatal("embedding model should be skipped")
	}

	if _, _, ok := PickDefaultChatModel(providers, "missing", ""); ok {
		t.Fatal("missing provider should return false")
	}
}
