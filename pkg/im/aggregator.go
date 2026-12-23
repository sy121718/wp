package im

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// SplitText 按字符数上限拆分长文本，优先在换行边界切分。
func SplitText(text string, maxRunes int) []string {
	if text == "" {
		return nil
	}
	if maxRunes <= 0 || utf8.RuneCountInString(text) <= maxRunes {
		return []string{text}
	}
	runes := []rune(text)
	var out []string
	for len(runes) > 0 {
		if len(runes) <= maxRunes {
			out = append(out, string(runes))
			break
		}
		cut := maxRunes
		for i := maxRunes; i > maxRunes/2; i-- {
			if runes[i-1] == '\n' {
				cut = i
				break
			}
		}
		part := strings.TrimRight(string(runes[:cut]), "\n")
		if part != "" {
			out = append(out, part)
		}
		runes = runes[cut:]
	}
	return out
}

// DedupCache 提供带 TTL 与容量上限的并发安全入站消息去重。
type DedupCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	maxSize int
	items   map[string]time.Time
}

// NewDedupCache 构造去重缓存。
func NewDedupCache(ttl time.Duration, maxSize int) *DedupCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if maxSize <= 0 {
		maxSize = 4096
	}
	return &DedupCache{
		ttl:     ttl,
		maxSize: maxSize,
		items:   make(map[string]time.Time),
	}
}

// SeenOrAdd 若 key 尚未过期则返回 true（重复）并跳过；否则记录后返回 false。
func (d *DedupCache) SeenOrAdd(key string) bool {
	if d == nil || key == "" {
		return false
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if exp, ok := d.items[key]; ok && now.Before(exp) {
		return true
	}
	if len(d.items) >= d.maxSize {
		for k, exp := range d.items {
			if !now.Before(exp) {
				delete(d.items, k)
			}
		}
		if len(d.items) >= d.maxSize {
			for k := range d.items {
				delete(d.items, k)
				if len(d.items) < d.maxSize {
					break
				}
			}
		}
	}
	d.items[key] = now.Add(d.ttl)
	return false
}

// Aggregator 按会话键在短窗口内合并连发消息，避免连续多条输入重复触发推理。
type Aggregator struct {
	window  time.Duration
	handler func(ctx context.Context, sessionKey string, events []InboundEvent)

	mu       sync.Mutex
	stopped  bool
	ctx      context.Context
	cancel   context.CancelFunc
	buckets  map[string]*aggBucket
	wg       sync.WaitGroup
}

type aggBucket struct {
	events []InboundEvent
	timer  *time.Timer
	gen    uint64
}

// NewAggregator 构造连发消息聚合器。
func NewAggregator(window time.Duration, handler func(ctx context.Context, sessionKey string, events []InboundEvent)) *Aggregator {
	if window <= 0 {
		window = 1500 * time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Aggregator{
		window:  window,
		handler: handler,
		ctx:     ctx,
		cancel:  cancel,
		buckets: make(map[string]*aggBucket),
	}
}

// Push 将一条事件投入会话聚合桶，窗口到期后一次性交付。
func (a *Aggregator) Push(sessionKey string, ev InboundEvent) {
	if a == nil || a.handler == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopped {
		return
	}
	b, ok := a.buckets[sessionKey]
	if !ok {
		b = &aggBucket{}
		a.buckets[sessionKey] = b
	}
	b.events = append(b.events, ev)
	b.gen++
	myGen := b.gen
	if b.timer != nil {
		b.timer.Stop()
	}
	b.timer = time.AfterFunc(a.window, func() {
		a.flush(sessionKey, myGen)
	})
}

func (a *Aggregator) flush(sessionKey string, expectedGen uint64) {
	a.mu.Lock()
	b, ok := a.buckets[sessionKey]
	if !ok || a.stopped || b.gen != expectedGen {
		a.mu.Unlock()
		return
	}
	delete(a.buckets, sessionKey)
	events := b.events
	a.wg.Add(1)
	a.mu.Unlock()

	defer a.wg.Done()
	defer func() { _ = recover() }()
	a.handler(a.ctx, sessionKey, events)
}

// Stop 取消未决计时器并等待已在执行的回调结束。
func (a *Aggregator) Stop() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return
	}
	a.stopped = true
	a.cancel()
	for k, b := range a.buckets {
		if b.timer != nil {
			b.timer.Stop()
		}
		delete(a.buckets, k)
	}
	a.mu.Unlock()
	a.wg.Wait()
}
