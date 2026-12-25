package provider

import (
	"context"
	"net/http"
	"sync"
	"time"

	"go_wp/pkg/httpclient"
)

// Platform 标识 IM 平台类型。
type Platform string

const (
	PlatformFeishu   Platform = "feishu"
	PlatformLark     Platform = "lark"
	PlatformDingTalk Platform = "dingtalk"
	PlatformWeComBot Platform = "wecombot"
)

// TargetType 标识消息投递目标类型。
type TargetType string

const (
	TargetUser TargetType = "user"
	TargetChat TargetType = "chat"
)

// ConnState 标识长连接当前状态。
type ConnState string

const (
	StateDisconnected ConnState = "disconnected"
	StateConnecting   ConnState = "connecting"
	StateConnected    ConnState = "connected"
	StateError        ConnState = "error"
)

// EventKind 标识入站事件类型。
type EventKind string

const (
	EventMessage    EventKind = "message"
	EventCardAction EventKind = "card_action"
	EventEnterChat  EventKind = "enter_chat"
)

// Capabilities 声明平台驱动支持的交互与投递能力。
type Capabilities struct {
	LongConn        bool
	ProactiveDM     bool
	ProactiveChat   bool
	ThreadReply     bool
	InteractiveCard bool
	QuoteReply      bool
	DedicatedRoom   bool
	DirectorySync   bool
	CapabilityProbe bool
}

// ExternalUser 表示从 IM 平台通讯录拉取到的员工摘要。
type ExternalUser struct {
	OpenID    string `json:"openId"`
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Activated bool   `json:"activated"`
}

// CapabilityItem 表示单项业务能力及其权限检查结果。
type CapabilityItem struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Ready   bool     `json:"ready"`
	Missing []string `json:"missing"`
	Detail  string   `json:"detail"`
}

// CapabilityReport 表示一次机器人权限体检的完整结构。
type CapabilityReport struct {
	Platform          Platform         `json:"platform"`
	AppID             string           `json:"appId"`
	AppName           string           `json:"appName"`
	ScopeCount        int              `json:"scopeCount"`
	ContactScopeCount int              `json:"contactScopeCount"`
	Items             []CapabilityItem `json:"items"`
	RawScopes         []string         `json:"rawScopes"`
}

// RoomManager 是支持「一客一专属群」的平台驱动可选接口。
type RoomManager interface {
	CreateRoom(ctx context.Context, name, description string, memberOpenIDs []string) (chatID string, err error)
	DissolveRoom(ctx context.Context, chatID string) error
}

// PlatformInspector 是支持能力体检、通讯录拉取与通用 OpenAPI 调用的驱动可选接口。
type PlatformInspector interface {
	InspectCapabilities(ctx context.Context) (*CapabilityReport, error)
	ListDirectoryUsers(ctx context.Context, limit int) ([]ExternalUser, error)
	CallAPI(ctx context.Context, method, path string, body any) ([]byte, error)
}

// DriverConfig 是构造 IM 驱动所需配置。
type DriverConfig struct {
	Platform       Platform
	AppID          string
	AppSecret      string
	BaseURL        string
	WSURL          string
	HTTPClient     *http.Client
	OnHandlerError func(InboundEvent, error)
}

// InboundEvent 表示经适配器归一化后的入站消息或卡片事件。
type InboundEvent struct {
	Platform     Platform
	Kind         EventKind
	MessageID    string
	ParentMsgID  string
	ThreadRootID string
	ReplyToken   string
	ChatType     TargetType
	ChatID       string
	SenderID     string
	SenderName   string
	Text         string
	MentionedBot bool
	ActionID     string
	ActionValue  string
	OccurredAt   time.Time
	Raw          []byte
}

// OutboundMessage 表示主动或回复发送的文本/Markdown 消息。
type OutboundMessage struct {
	TargetType   TargetType
	TargetID     string
	Title        string
	Markdown     string
	Text         string
	ReplyToMsgID string
	ThreadRootID string
	ReplyToken   string
}

// CardActionButton 表示互动卡片上的操作按钮。
type CardActionButton struct {
	ID    string
	Label string
	Value string
	Style string // primary / danger / default
}

// CardMessage 表示交互式卡片消息。
type CardMessage struct {
	TargetType   TargetType
	TargetID     string
	Title        string
	Markdown     string
	Buttons      []CardActionButton
	ReplyToMsgID string
	ThreadRootID string
	ReplyToken   string
	CallbackID   string
}

// SendResult 表示平台发送回执。
type SendResult struct {
	MessageID string
	Raw       []byte
}

// StatusSnapshot 表示长连接驱动当前状态快照。
type StatusSnapshot struct {
	State       ConnState
	LastError   string
	ConnectedAt time.Time
	LastEventAt time.Time
}

// EventHandler 处理入站 IM 事件。
type EventHandler func(ctx context.Context, ev InboundEvent) error

// Driver 是统一的 IM 平台协议驱动接口。
type Driver interface {
	Platform() Platform
	Capabilities() Capabilities
	Connect(ctx context.Context, handler EventHandler) error
	Send(ctx context.Context, msg OutboundMessage) (SendResult, error)
	SendCard(ctx context.Context, card CardMessage) (SendResult, error)
	Status() StatusSnapshot
}

func noRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

// NewHTTPClient 返回用于 REST 调用的 HTTP 客户端；测试可注入自定义客户端。
func NewHTTPClient(override *http.Client, timeout time.Duration) *http.Client {
	if override != nil {
		return override
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &http.Client{
		Transport:     httpclient.NewSafeTransport(false, timeout),
		Timeout:       timeout,
		CheckRedirect: noRedirect,
	}
}

// NewWSHTTPClient 返回用于长连接握手的 HTTP 客户端（不设整连接 Timeout）。
func NewWSHTTPClient(override *http.Client) *http.Client {
	if override != nil {
		return override
	}
	return &http.Client{
		Transport:     httpclient.NewSafeTransport(false, 15*time.Second),
		CheckRedirect: noRedirect,
	}
}

// StatusTracker 线程安全地维护驱动连接状态快照。
type StatusTracker struct {
	mu   sync.RWMutex
	snap StatusSnapshot
}

func (s *StatusTracker) SetConnecting() {
	s.mu.Lock()
	s.snap.State = StateConnecting
	s.snap.LastError = ""
	s.mu.Unlock()
}

func (s *StatusTracker) SetConnected() {
	s.mu.Lock()
	s.snap.State = StateConnected
	s.snap.LastError = ""
	s.snap.ConnectedAt = time.Now().UTC()
	s.mu.Unlock()
}

func (s *StatusTracker) SetError(err error) {
	s.mu.Lock()
	s.snap.State = StateError
	if err != nil {
		s.snap.LastError = err.Error()
	}
	s.mu.Unlock()
}

func (s *StatusTracker) SetDisconnected() {
	s.mu.Lock()
	s.snap.State = StateDisconnected
	s.mu.Unlock()
}

func (s *StatusTracker) TouchEvent() {
	s.mu.Lock()
	s.snap.LastEventAt = time.Now().UTC()
	s.mu.Unlock()
}

func (s *StatusTracker) Snapshot() StatusSnapshot {
	s.mu.RLock()
	out := s.snap
	s.mu.RUnlock()
	return out
}
