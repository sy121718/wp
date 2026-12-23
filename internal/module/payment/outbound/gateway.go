// Package outbound 定义支付模块与外部网关之间的协议边界。
package outbound

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"go_wp/internal/module/payment/dto"
)

var (
	ErrUnsupported   = errors.New("网关不支持此操作")
	ErrSignature     = errors.New("网关签名无效")
	ErrInvalidConfig = errors.New("网关配置无效")
	ErrGateway       = errors.New("支付网关请求失败")
)

// Gateway 封装单种支付通道的外部协议。
type Gateway interface {
	Driver() string
	Spec() DriverSpec
	ValidateConfig(pub map[string]any, sec map[string]string) error
	TestConnection(context.Context, ChannelRuntimeConfig) error
	Initiate(context.Context, ChannelRuntimeConfig, *InitiateReq) (*InitiateResp, error)
	VerifyWebhook(context.Context, ChannelRuntimeConfig, *RawWebhookReq) (*WebhookEvent, error)
	Query(context.Context, ChannelRuntimeConfig, *QueryReq) (*QueryResp, error)
	Refund(context.Context, ChannelRuntimeConfig, *RefundReq) (*RefundResp, error)
	SupportsRefund() bool
}

// DriverSpec 描述与通道配置配套的表单字段。
type DriverSpec struct {
	Driver, LabelKey, Title string
	ActionMode              string
	Fields                  []ConfigField
}

// ConfigField 描述一个网关设置值。
type ConfigField struct {
	Key, LabelKey, Kind, Default, Help string
	Required, Secret                   bool
	Options                            []string
}

// ChannelRuntimeConfig 仅在服务端调用驱动时持有解密密钥。
type ChannelRuntimeConfig struct {
	ProjectID, ChannelID, Code, Mode string
	Public                           map[string]any
	Secrets                          map[string]string
}

// InitiateReq 是创建外部支付的权威订单参数。
type InitiateReq = paymentdto.InitiateReq

// PaymentAction 是可交给付款浏览器的动作。
type PaymentAction = paymentdto.PaymentAction

// InitiateResp 返回支付动作以及之后核对回调的可信标识。
type InitiateResp struct {
	Action                             PaymentAction
	ProviderTradeNo, ProviderRequestID string
	Currency                           string
	AmountMinor                        int64
}

// RefundQuerier 仅查询已有退款，不允许再次发起。
type RefundQuerier interface {
	QueryRefund(context.Context, ChannelRuntimeConfig, string) (*WebhookEvent, error)
}

// IframeGateway 为访客请求短时的收银台 SDK 令牌。
type IframeGateway interface {
	Iframe(context.Context, ChannelRuntimeConfig) (*PaymentAction, error)
}

// RawWebhookReq 保留验签所需原始报文，不直接进入审计日志。
type RawWebhookReq struct {
	Header                             http.Header
	Body                               []byte
	Query                              url.Values
	Direction                          string
	ProviderTradeNo, ProviderRequestID string
	OrderNo                            string
	Currency                           string
	AmountMinor                        int64
}

const (
	EventApproved  = "approved"  // 网关已授权，待服务核对并捕获。
	EventPaid      = "paid"      // 已支付。
	EventFailed    = "failed"    // 支付失败。
	EventCancelled = "cancelled" // 已取消。
	EventRefunded  = "refunded"  // 已原路退款。
	EventPending   = "pending"   // 等待确认。
)

// CaptureGateway 扣款前要求服务已经核对本地订单绑定。
type CaptureGateway interface {
	Capture(context.Context, ChannelRuntimeConfig, string, string) (*WebhookEvent, error)
}

// WebhookEvent 是网关认证后的事件事实。
type WebhookEvent struct {
	RefundID                                                         string
	IsRefund                                                         bool
	EventType, OrderNo, ProviderTradeNo, ProviderRequestID, RefundNo string
	ProjectID, ChannelCode, Currency, AckBody                        string
	AmountMinor                                                      int64
	PaidAt                                                           time.Time
}

// QueryReq 指定需要在网关核对的已知支付。
type QueryReq struct {
	OrderNo, ProviderTradeNo, ProviderRequestID string
}

// QueryResp 是已认证的网关查询结果。
type QueryResp = WebhookEvent

// RefundReq 向网关提供已预留的退款数据。
type RefundReq struct {
	RefundID string
	paymentdto.RefundReq
	ProviderTradeNo, ProviderRequestID string
}

// RefundResp 是网关确认的退款结果。
type RefundResp = paymentdto.RefundResp

// RefundResult 将驱动核验后的退款事件映射为同步响应。
func (e *WebhookEvent) RefundResult() *RefundResp {
	status := "pending"
	switch e.EventType {
	case EventRefunded:
		status = "succeeded"
	case EventFailed, EventCancelled:
		status = "failed"
	}
	return &RefundResp{Status: status, ProviderRefundNo: e.ProviderTradeNo}
}
