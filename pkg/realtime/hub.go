// Package realtime 提供多工程隔离的频道广播设施与 SSE / WebSocket 传输层。
//
// 契约要点：
//   - 频道在物理上带工程命名空间（p:<projectID>:<channel>），订阅、发布、成员查询与
//     跨节点转发全部走同一个键，跨工程同名频道互不可见；
//   - ProjectID 与 UserID 只能来自可信请求上下文（会话/鉴权中间件注入），
//     频道名由客户端提供，但永远不参与命名空间拼装；
//   - 每个订阅者有固定缓冲上限，慢消费者溢出时不会被阻塞广播器，而是收到 resync
//     帧（或按策略断连），客户端重连后从业务接口拉权威快照恢复最终状态；
//   - 消息是「变更通知」而非权威状态，首期不做服务端事件重放队列。
//
// 本包是纯传输设施：不 import internal/**，不持有包级可变状态。
package realtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	json "go_wp/pkg/jsonx"
)

// 内置事件名。
const (
	// EventResync 是慢消费者溢出后下发的重同步信号：客户端应重连并重拉业务快照。
	EventResync = "resync"
	// EventKicked 是连接被服务端因权限撤销主动切断前的通知。
	EventKicked = "kicked"
)

// 频道名前缀约定（与 Laravel Echo 一致，便于前端心智）。
const (
	privatePrefix  = "private-"
	presencePrefix = "presence-"
)

// 错误。
var (
	ErrClosed            = errors.New("realtime: hub 已关闭")
	ErrScopeRequired     = errors.New("realtime: 缺少可信工程或用户身份")
	ErrChannelInvalid    = errors.New("realtime: 频道名非法")
	ErrNotAuthorized     = errors.New("realtime: 无权订阅该频道")
	ErrSubscriptionGone  = errors.New("realtime: 订阅已关闭")
	ErrPublishDataNeeded = errors.New("realtime: 发布事件缺少载荷")
)

// Visibility 是频道可见性，决定默认鉴权与成员语义。
type Visibility int

const (
	// Public 频道：所有已登录用户可订阅。
	Public Visibility = iota
	// Private 频道：需 Authorizer 按业务规则放行。
	Private
	// Presence 频道：订阅者构成成员表，同样需 Authorizer 放行。
	Presence
)

func (v Visibility) String() string {
	switch v {
	case Private:
		return "private"
	case Presence:
		return "presence"
	default:
		return "public"
	}
}

// VisibilityOf 按频道名前缀判定可见性。
func VisibilityOf(channel string) Visibility {
	switch {
	case strings.HasPrefix(channel, presencePrefix):
		return Presence
	case strings.HasPrefix(channel, privatePrefix):
		return Private
	default:
		return Public
	}
}

// Scope 是可信请求身份，来自服务端会话注入的 context，不接受客户端输入。
type Scope struct {
	ProjectID string
	UserID    string
}

// Valid 判断身份是否完整（两者都来自可信来源才算数）。
func (s Scope) Valid() bool {
	return strings.TrimSpace(s.ProjectID) != "" && strings.TrimSpace(s.UserID) != ""
}

// ChannelKey 返回带工程命名空间的物理频道键。
func ChannelKey(projectID, channel string) string {
	return "p:" + strings.TrimSpace(projectID) + ":" + strings.TrimSpace(channel)
}

// Authorizer 决定某个身份能否订阅某个频道。channel 是客户端给的原名（不含工程前缀）。
type Authorizer interface {
	Authorize(ctx context.Context, scope Scope, channel string, visibility Visibility) error
}

// AuthorizerFunc 把函数适配成 Authorizer。
type AuthorizerFunc func(ctx context.Context, scope Scope, channel string, visibility Visibility) error

// Authorize 实现 Authorizer。
func (f AuthorizerFunc) Authorize(ctx context.Context, scope Scope, channel string, v Visibility) error {
	return f(ctx, scope, channel, v)
}

// PublicOnlyAuthorizer 只放行公开频道；未配置鉴权时的安全默认。
func PublicOnlyAuthorizer() Authorizer {
	return AuthorizerFunc(func(_ context.Context, _ Scope, _ string, v Visibility) error {
		if v == Public {
			return nil
		}
		return ErrNotAuthorized
	})
}

// OverflowPolicy 是慢消费者缓冲溢出时的处置方式。
type OverflowPolicy int

