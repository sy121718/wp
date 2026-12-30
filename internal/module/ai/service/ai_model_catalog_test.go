package aiservice

import (
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
)

func TestParseModelsFallsBackOnBadShape(t *testing.T) {
	cases := []struct {
		name string
		cfg  aimodel.JSONMap
	}{
		{"空配置", nil},
		{"无 models 键", aimodel.JSONMap{"settings": map[string]any{"x": 1}}},
		{"models 是字符串", aimodel.JSONMap{"models": "deepseek-chat"}},
		{"models 是对象", aimodel.JSONMap{"models": map[string]any{"id": "x"}}},
		{"models 是 null", aimodel.JSONMap{"models": nil}},
	}
	for _, c := range cases {
		if got := parseModels(c.cfg); len(got) != 0 {
			t.Errorf("%s：期望空目录，实际 %d 行", c.name, len(got))
		}
	}
}

func TestParseModelsSkipsBadRowsKeepsGoodOnes(t *testing.T) {
	cfg := aimodel.JSONMap{"models": []any{
		"不是对象",
		map[string]any{"id": ""},
		map[string]any{},
		map[string]any{"id": "deepseek-chat"},
		map[string]any{"id": "gpt-x", "display_name": "GPT X", "context_window": float64(128000), "max_output_tokens": 4096, "input_types": []any{"TEXT", "bogus", "image"}},
	}}
	got := parseModels(cfg)
	if len(got) != 2 {
		t.Fatalf("期望 2 行好数据，实际 %d 行：%+v", len(got), got)
	}
	if got[0].ID != "deepseek-chat" || got[0].DisplayName != "deepseek-chat" {
		t.Errorf("显示名应回退 ID，实际 %+v", got[0])
	}
	if got[1].ContextWindow != 128000 || got[1].MaxOutputTokens != 4096 {
		t.Errorf("数值字段解析错：%+v", got[1])
	}

	want := []string{aienums.InputTypeText, aienums.InputTypeImage}
	if len(got[1].InputTypes) != 2 || got[1].InputTypes[0] != want[0] || got[1].InputTypes[1] != want[1] {
		t.Errorf("输入类型归一错：%v", got[1].InputTypes)
	}
}

func TestParseModelsEmptyInputTypesFallback(t *testing.T) {
	got := parseModels(aimodel.JSONMap{"models": []any{map[string]any{"id": "m1"}}})
	if len(got) != 1 || len(got[0].InputTypes) != 1 || got[0].InputTypes[0] != aienums.InputTypeText {
		t.Fatalf("空输入类型应回退 [text]，实际 %+v", got)
	}
}

func TestModelsToConfigKeepsSiblingKeys(t *testing.T) {
	cfg := aimodel.JSONMap{"settings": map[string]any{"timeout": 30}, "note": "手填"}
	out := modelsToConfig(cfg, []aidto.ModelEntry{{
		ID: "m1", DisplayName: "M1", ContextWindow: 1000, MaxOutputTokens: 100,
		InputTypes: []string{aienums.InputTypeText},
	}})
	if out["note"] != "手填" {
		t.Errorf("其它键被抹掉：%+v", out)
	}
	if _, ok := out["settings"]; !ok {
		t.Errorf("settings 键丢失：%+v", out)
	}
	rows, ok := out["models"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("models 形状错：%+v", out["models"])
	}
	row, ok := rows[0].(map[string]any)
	if !ok || row["display_name"] != "M1" || row["context_window"] != int64(1000) {
		t.Errorf("落库键名/值错：%+v", rows[0])
	}

	if _, mutated := cfg["models"]; mutated {
		t.Errorf("输入 map 被就地改写：%+v", cfg)
	}
}

func TestNormalizeModelsDropsBlankRowsKeepsValid(t *testing.T) {
	out, err := normalizeModels([]aidto.ModelEntry{
		{ID: "   "},
		{ID: "", DisplayName: "空 ID 但有名字"},
		{ID: " m1 ", DisplayName: " M1 ", ContextWindow: -5, MaxOutputTokens: -1},
	})
	if err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if len(out) != 1 {
		t.Fatalf("期望 1 行，实际 %d 行：%+v", len(out), out)
	}
	if out[0].ID != "m1" || out[0].DisplayName != "M1" {
		t.Errorf("trim 失效：%+v", out[0])
	}
	if out[0].ContextWindow != 0 || out[0].MaxOutputTokens != 0 {
		t.Errorf("负数应归零：%+v", out[0])
	}
}

