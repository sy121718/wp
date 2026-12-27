package queueprovider

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"sync"
	"time"

	"go_wp/pkg/logger"

	"github.com/hibiken/asynq"
)

type asynqProvider struct {
	client       *asynq.Client
	server       *asynq.Server
	serveMux     *asynq.ServeMux
	handlers     map[string]Handler
	muxBound     map[string]bool
	shuttingDown bool
	mu           sync.RWMutex
}

const (
	defaultQueueConcurrency = 10
	defaultQueueRedisHost   = "127.0.0.1"
	defaultQueueRedisPort   = 6379
	defaultQueueRedisPass   = ""
	defaultQueueRedisDB     = 0
)

func getDefaultConfig() Config {
	return Config{
		Concurrency: defaultQueueConcurrency,
		Queues: map[string]int{
			"critical": 6,
			"default":  3,
			"low":      1,
		},
		Redis: RedisConfig{
			Host:     defaultQueueRedisHost,
			Port:     defaultQueueRedisPort,
			Password: defaultQueueRedisPass,
			DB:       defaultQueueRedisDB,
		},
	}
}

func normalizeAsynqConfig(cfg Config) Config {
	defaultCfg := getDefaultConfig()
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = defaultCfg.Concurrency
	}
	if len(cfg.Queues) == 0 {
		cfg.Queues = defaultCfg.Queues
	}
	if cfg.Redis.Host == "" {
		cfg.Redis.Host = defaultCfg.Redis.Host
	}
	if cfg.Redis.Port == 0 {
		cfg.Redis.Port = defaultCfg.Redis.Port
	}
	return cfg
}

func applyOptions(opts []Option) ([]asynq.Option, error) {
	if len(opts) == 0 {
		return nil, nil
	}

	cfg := providerOptionBag{}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}
	return cfg.asynqOptions, nil
}

func (p *asynqProvider) ensureClientReady() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.client == nil {
		return errors.New("任务队列客户端未初始化")
	}
	return nil
}

func (p *asynqProvider) ensureServerReady() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.server == nil || p.serveMux == nil {
		return errors.New("任务队列服务端未初始化")
	}
	return nil
}

func (p *asynqProvider) Init(in Config) error {
	cfg := normalizeAsynqConfig(in)

	p.mu.Lock()
	if p.client != nil && p.server != nil && p.serveMux != nil {
		p.mu.Unlock()
		return nil
	}

	redisOpt := asynq.RedisClientOpt{
		Addr:     fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	}

	p.client = asynq.NewClient(redisOpt)
	p.serveMux = asynq.NewServeMux()
	p.muxBound = make(map[string]bool, len(p.handlers))
	p.server = asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: cfg.Concurrency,
			Queues:      cfg.Queues,
		},
	)

	taskTypes := make([]string, 0, len(p.handlers))
	for taskType := range p.handlers {
		taskTypes = append(taskTypes, taskType)
		p.muxBound[taskType] = true
	}
	mux := p.serveMux
	p.mu.Unlock()

	for _, taskType := range taskTypes {
		t := taskType
		mux.HandleFunc(t, func(ctx context.Context, task *asynq.Task) error {
			return p.dispatchTask(ctx, t, task.Payload())
		})
	}

	return nil
}

func (p *asynqProvider) dispatchTask(ctx context.Context, taskType string, payload []byte) error {
	p.mu.RLock()
	h := p.handlers[taskType]
	p.mu.RUnlock()
	if h == nil {
		return fmt.Errorf("未找到任务处理器: %s", taskType)
	}
	return h(ctx, payload)
}

func (p *asynqProvider) Start() error {
	if err := p.ensureServerReady(); err != nil {
		return err
	}

	p.mu.RLock()
	s := p.server
	m := p.serveMux
	p.mu.RUnlock()

	go func() {
		if err := s.Start(m); err != nil {
			logger.Scene("queue").Error(err, "队列 worker 异常退出")
		}
	}()
	return nil
}

func (p *asynqProvider) IsInited() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.client != nil && p.server != nil && p.serveMux != nil
}

func (p *asynqProvider) Shutdown() error {
	p.mu.Lock()
	if p.shuttingDown {
		p.mu.Unlock()
		return nil
	}
	s := p.server
	p.server = nil
	p.shuttingDown = true
	p.mu.Unlock()

	// 不持锁阻塞等待 server.Shutdown()，避免与在途 worker 的 dispatchTask / Enqueue（均需 RLock）死锁。
	if s != nil {
		s.Shutdown()
	}

	p.mu.Lock()
	c := p.client
	p.client = nil
	p.serveMux = nil
	p.handlers = nil
	p.muxBound = nil
	p.shuttingDown = false
	p.mu.Unlock()

	if c != nil {
		return c.Close()
	}
	return nil
}