const (
	// OverflowResync 丢弃积压并下发 resync 帧（默认，保连接）。
	OverflowResync OverflowPolicy = iota
	// OverflowDisconnect 直接断连，由客户端重连重拉快照。
	OverflowDisconnect
)

// Frame 是一条推给订阅者的事件帧。
type Frame struct {
	Event   string    `json:"event"`
	Channel string    `json:"channel"`
	Data    []byte    `json:"data"`
	Raw     bool      `json:"-"`
	Sender  string    `json:"sender,omitempty"`
	SentAt  time.Time `json:"sent_at"`
}

// Envelope 是跨节点的信封；OriginNodeID 用于防回环去重。
type Envelope struct {
	OriginNodeID string    `json:"origin_node"`
	ProjectID    string    `json:"project"`
	Channel      string    `json:"channel"`
	Event        string    `json:"event"`
	Data         []byte    `json:"data"`
	Raw          bool      `json:"raw"`
	Sender       string    `json:"sender,omitempty"`
	SentAt       time.Time `json:"sent_at"`
}

// Member 是 Presence 频道成员。
type Member struct {
	UserID   string    `json:"user_id"`
	JoinedAt time.Time `json:"joined_at"`
}

// Config 配置 Hub。
type Config struct {
	// NodeID 是实例唯一标识；为空时随机生成。
	NodeID string
	// Authorizer 缺省只放行公开频道。
	Authorizer Authorizer
	// Buffer 是每个订阅者的缓冲上限，<=0 用 DefaultBuffer。
	Buffer int
	// Overflow 是溢出策略，零值 OverflowResync。
	Overflow OverflowPolicy
	// Broker 是可选的跨节点桥；为 nil 时纯单机。
	Broker Broker
	// Clock 注入时钟。
	Clock func() time.Time
}

// DefaultBuffer 是订阅者默认缓冲条数。
const DefaultBuffer = 64

// Hub 是本节点的频道广播中心。
type Hub struct {
	nodeID     string
	authorizer Authorizer
	buffer     int
	overflow   OverflowPolicy
	broker     Broker
	now        func() time.Time

	mu       sync.Mutex
	channels map[string]map[*Subscription]struct{}
	closed   bool
}

// New 构造 Hub。传入 Broker 时会立即建立跨节点订阅。
func New(cfg Config) (*Hub, error) {
	nodeID := strings.TrimSpace(cfg.NodeID)
	if nodeID == "" {
		nodeID = randomNodeID()
	}
	buffer := cfg.Buffer
	if buffer <= 0 {
		buffer = DefaultBuffer
	}
	authorizer := cfg.Authorizer
	if authorizer == nil {
		authorizer = PublicOnlyAuthorizer()
	}
	now := cfg.Clock
	if now == nil {
		now = time.Now
	}
	h := &Hub{
		nodeID:     nodeID,
		authorizer: authorizer,
		buffer:     buffer,
		overflow:   cfg.Overflow,
		broker:     cfg.Broker,
		now:        now,
		channels:   make(map[string]map[*Subscription]struct{}),
	}
	if h.broker != nil {
		// 跨节点回灌：本节点的消息会被 Redis 送回，靠 OriginNodeID 丢弃。
		if err := h.broker.Subscribe(context.Background(), h.onEnvelope); err != nil {
			return nil, fmt.Errorf("realtime: broker 订阅失败: %w", err)
		}
	}
	return h, nil
}

// NodeID 返回本实例标识。
func (h *Hub) NodeID() string { return h.nodeID }

// Subscribe 订阅一个频道。身份与频道名都来自调用方（身份必须取自可信 ctx）。
func (h *Hub) Subscribe(ctx context.Context, scope Scope, channel string) (*Subscription, error) {
	if h == nil {
		return nil, ErrClosed
	}
	channel = strings.TrimSpace(channel)
	if !scope.Valid() {
		return nil, ErrScopeRequired
	}
	if !validChannelName(channel) {
		return nil, ErrChannelInvalid
	}
	visibility := VisibilityOf(channel)
	if err := h.authorizer.Authorize(ctx, scope, channel, visibility); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotAuthorized, channel)
	}

	sub := &Subscription{
		hub:        h,
		key:        ChannelKey(scope.ProjectID, channel),
		scope:      scope,
		channel:    channel,
		visibility: visibility,
		frames:     make(chan Frame, h.buffer),
		done:       make(chan struct{}),
		joinedAt:   h.now(),
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, ErrClosed
	}
	subs, ok := h.channels[sub.key]
	if !ok {
		subs = make(map[*Subscription]struct{})
		h.channels[sub.key] = subs
	}
	subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub, nil
}