func TestNormalizeModelsRejectsDuplicateID(t *testing.T) {
	_, err := normalizeModels([]aidto.ModelEntry{{ID: "m1"}, {ID: " m1 "}})
	if err == nil {
		t.Fatal("重复 ID 应报错")
	}

	if err.Error() != aienums.ErrModelIDDuplicated {
		t.Errorf("错误应是 %s，实际 %v", aienums.ErrModelIDDuplicated, err)
	}
}

func TestNormalizeModelsEmptyIsLegal(t *testing.T) {
	out, err := normalizeModels(nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("空目录应成功且为空：out=%+v err=%v", out, err)
	}
}

func TestNormalizeInputTypes(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{nil, []string{aienums.InputTypeText}},
		{[]string{"bogus"}, []string{aienums.InputTypeText}},
		{[]string{"image"}, []string{aienums.InputTypeImage}},
		{[]string{"IMAGE", "image"}, []string{aienums.InputTypeImage}},
		{[]string{"image", "text"}, []string{aienums.InputTypeText, aienums.InputTypeImage}},
		{[]string{" text ", "text"}, []string{aienums.InputTypeText}},
	}
	for _, c := range cases {
		got := normalizeInputTypes(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("输入 %v：期望 %v，实际 %v", c.in, c.want, got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("输入 %v：期望 %v，实际 %v", c.in, c.want, got)
			}
		}
	}
}

func TestMergeCatalogPreservesExistingRows(t *testing.T) {
	existing := []aidto.ModelEntry{{
		ID: "deepseek-chat", DisplayName: "我改过的名字", ContextWindow: 64000,
		MaxOutputTokens: 4096, InputTypes: []string{aienums.InputTypeText, aienums.InputTypeImage},
	}}
	out, added := mergeCatalog(existing, []string{"deepseek-chat", " deepseek-reasoner ", "", "deepseek-reasoner"})

	if len(out) != 2 {
		t.Fatalf("期望 2 行（1 保留 + 1 新增），实际 %d 行：%+v", len(out), out)
	}
	if out[0].DisplayName != "我改过的名字" || out[0].ContextWindow != 64000 {
		t.Errorf("已存在行的元数据被抹：%+v", out[0])
	}
	if out[1].ID != "deepseek-reasoner" || out[1].ContextWindow <= 0 || out[1].MaxOutputTokens <= 0 {
		t.Errorf("已知模型新增行应自动补齐官方默认规格：%+v", out[1])
	}
	if len(added) != 1 || added[0] != "deepseek-reasoner" {
		t.Errorf("added 应只含真正的新 ID，实际 %v", added)
	}
}

func TestMergeCatalogExistingDuplicatesCollapsed(t *testing.T) {
	out, added := mergeCatalog([]aidto.ModelEntry{{ID: "m1"}, {ID: "m1"}}, nil)
	if len(out) != 1 || len(added) != 0 {
		t.Fatalf("期望收敛为 1 行 0 新增，实际 out=%+v added=%v", out, added)
	}
}

func TestBuiltinModelsReturnsCopy(t *testing.T) {
	models, ok := BuiltinModels("openai")
	if !ok || len(models) == 0 {
		t.Fatalf("openai 应有内置清单：ok=%v len=%d", ok, len(models))
	}
	models[0].ID = "被改坏了"
	if models[0].InputTypes != nil {
		models[0].InputTypes[0] = "被改坏了"
	}
	again, _ := BuiltinModels("openai")
	if again[0].ID == "被改坏了" {
		t.Fatal("内置表被调用方改写（未返回副本）")
	}

	if _, ok := BuiltinModels("  OpenAI  "); !ok {
		t.Error("provider_key 应归一大小写与空白")
	}
}

func TestBuiltinModelsAbsentForProvidersWithoutList(t *testing.T) {
	if _, ok := BuiltinModels("完全不存在的供应商"); ok {
		t.Error("未登记供应商应 ok=false")
	}
	if BuiltinBaseURL("完全不存在的供应商") != "" {
		t.Error("未登记供应商的默认地址应为空")
	}

	models, ok := BuiltinModels("openrouter")
	if !ok || len(models) == 0 {
		t.Error("openrouter 已随预设导入，应有内置模型清单")
	}
	if BuiltinBaseURL("openrouter") == "" {
		t.Error("openrouter 登记了默认地址，应非空")
	}
}

