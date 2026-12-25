package aicontract

import (
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
)

// isEmbeddingModelID 识别常见的向量嵌入模型，避免被选作默认对话模型。
func isEmbeddingModelID(id string) bool {
	lower := strings.ToLower(id)
	return strings.Contains(lower, "embedding") || strings.Contains(lower, "embed-")
}

// PickDefaultChatModel 从供应商目录中选择可用的对话供应商与模型。
//
// 仅考虑已启用（Status == 1）、已配置密钥、协议受支持且具备非空模型 ID 的供应商，
// 并跳过 embedding 模型。wantProvider / wantModel 非空时按精确匹配筛选。
func PickDefaultChatModel(providers []aidto.Provider, wantProvider, wantModel string) (providerKey, modelID string, ok bool) {
	wantProvider = strings.TrimSpace(wantProvider)
	wantModel = strings.TrimSpace(wantModel)
	for _, p := range providers {
		if p.Status != aienums.StatusEnabled || !p.HasAPIKey || !aienums.IsSupportedProtocol(p.Protocol) || len(p.Models) == 0 {
			continue
		}
		key := strings.TrimSpace(p.ProviderKey)
		if key == "" {
			continue
		}
		if wantProvider != "" && key != wantProvider {
			continue
		}
		for _, m := range p.Models {
			id := strings.TrimSpace(m.ID)
			if id == "" || isEmbeddingModelID(id) {
				continue
			}
			if wantModel != "" && id != wantModel {
				continue
			}
			return key, id, true
		}
	}
	return "", "", false
}