func (p *asynqProvider) Enqueue(taskType string, payload any, opts ...Option) error {
	if err := p.ensureClientReady(); err != nil {
		return err
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	asynqOpts, err := applyOptions(opts)
	if err != nil {
		return err
	}

	p.mu.RLock()
	c := p.client
	p.mu.RUnlock()

	task := asynq.NewTask(taskType, data)
	_, err = c.Enqueue(task, asynqOpts...)
	return normalizeAsynqEnqueueError(err)
}

func (p *asynqProvider) EnqueueIn(taskType string, delay time.Duration, payload any, opts ...Option) error {
	if delay <= 0 {
		return fmt.Errorf("延迟时间必须大于 0")
	}

	opts = append(opts, func(cfg *providerOptionBag) error {
		cfg.asynqOptions = append(cfg.asynqOptions, asynq.ProcessIn(delay))
		return nil
	})
	return p.Enqueue(taskType, payload, opts...)
}

func (p *asynqProvider) EnqueueAt(taskType string, at time.Time, payload any, opts ...Option) error {
	if at.IsZero() {
		return fmt.Errorf("执行时间不能为空")
	}

	opts = append(opts, func(cfg *providerOptionBag) error {
		cfg.asynqOptions = append(cfg.asynqOptions, asynq.ProcessAt(at))
		return nil
	})
	return p.Enqueue(taskType, payload, opts...)
}

func (p *asynqProvider) Register(taskType string, handler Handler) {
	p.mu.Lock()
	if p.handlers == nil {
		p.handlers = make(map[string]Handler)
	}
	p.handlers[taskType] = handler

	var mux *asynq.ServeMux
	if p.serveMux != nil && !p.muxBound[taskType] {
		if p.muxBound == nil {
			p.muxBound = make(map[string]bool)
		}
		p.muxBound[taskType] = true
		mux = p.serveMux
	}
	p.mu.Unlock()

	if mux != nil {
		mux.HandleFunc(taskType, func(ctx context.Context, task *asynq.Task) error {
			return p.dispatchTask(ctx, taskType, task.Payload())
		})
	}
}

func WithQueue(name string) Option {
	return func(opts *providerOptionBag) error {
		if name == "" {
			return fmt.Errorf("队列名称不能为空")
		}
		opts.Queue = name
		opts.asynqOptions = append(opts.asynqOptions, asynq.Queue(name))
		return nil
	}
}

func WithMaxRetry(n int) Option {
	return func(opts *providerOptionBag) error {
		if n < 0 {
			return fmt.Errorf("最大重试次数不能小于 0")
		}
		opts.MaxRetry = n
		opts.MaxRetrySet = true
		opts.asynqOptions = append(opts.asynqOptions, asynq.MaxRetry(n))
		return nil
	}
}

func WithTimeout(timeout time.Duration) Option {
	return func(opts *providerOptionBag) error {
		if timeout <= 0 {
			return fmt.Errorf("超时时间必须大于 0")
		}
		opts.Timeout = timeout
		opts.asynqOptions = append(opts.asynqOptions, asynq.Timeout(timeout))
		return nil
	}
}

func WithDeadline(deadline time.Time) Option {
	return func(opts *providerOptionBag) error {
		if deadline.IsZero() {
			return fmt.Errorf("截止时间不能为空")
		}
		opts.Deadline = deadline
		opts.asynqOptions = append(opts.asynqOptions, asynq.Deadline(deadline))
		return nil
	}
}

func WithUnique(ttl time.Duration) Option {
	return func(opts *providerOptionBag) error {
		if ttl <= 0 {
			return fmt.Errorf("唯一锁时间必须大于 0")
		}
		opts.Unique = ttl
		opts.asynqOptions = append(opts.asynqOptions, asynq.Unique(ttl))
		return nil
	}
}

func WithTaskID(id string) Option {
	return func(opts *providerOptionBag) error {
		if id == "" {
			return fmt.Errorf("任务 ID 不能为空")
		}
		opts.TaskID = id
		opts.asynqOptions = append(opts.asynqOptions, asynq.TaskID(id))
		return nil
	}
}

func WithRetention(retention time.Duration) Option {
	return func(opts *providerOptionBag) error {
		if retention <= 0 {
			return fmt.Errorf("保留时长必须大于 0")
		}
		opts.Retention = retention
		opts.asynqOptions = append(opts.asynqOptions, asynq.Retention(retention))
		return nil
	}
}

func NewAsynqProvider() Provider {
	return &asynqProvider{}
}

// normalizeAsynqEnqueueError 只归一Asynq明确的TaskID冲突，并保留原始错误链。
func normalizeAsynqEnqueueError(err error) error {
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return errors.Join(ErrTaskAlreadyExists, err)
	}
	return err
}