func TestBuiltinProviderKeysSorted(t *testing.T) {
	keys := BuiltinProviderKeys()
	if len(keys) < 7 {
		t.Fatalf("内置供应商数量异常：%v", keys)
	}
	for i := 1; i < len(keys); i++ {
		if keys[i-1] >= keys[i] {
			t.Fatalf("键列表未按字典序：%v", keys)
		}
	}
}

func TestBuiltinPresetsComplete(t *testing.T) {
	presets := BuiltinPresets()
	if len(presets) != 41 {
		t.Fatalf("预设家数应为 41，实际 %d", len(presets))
	}
	total := 0

	withoutBaseURL := map[string]bool{"azure-openai-responses": true}
	for _, p := range presets {
		if p.Key == "" || p.DisplayName == "" {
			t.Errorf("预设缺少 key 或展示名：%+v", p)
		}
		if p.ModelCount <= 0 {
			t.Errorf("%s 没有模型清单（选中后「恢复默认模型」会回错）：%+v", p.Key, p)
		}
		if p.BaseURL == "" && !withoutBaseURL[p.Key] {
			t.Errorf("%s 没有内置默认地址：%+v", p.Key, p)
		}
		if _, ok := BuiltinPreset("  " + strings.ToUpper(p.Key) + "  "); !ok {
			t.Errorf("%s 经大小写与空白归一时查不到", p.Key)
		}
		total += p.ModelCount
	}
	if total != 1495 {
		t.Errorf("预设模型总数应为 1495（dsh 快照），实际 %d", total)
	}
	if _, ok := BuiltinPreset("acme-gateway"); ok {
		t.Error("未登记的 provider_key 不应命中预设")
	}
}

func TestNormalizeModelsRejectsOverlongID(t *testing.T) {
	tooLong := strings.Repeat("m", maxModelIDLen+1)
	if _, err := normalizeModels([]aidto.ModelEntry{{ID: tooLong}}); err == nil || err.Error() != aienums.ErrInvalidParam {
		t.Fatalf("超过 %d 字符的模型 ID 应被拒，实际 %v", maxModelIDLen, err)
	}
	okID := strings.Repeat("m", maxModelIDLen)
	out, err := normalizeModels([]aidto.ModelEntry{{ID: okID}})
	if err != nil || len(out) != 1 {
		t.Fatalf("边界长度 %d 应允许，实际 out=%+v err=%v", maxModelIDLen, out, err)
	}
}

func TestBuiltinPresetsWithoutProtocolAlias(t *testing.T) {
	for _, key := range []string{
		"amazon-bedrock", "azure-openai-responses", "google-vertex", "mistral", "openai-codex", "radius",
		"anthropic", "google",
	} {
		opt, ok := BuiltinPreset(key)
		if !ok {
			t.Fatalf("%s 应在预设表里", key)
		}
		if opt.Protocol != "" {
			t.Errorf("%s 没有已实现的协议，默认协议应为空，实际 %q", key, opt.Protocol)
		}
	}

	for _, key := range []string{"deepseek", "openai", "openrouter", "fireworks", "github-copilot", "opencode", "opencode-go", "cloudflare-ai-gateway"} {
		opt, _ := BuiltinPreset(key)
		if !aienums.IsSupportedProtocol(opt.Protocol) {
			t.Errorf("%s 应默认选用已实现协议，实际 %q", key, opt.Protocol)
		}
	}
}

