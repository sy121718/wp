package aicontract

import (
	"slices"
	"testing"
)

func TestMarketRoleScope(t *testing.T) {
	for lang, want := range map[string][]string{
		"": nil, "fr": {"localization"}, "en-US": {"localization", "market_us", "market_gb"},
		"ja-JP": {"localization", "market_jp"}, "DE-de": {"localization", "market_de"},
	} {
		if got := MarketRoleKeys(lang); !slices.Equal(got, want) {
			t.Errorf("语种 %q 角色 %v，期望 %v", lang, got, want)
		}
		for _, key := range want {
			if _, instructions, ok := MarketRole(key); !ok || instructions == "" {
				t.Fatalf("缺少地区指令 %q", key)
			}
		}
	}
	if _, _, ok := MarketRole("security"); ok {
		t.Fatal("越界角色进入翻译")
	}
}
