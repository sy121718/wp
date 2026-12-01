package provider

import (
	"net/http"
	"time"
)

// EventType 是统一后的投递商事件类型。
type EventType string

const (
	EventDelivered EventType = "delivered"
	EventBounce    EventType = "bounce"
	EventComplaint EventType = "complaint"
)

// BounceClass 是退信三分类（与业务层 mail/service 的判定共用同一词汇）。
type BounceClass string

const (
	BounceNone       BounceClass = ""
	BounceHard       BounceClass = "hard"
	BounceSoftCount  BounceClass = "soft_count"
	BounceSoftIgnore BounceClass = "soft_ignore"
)

// Event 是投递商回调解析后的统一事件。
type Event struct {
	Type          EventType
	Email         string
	ProviderMsgID string
	At            time.Time
	BounceClass   BounceClass
	Reason        string
	// RawKind 保留厂商原始事件名，便于排障与审计。
	RawKind string
	// EventID 是厂商事件唯一 ID（用于幂等去重）；厂商不提供时为空。
	EventID string
}

// EventParser 是投递商回调的验签与解析契约。
type EventParser interface {
	// Verify 校验回调来自真实投递商；失败返回非 nil，调用方不得写库。
	Verify(r *http.Request, body []byte, secret string) error
	// Parse 把原始回调解析为统一事件列表。
	Parse(body []byte) ([]Event, error)
}

// ErrNotConfigured 标记投递商配置缺失或非法（登录/签名密钥等），供上层映射为配置类错误。
var ErrNotConfigured = errNotConfigured{}

type errNotConfigured struct{}

func (errNotConfigured) Error() string { return "投递商未配置所需参数" }