func TestLookupBuiltinModelMatchesExactNormalizedAndGlobal(t *testing.T) {
	flash, ok := LookupBuiltinModel("deepseek", "deepseek-flash")
	if !ok || flash.ContextWindow != 1000000 || flash.MaxOutputTokens != 384000 {
		t.Fatalf("deepseek-flash 命中失败：ok=%v model=%+v", ok, flash)
	}
	if len(flash.InputTypes) != 2 || flash.InputTypes[1] != aienums.InputTypeImage {
		t.Fatalf("deepseek-flash 应默认支持图片输入：%+v", flash.InputTypes)
	}

	pro, ok := LookupBuiltinModel("deepseek", "deepseek-v4-pro")
	if !ok || pro.ContextWindow != 1000000 || pro.MaxOutputTokens != 384000 {
		t.Fatalf("deepseek-v4-pro 命中失败：ok=%v model=%+v", ok, pro)
	}
	if len(pro.InputTypes) != 1 || pro.InputTypes[0] != aienums.InputTypeText {
		t.Fatalf("deepseek-v4-pro 应仅支持文本：%+v", pro.InputTypes)
	}

	// 全局匹配与命名空间归一匹配（保留调用方原始 ID）
	prefixed, ok := LookupBuiltinModel("custom-proxy", "deepseek-ai/DeepSeek-V4.1-Flash")
	if !ok || prefixed.ID != "deepseek-ai/DeepSeek-V4.1-Flash" || prefixed.ContextWindow <= 0 {
		t.Fatalf("带前缀模型应命中全局/短名索引并保留原 ID：ok=%v model=%+v", ok, prefixed)
	}

	// deepseek-chat 命中全局预设/别名兜底（context > 0 且 maxOutput > 0）
	legacy, ok := LookupBuiltinModel("deepseek", "deepseek-chat")
	if !ok || legacy.ContextWindow <= 0 || legacy.MaxOutputTokens <= 0 {
		t.Fatalf("deepseek-chat 兜底失败：ok=%v model=%+v", ok, legacy)
	}

	// 深拷贝保护
	flash.InputTypes[0] = "tampered"
	again, _ := LookupBuiltinModel("deepseek", "deepseek-flash")
	if again.InputTypes[0] == "tampered" {
		t.Fatal("LookupBuiltinModel 必须返回副本")
	}

	if _, ok := LookupBuiltinModel("custom", "completely-unknown-model-xyz"); ok {
		t.Fatal("未知模型不应误命中")
	}
}

func TestMergeCatalogWithSpecsAndRemoteMeta(t *testing.T) {
	existing := []aidto.ModelEntry{{
		ID: "deepseek-flash", DisplayName: "自定义名", ContextWindow: 50000, MaxOutputTokens: 1024, InputTypes: []string{aienums.InputTypeText},
	}}
	remote := []aidto.ModelEntry{
		{ID: "deepseek-flash", ContextWindow: 1000000, MaxOutputTokens: 384000, InputTypes: []string{aienums.InputTypeText, aienums.InputTypeImage}},
		{ID: "deepseek-v4-pro"},
		{ID: "custom-vision-x", DisplayName: "Vision X", ContextWindow: 256000, MaxOutputTokens: 16384, InputTypes: []string{aienums.InputTypeText, aienums.InputTypeImage}},
	}
	merged, added := mergeCatalogWithSpecs("deepseek", existing, remote)
	if len(merged) != 3 || len(added) != 2 {
		t.Fatalf("期望 3 行 / 2 新增，实际 merged=%+v added=%v", merged, added)
	}
	if merged[0].DisplayName != "自定义名" || merged[0].ContextWindow != 50000 {
		t.Fatalf("已有用户自定义值绝不能被覆盖：%+v", merged[0])
	}
	if merged[1].ContextWindow != 1000000 || merged[1].MaxOutputTokens != 384000 {
		t.Fatalf("内置官方模型应自动补齐参数：%+v", merged[1])
	}
	if merged[2].ContextWindow != 256000 || len(merged[2].InputTypes) != 2 {
		t.Fatalf("远端元数据应自动保留：%+v", merged[2])
	}

	parsed := parseRemoteModelMeta("acme/vl-1", map[string]any{
		"name":              "Acme VL 1",
		"context_length":    float64(131072),
		"max_output_tokens": float64(8192),
		"architecture":      map[string]any{"input_modalities": []any{"text", "image"}},
	})
	if parsed.DisplayName != "Acme VL 1" || parsed.ContextWindow != 131072 || parsed.MaxOutputTokens != 8192 || len(parsed.InputTypes) != 2 {
		t.Fatalf("parseRemoteModelMeta 解析异常：%+v", parsed)
	}
}

func TestBuiltinModelConcurrentCopies(t *testing.T) {
	for _, id := range []string{"deepseek-flash", "proxy/DEEPSEEK-FLASH"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			for range 64 {
				got, ok := LookupBuiltinModel("deepseek", id)
				if !ok || got.ID != id || len(got.InputTypes) != 2 || got.InputTypes[1] != aienums.InputTypeImage {
					t.Fatalf("并发读取结果异常 %+v", got)
				}
				got.InputTypes[1] = "modified"
			}
		})
	}
}
