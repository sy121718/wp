package realtime

import (
	"context"
	"strings"
	"sync"

	"github.com/redis/go-redis/v9"

	json "go_wp/pkg/jsonx"
)

// DefaultRedisTopic 是跨节点广播的默认主题。
const DefaultRedisTopic = "realtime:bus"

// RedisBroker 是基于 Redis Pub/Sub 的跨节点桥。
//
// 它只做「把信封投出去 + 收回来」，防回环由 Hub 按 OriginNodeID 负责；
// Redis 不可用时 Publish 返回错误，业务侧可选择降级为单机推送。
type RedisBroker struct {
	client redis.UniversalClient
	topic  string

	startOnce sync.Once
	closeOnce sync.Once
	done      chan struct{}

	mu       sync.RWMutex
	handlers []func(Envelope)
}

// NewRedisBroker 构造 Redis 桥；topic 为空用 DefaultRedisTopic。
func NewRedisBroker(client redis.UniversalClient, topic string) *RedisBroker {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		topic = DefaultRedisTopic
	}
	return &RedisBroker{client: client, topic: topic, done: make(chan struct{})}
}

// Publish 实现 Broker。
func (b *RedisBroker) Publish(ctx context.Context, env Envelope) error {
	if b == nil || b.client == nil {
		return ErrBrokerClosed
	}
	select {
	case <-b.done:
		return ErrBrokerClosed
	default:
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return b.client.Publish(ctx, b.topic, raw).Err()
}

// Subscribe 实现 Broker：注册处理函数并启动唯一读取循环。
func (b *RedisBroker) Subscribe(_ context.Context, fn func(Envelope)) error {
	if b == nil || b.client == nil || fn == nil {
		return nil
	}
	b.mu.Lock()
	b.handlers = append(b.handlers, fn)
	b.mu.Unlock()

	b.startOnce.Do(func() {
		go b.loop()
	})
	return nil
}

func (b *RedisBroker) loop() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pubsub := b.client.Subscribe(ctx, b.topic)
	defer func() { _ = pubsub.Close() }()

	messages := pubsub.Channel()
	for {
		select {
		case <-b.done:
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			var env Envelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				continue
			}
			b.dispatch(env)
		}
	}
}

func (b *RedisBroker) dispatch(env Envelope) {
	b.mu.RLock()
	handlers := make([]func(Envelope), len(b.handlers))
	copy(handlers, b.handlers)
	b.mu.RUnlock()

	for _, fn := range handlers {
		fn(env)
	}
}

// Close 实现 Broker：停止读取循环。
func (b *RedisBroker) Close() error {
	if b == nil {
		return nil
	}
	b.closeOnce.Do(func() { close(b.done) })
	return nil
}
