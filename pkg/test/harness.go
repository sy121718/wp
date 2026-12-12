// Package test 提供实例级隔离的全栈测试套件：假时钟、内存队列、内存缓存、
// 内存存储与 HTTP 断言客户端。
//
// 边界：本包只供测试使用，生产代码禁止 import（由
// public/test/architecture/testkit_boundary_test.go 守死）。
package test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/cache"
	"go_wp/pkg/clock"
	"go_wp/pkg/queue/provider"
	"go_wp/pkg/storage"
)

// DefaultClockStart 是假时钟的固定起点，保证两次运行的相对时间一致。
var DefaultClockStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// AppFactory 由调用方（通常是 public/test/support）提供真实应用装配。
//
// 返回的 cleanup 不能为 nil 时由 Harness 在测试结束时调用。
type AppFactory func(tb testing.TB) (handler http.Handler, cleanup func())

// Option 配置 Harness 的可选依赖。
type Option func(*config)

type config struct {
	handler    http.Handler
	appFactory AppFactory
	db         *gorm.DB
	fakeClock  *clock.Fake
	timeout    time.Duration
}

// WithHandler 直接挂一个 http.Handler（如已构造好的 gin.Engine）。
func WithHandler(handler http.Handler) Option {
	return func(c *config) { c.handler = handler }
}

// WithAppFactory 由夹具延迟构造真实应用，测试结束时自动清理。
func WithAppFactory(factory AppFactory) Option {
	return func(c *config) { c.appFactory = factory }
}

// WithDB 注入已迁移的数据库句柄（由 public/test/support 克隆模板库得到）。
func WithDB(db *gorm.DB) Option {
	return func(c *config) { c.db = db }
}

// WithClock 注入外部假时钟；缺省由 Harness 自建。
func WithClock(fake *clock.Fake) Option {
	return func(c *config) { c.fakeClock = fake }
}

// WithClientTimeout 设置测试 HTTP 客户端超时（默认 5s）。
func WithClientTimeout(timeout time.Duration) Option {
	return func(c *config) { c.timeout = timeout }
}

// Harness 是一次测试的隔离运行环境。
//
// 每个字段都是实例对象，不使用包级替身，因此两个 Harness 可以在 t.Parallel()
// 下并发运行而互不串态。
type Harness struct {
	tb      testing.TB
	clock   *clock.Fake
	queue   *queueprovider.MemoryProvider
	cache   *cache.LocalCache[string, string]
	storage storage.Disk
	db      *gorm.DB

	server *httptest.Server
	client *http.Client
}

// New 构造隔离的 Harness；未提供的依赖一律用实例级内存实现。
func New(tb testing.TB, opts ...Option) *Harness {
	tb.Helper()

	cfg := config{timeout: 5 * time.Second}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	h := &Harness{tb: tb}
	h.clock = cfg.fakeClock
	if h.clock == nil {
		h.clock = clock.NewFake(DefaultClockStart)
	}
	h.queue = queueprovider.NewMemoryProvider()
	h.cache = cache.NewLocalCache[string, string](cache.LocalOptions[string, string]{Capacity: 256})
	tb.Cleanup(func() {
		if err := h.cache.Close(); err != nil {
			tb.Errorf("关闭测试缓存：%v", err)
		}
	})
	h.storage = storage.NewMemory()
	h.db = cfg.db

	handler := cfg.handler
	if cfg.appFactory != nil {
		built, cleanup := cfg.appFactory(tb)
		handler = built
		if cleanup != nil {
			tb.Cleanup(cleanup)
		}
	}
	if handler != nil {
		h.server = httptest.NewServer(handler)
		tb.Cleanup(h.server.Close)
		h.client = &http.Client{Timeout: cfg.timeout}
	}
	return h
}

// Clock 返回本 Harness 的假时钟。
func (h *Harness) Clock() *clock.Fake { return h.clock }

// Queue 返回本 Harness 的内存队列；不同 Harness 之间互不可见。
func (h *Harness) Queue() *queueprovider.MemoryProvider { return h.queue }

// Cache 返回本 Harness 的内存缓存。
func (h *Harness) Cache() *cache.LocalCache[string, string] { return h.cache }

// Storage 返回本 Harness 的内存磁盘。
func (h *Harness) Storage() storage.Disk { return h.storage }

// DB 返回注入的数据库句柄；未注入时为 nil。
func (h *Harness) DB() *gorm.DB { return h.db }

// Server 返回底层 httptest 服务；未挂 handler 时为 nil。
func (h *Harness) Server() *httptest.Server { return h.server }

// BaseURL 返回测试服务地址；未挂 handler 时返回空串。
func (h *Harness) BaseURL() string {
	if h.server == nil {
		return ""
	}
	return h.server.URL
}