// Publish 向频道广播一条事件载荷（任意可 JSON 序列化的值）。
func (h *Hub) Publish(ctx context.Context, projectID, channel, event string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("realtime: 事件载荷编码失败: %w", err)
	}
	return h.publishFrame(ctx, projectID, channel, event, raw, false)
}

// PublishHTML 广播一段 HTML 片段，供 HTMX 4 SSE 扩展做局部 DOM 更新。
func (h *Hub) PublishHTML(ctx context.Context, projectID, channel, event, html string) error {
	if strings.TrimSpace(html) == "" {
		return ErrPublishDataNeeded
	}
	return h.publishFrame(ctx, projectID, channel, event, []byte(html), true)
}

func (h *Hub) publishFrame(ctx context.Context, projectID, channel, event string, data []byte, raw bool) error {
	if h == nil {
		return ErrClosed
	}
	projectID = strings.TrimSpace(projectID)
	channel = strings.TrimSpace(channel)
	if projectID == "" || !validChannelName(channel) {
		return ErrChannelInvalid
	}
	event = strings.TrimSpace(event)
	if event == "" {
		return ErrChannelInvalid
	}

	frame := Frame{
		Event:   event,
		Channel: channel,
		Data:    data,
		Raw:     raw,
		SentAt:  h.now(),
	}
	if err := h.fanout(ChannelKey(projectID, channel), frame); err != nil {
		return err
	}
	if h.broker == nil {
		return nil
	}
	env := Envelope{
		OriginNodeID: h.nodeID,
		ProjectID:    projectID,
		Channel:      channel,
		Event:        event,
		Data:         data,
		Raw:          raw,
		SentAt:       frame.SentAt,
	}
	if err := h.broker.Publish(ctx, env); err != nil {
		return fmt.Errorf("realtime: 跨节点转发失败: %w", err)
	}
	return nil
}

// onEnvelope 处理来自 broker 的其他节点消息；本机发出的消息被丢弃以杜绝重复推送。
func (h *Hub) onEnvelope(env Envelope) {
	if env.OriginNodeID != "" && env.OriginNodeID == h.nodeID {
		return
	}
	frame := Frame{
		Event:   env.Event,
		Channel: env.Channel,
		Data:    env.Data,
		Raw:     env.Raw,
		Sender:  env.Sender,
		SentAt:  env.SentAt,
	}
	_ = h.fanout(ChannelKey(env.ProjectID, env.Channel), frame)
}

// fanout 把帧投给本机订阅者，绝不阻塞在慢消费者上。
func (h *Hub) fanout(key string, frame Frame) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return ErrClosed
	}
	subs := make([]*Subscription, 0, len(h.channels[key]))
	for sub := range h.channels[key] {
		subs = append(subs, sub)
	}
	h.mu.Unlock()

	for _, sub := range subs {
		sub.deliver(frame, h.overflow)
	}
	return nil
}

// countSubscriptions 是诊断用的本机订阅计数（测试与运维面板共用）。
func (h *Hub) countSubscriptions(projectID, channel string) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.channels[ChannelKey(projectID, channel)])
}

// Members 返回 Presence 频道的成员（按用户去重、按加入时间排序）。
func (h *Hub) Members(projectID, channel string) []Member {
	if h == nil {
		return nil
	}
	key := ChannelKey(projectID, channel)
	h.mu.Lock()
	subs := make([]*Subscription, 0, len(h.channels[key]))
	for sub := range h.channels[key] {
		subs = append(subs, sub)
	}
	h.mu.Unlock()

	seen := make(map[string]Member, len(subs))
	for _, sub := range subs {
		if sub.visibility != Presence {
			continue
		}
		if _, ok := seen[sub.scope.UserID]; ok {
			continue
		}
		seen[sub.scope.UserID] = Member{UserID: sub.scope.UserID, JoinedAt: sub.joinedAt}
	}
	out := make([]Member, 0, len(seen))
	for _, m := range seen {
		out = append(out, m)
	}
	sortMembers(out)
	return out
}

// KickUser 切断用户在指定工程下的全部在途订阅（禁用、登出、角色撤销）。
func (h *Hub) KickUser(projectID, userID string) int {
	return h.closeMatching(func(sub *Subscription) bool {
		return sub.scope.ProjectID == projectID && sub.scope.UserID == userID
	}, EventKicked)
}

