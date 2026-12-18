package livechatcontract

import (
	"context"

	livechatdto "go_wp/internal/module/livechat/dto"
)

type (
	PublicWidgetConfigResp = livechatdto.PublicWidgetConfigResp
	SettingsResp           = livechatdto.SettingsResp
	ConversationResp       = livechatdto.ConversationResp
	MessageResp            = livechatdto.MessageResp
)

// WidgetConfigReader 供构建/发布环节只读查询站点悬浮球配置。
type WidgetConfigReader interface {
	PublicConfig(ctx context.Context, projectID string) (*PublicWidgetConfigResp, error)
}
