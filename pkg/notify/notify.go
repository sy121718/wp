// Package notify 是多通道通知中心：一条消息按通道独立记账、独立重试。
//
// 设计要点：
//   - 每个通道的投递结果独立记录在 SendResult.ChannelResults 里，一个通道失败不影响其他通道；
//   - 每条通知带确定性 NotificationID（调用方给或按内容派生），下游按它做幂等去重；
//   - RetryFailed 只重试上次失败的通道，已成功的通道不会重复发送。
//
// 本包是纯基础设施：不 import internal/**，不持有包级可变状态。
package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	json "go_wp/pkg/jsonx"
)

// DefaultChannelTimeout 是单通道投递的默认超时。
const DefaultChannelTimeout = 15 * time.Second

// 内置通道名。
const (
	ChannelMail    = "mail"
	ChannelWebhook = "webhook"
	ChannelInbox   = "inbox"
)

// ErrNoChannel 表示 Dispatcher 没有任何可用通道。
var ErrNoChannel = errors.New("notify: 没有注册任何通知通道")

// Message 是一条待投递的通知。
//
// ID 为空时由 Dispatcher 按内容派生确定性通知号；调用方想让「同一业务事件只通知一次」
// 时可直接传入业务侧幂等键（例如订单号 + 事件名）。
type Message struct {
	ID      string         `json:"id,omitempty"`
	Subject string         `json:"subject"`
	Body    string         `json:"body"`
	HTML    string         `json:"html,omitempty"`
	To      []string       `json:"to,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// Notification 是交给通道投递的只读值对象：ID 已定稿，通道不得改写消息内容。
type Notification struct {
	ID string `json:"id"`
	Message
}

// SendResult 是一次发送的按通道记账结果。
type SendResult struct {
	// NotificationID 是本次（含后续重试）共用的幂等通知号。
	NotificationID string `json:"notification_id"`
	// ChannelResults 按通道名记录成功（nil）或失败（error）。
	ChannelResults map[string]error `json:"-"`
	// SentAt 是本次发送完成时刻。
	SentAt time.Time `json:"sent_at"`
}

// Failed 返回失败的通道名（按字母序，便于断言与日志）。
func (r SendResult) Failed() []string {
	out := make([]string, 0, len(r.ChannelResults))
	for name, err := range r.ChannelResults {
		if err != nil {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// OK 表示所有通道都成功。
func (r SendResult) OK() bool { return len(r.Failed()) == 0 }

// Err 汇总失败通道的错误，供上层落到日志或任务失败原因。
func (r SendResult) Err() error {
	failed := r.Failed()
	if len(failed) == 0 {
		return nil
	}
	errs := make([]error, 0, len(failed))
	for _, name := range failed {
		errs = append(errs, fmt.Errorf("%s: %w", name, r.ChannelResults[name]))
	}
	return errors.Join(errs...)
}

// Channel 是一个投递通道（邮件、webhook、站内信……）。
type Channel interface {
	// Name 是通道在记账与重试里使用的稳定标识。
	Name() string
	// Send 投递一条通知；返回 error 表示该通道失败，由调用方决定是否重试。
	Send(ctx context.Context, n Notification) error
}

// Dispatcher 按注册顺序把消息投给所有通道，并记录每通道结果。
type Dispatcher struct {
	mu       sync.RWMutex
	channels map[string]Channel
	order    []string
	timeout  time.Duration
	now      func() time.Time
}

// Option 配置 Dispatcher。
type Option func(*Dispatcher)

// WithChannelTimeout 设置单通道投递超时（其它通道不受影响）。
func WithChannelTimeout(d time.Duration) Option {
	return func(d2 *Dispatcher) {
		if d > 0 {
			d2.timeout = d
		}
	}
}

// WithClock 注入时钟，供测试固定 SentAt。
func WithClock(now func() time.Time) Option {
	return func(d *Dispatcher) {
		if now != nil {
			d.now = now
		}
	}
}

// New 构造通知中心。重复通道名以最后一次注册为准。
func New(channels ...Channel) *Dispatcher {
	return NewWithOptions(nil, channels...)
}

// NewWithOptions 构造通知中心并应用选项（超时、时钟）。
func NewWithOptions(opts []Option, channels ...Channel) *Dispatcher {
	d := &Dispatcher{
		channels: make(map[string]Channel),
		timeout:  DefaultChannelTimeout,
		now:      time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(d)
		}
	}
	for _, c := range channels {
		d.Register(c)
	}
	return d
}

// Register 注册（或替换）一个通道。
func (d *Dispatcher) Register(c Channel) {
	if d == nil || c == nil {
		return
	}
	name := strings.TrimSpace(c.Name())
	if name == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.channels[name]; !exists {
		d.order = append(d.order, name)
	}
	d.channels[name] = c
}

// Channels 返回已注册的通道名（按注册顺序）。
func (d *Dispatcher) Channels() []string {
	if d == nil {
		return nil
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]string, len(d.order))
	copy(out, d.order)
	return out
}

// Send 把消息投给全部通道。单通道失败只记账，不影响其他通道。
//
// 返回结果的 NotificationID 由消息 ID 或内容派生：用它做重试与下游去重的锚点。
func (d *Dispatcher) Send(ctx context.Context, msg Message) SendResult {
	if d == nil {
		return SendResult{ChannelResults: map[string]error{}}
	}
	d.mu.RLock()
	names := make([]string, len(d.order))
	copy(names, d.order)
	channels := make(map[string]Channel, len(d.channels))
	for k, v := range d.channels {
		channels[k] = v
	}
	d.mu.RUnlock()

	result := SendResult{
		NotificationID: NotificationID(msg),
		ChannelResults: make(map[string]error, len(names)),
		SentAt:         d.now(),
	}
	if len(names) == 0 {
		result.ChannelResults = map[string]error{}
		return result
	}

	notification := Notification{ID: result.NotificationID, Message: msg}
	notification.Message.ID = result.NotificationID

	for _, name := range names {
		result.ChannelResults[name] = d.deliver(ctx, channels[name], notification)
	}
	result.SentAt = d.now()
	return result
}

// RetryFailed 只重试上次失败的通道，沿用同一个 NotificationID。
//
// 成功过的通道不会再次投递；没有失败通道时原样返回 prev。
func (d *Dispatcher) RetryFailed(ctx context.Context, msg Message, prev SendResult) SendResult {
	if d == nil || prev.NotificationID == "" {
		return SendResult{NotificationID: NotificationID(msg), ChannelResults: map[string]error{}}
	}
	// 重试必须共用原通知号，否则下游幂等去重会失效。
	msg.ID = prev.NotificationID

	d.mu.RLock()
	channels := make(map[string]Channel, len(d.channels))
	for k, v := range d.channels {
		channels[k] = v
	}
	d.mu.RUnlock()

	result := SendResult{
		NotificationID: prev.NotificationID,
		ChannelResults: make(map[string]error, len(channels)),
		SentAt:         d.now(),
	}
	notification := Notification{ID: prev.NotificationID, Message: msg}
	notification.Message.ID = prev.NotificationID

	failed := prev.Failed()
	for _, name := range failed {
		channel, ok := channels[name]
		if !ok {
			// 通道已被移除：保留原失败事实，避免把「没发出去」记成成功。
			result.ChannelResults[name] = fmt.Errorf("notify: 通道 %s 已注销", name)
			continue
		}
		result.ChannelResults[name] = d.deliver(ctx, channel, notification)
	}
	result.SentAt = d.now()
	return result
}

func (d *Dispatcher) deliver(ctx context.Context, channel Channel, notification Notification) (err error) {
	if channel == nil {
		return errors.New("notify: 通道未注册")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("notify: 通道 %s panic: %v", channel.Name(), r)
		}
	}()

	timeout := d.timeout
	if timeout <= 0 {
		timeout = DefaultChannelTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return channel.Send(ctx, notification)
}

// NotificationID 返回消息的确定性通知号：显式 ID 优先，否则按内容派生。
func NotificationID(msg Message) string {
	if id := strings.TrimSpace(msg.ID); id != "" {
		return id
	}
	payload := struct {
		Subject string         `json:"subject"`
		Body    string         `json:"body"`
		HTML    string         `json:"html"`
		To      []string       `json:"to"`
		Data    map[string]any `json:"data"`
	}{msg.Subject, msg.Body, msg.HTML, msg.To, msg.Data}

	raw, err := json.Marshal(payload)
	if err != nil {
		// 稳定的退路：JSON 编码失败时按拼接串派生，仍保持确定性。
		raw = []byte(msg.Subject + "\x00" + msg.Body + "\x00" + strings.Join(msg.To, ","))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}
