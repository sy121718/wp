package aicontract

import (
	"slices"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
)

// ChatModelAvailable 供模型目录与实际发送共用，未知网关的自定义对话模型无需登记到内置清单。
func ChatModelAvailable(p aidto.Provider, model aidto.ModelEntry) bool {
	if p.Status != aienums.StatusEnabled || !p.HasAPIKey || !aienums.IsSupportedProtocol(p.Protocol) || strings.TrimSpace(p.ProviderKey) == "" {
		return false
	}
	if len(model.InputTypes) > 0 && !slices.Contains(model.InputTypes, aienums.InputTypeText) {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(model.ID))
	if id == "" || strings.Contains(id, "embedding") || strings.Contains(id, "embed-") || strings.Contains(id, "rerank") {
		return false
	}
	name := id[strings.LastIndexByte(id, '/')+1:]
	for _, prefix := range []string{"whisper-", "tts-", "dall-e-", "gpt-image-", "omni-moderation-", "text-moderation-"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return true
}

// PickDefaultChatModel 未指定时按目录优先级选择，指定供应商或模型时必须精确匹配。
func PickDefaultChatModel(providers []aidto.Provider, wantProvider, wantModel string) (providerKey, modelID string, ok bool) {
	wantProvider = strings.TrimSpace(wantProvider)
	wantModel = strings.TrimSpace(wantModel)
	for _, p := range providers {
		key := strings.TrimSpace(p.ProviderKey)
		if wantProvider != "" && key != wantProvider {
			continue
		}
		for _, m := range p.Models {
			id := strings.TrimSpace(m.ID)
			if (wantModel == "" || id == wantModel) && ChatModelAvailable(p, m) {
				return key, id, true
			}
		}
	}
	return "", "", false
}
