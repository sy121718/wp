package imbotcontract

import (
	"context"

	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/pagination"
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

// ReportSource 允许其他模块向 imbot 注册自定义数据汇报指标分段。
type ReportSource interface {
	Key() string
	Collect(ctx context.Context, projectID, from, to string) (*ReportSection, error)
}

// AlertSender 允许业务模块通过已配置的 IM 机器人发送实时业务告警。
type AlertSender interface {
	SendAlert(ctx context.Context, req AlertReq) error
}

// Service 是 imbot 模块对外暴露的窄契约接口。
type Service interface {
	AlertSender
	ListBots(ctx context.Context) ([]BotResp, error)
	ListDeliveryLogs(ctx context.Context, projectID string, page, limit int) (pagination.Result[*DeliveryLogResp], error)
}
