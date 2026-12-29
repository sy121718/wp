package imbotcontract

import (
	"context"

	imbotdto "go_wp/internal/module/imbot/dto"
)

type (
	BotResp          = imbotdto.BotResp
	ReportJobResp    = imbotdto.ReportJobResp
	DeliveryLogResp  = imbotdto.DeliveryLogResp
	ReportSection    = imbotdto.ReportSection
	AlertReq         = imbotdto.AlertReq
	AdminBindingResp = imbotdto.AdminBindingResp
)

// BridgePort 供在线客服等上层模块向已绑定 IM 的管理员推送消息并查询绑定关系。
type BridgePort interface {
	ListAdminBindings(ctx context.Context) ([]AdminBindingResp, error)
	FindBindingByExternal(ctx context.Context, botID, externalUserID string) (*AdminBindingResp, error)
	SendDirectToAdmin(ctx context.Context, adminUserID uint64, text string) (botID, externalUserID, msgID string, err error)
	SendDirectViaBinding(ctx context.Context, botID, externalUserID, text string) (msgID string, err error)
	OpenDedicatedRoom(ctx context.Context, adminUserID uint64, roomName, description string) (botID, externalUserID, chatID string, supported bool, err error)
	SendToRoom(ctx context.Context, botID, chatID, text string) (msgID string, err error)
	CloseDedicatedRoom(ctx context.Context, botID, chatID string) error
}