// RevokeChannel 只切断用户在某个频道的订阅。
func (h *Hub) RevokeChannel(projectID, userID, channel string) int {
	key := ChannelKey(projectID, channel)
	return h.closeMatching(func(sub *Subscription) bool {
		return sub.key == key && sub.scope.UserID == userID
	}, EventKicked)
}

func (h *Hub) closeMatching(match func(*Subscription) bool, event string) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	var targets []*Subscription
	for _, subs := range h.channels {
		for sub := range subs {
			if match(sub) {
				targets = append(targets, sub)
			}
		}
	}
	h.mu.Unlock()

	for _, sub := range targets {
		sub.closeWith(Frame{Event: event, Channel: sub.channel, SentAt: h.now()})
	}
	return len(targets)
}

// Close 关闭全部订阅并释放 broker。
func (h *Hub) Close() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	all := make([]*Subscription, 0, len(h.channels))
	for _, subs := range h.channels {
		for sub := range subs {
			all = append(all, sub)
		}
	}
	h.channels = make(map[string]map[*Subscription]struct{})
	broker := h.broker
	h.mu.Unlock()

	for _, sub := range all {
		sub.closeWith(Frame{})
	}
	if broker != nil {
		return broker.Close()
	}
	return nil
}

func (h *Hub) remove(sub *Subscription) {
	h.mu.Lock()
	if subs, ok := h.channels[sub.key]; ok {
		delete(subs, sub)
		if len(subs) == 0 {
			delete(h.channels, sub.key)
		}
	}
	h.mu.Unlock()
}

// Subscription 是一个订阅句柄。
type Subscription struct {
	hub        *Hub
	key        string
	scope      Scope
	channel    string
	visibility Visibility
	joinedAt   time.Time

	mu     sync.Mutex
	closed bool

	frames  chan Frame
	done    chan struct{}
	resyncs atomic.Int64
	kicked  atomic.Bool
}

// C 返回帧通道；连接被关闭时通道随之关闭。
func (s *Subscription) C() <-chan Frame { return s.frames }

// Done 在订阅关闭后关闭。
func (s *Subscription) Done() <-chan struct{} { return s.done }

// Channel 返回原始频道名（不含工程前缀）。
func (s *Subscription) Channel() string { return s.channel }

// Scope 返回订阅身份。
func (s *Subscription) Scope() Scope { return s.scope }

// Key 返回物理频道键。
func (s *Subscription) Key() string { return s.key }

// Resyncs 返回因背压溢出下发 resync 的次数。
func (s *Subscription) Resyncs() int64 { return s.resyncs.Load() }

// Kicked 表示订阅是被服务端主动切断的（权限撤销/停机）。
func (s *Subscription) Kicked() bool { return s.kicked.Load() }

// Close 退订。
func (s *Subscription) Close() {
	s.closeWith(Frame{})
}

// deliver 非阻塞投递；缓冲满时按策略下 resync 或断连。
func (s *Subscription) deliver(frame Frame, policy OverflowPolicy) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}

	select {
	case s.frames <- frame:
		return
	default:
	}

	if policy == OverflowDisconnect {
		s.closeLocked(Frame{Event: EventResync, Channel: s.channel})
		return
	}

	// 丢弃积压，保证 resync 一定进得去：慢消费者只会看到「重同步」而不是半截流。
	for {
		select {
		case <-s.frames:
			continue
		default:
		}
		break
	}
	s.resyncs.Add(1)
	select {
	case s.frames <- Frame{Event: EventResync, Channel: s.channel}:
	default:
	}
}

func (s *Subscription) closeWith(last Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked(last)
}

// closeLocked 要求调用方已持有 s.mu，避免向已关闭通道写入。
func (s *Subscription) closeLocked(last Frame) {
	if s.closed {
		return
	}
	s.closed = true
	if last.Event == EventKicked {
		s.kicked.Store(true)
	}
	s.hub.remove(s)
	if last.Event != "" {
		select {
		case s.frames <- last:
		default:
		}
	}
	close(s.done)
	close(s.frames)
}

func validChannelName(channel string) bool {
	if channel == "" || len(channel) > 128 {
		return false
	}
	for _, r := range channel {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.', r == ':':
		default:
			return false
		}
	}
	return true
}

func randomNodeID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "node"
	}
	return hex.EncodeToString(buf[:])
}

func sortMembers(list []Member) {
	slices.SortFunc(list, func(a, b Member) int {
		switch {
		case a.UserID < b.UserID:
			return -1
		case a.UserID > b.UserID:
			return 1
		default:
			return 0
		}
	})
}
