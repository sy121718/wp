package livechathttp

import "go_wp/pkg/modulekit"

// Manifest 声明 livechat 模块归属的数据库表与词条分片。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "livechat",
		Tables:     []string{"livechat_agents", "livechat_conv_rooms", "livechat_conversations", "livechat_messages", "livechat_settings"},
		I18nShards: []string{"livechat"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider。
func (m *LivechatModule) ModuleManifest() modulekit.Manifest { return Manifest() }
