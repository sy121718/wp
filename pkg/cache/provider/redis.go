package cacheprovider

import (
	"context"
	"fmt"
	"sync"

	"go_wp/pkg/logger"

	"github.com/redis/go-redis/v9"
)

const (
	defaultRedisHost     = "127.0.0.1"
	defaultRedisPort     = 6379
	defaultRedisPassword = ""
	defaultRedisDB       = 0
)

type redisProvider struct {
	rdb    redis.UniversalClient
	mu     sync.RWMutex
	inited bool
}

func getDefaultConfig() Config {
	return Config{
		Host:     defaultRedisHost,
		Port:     defaultRedisPort,
		Password: defaultRedisPassword,
		DB:       defaultRedisDB,
	}
}

func normalizeConfig(cfg Config) Config {
	defaultCfg := getDefaultConfig()
	if cfg.Host == "" {
		cfg.Host = defaultCfg.Host
	}
	if cfg.Port == 0 {
		cfg.Port = defaultCfg.Port
	}
	if len(cfg.Addrs) == 0 {
		cfg.Addrs = []string{fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)}
	}
	return cfg
}

func (p *redisProvider) initRedis(in Config) (redis.UniversalClient, error) {
	cfg := normalizeConfig(in)
	// UniversalClient 多地址时使用 Cluster，ClusterOptions 不接收 DB。
	// 显式拒绝无效隔离配置，避免把本应独立的会话和防重放键写入同一库。
	if len(cfg.Addrs) > 1 && cfg.DB != 0 {
		return nil, fmt.Errorf("Redis Cluster 多地址模式要求 redis.db 为 0")
	}

	client := redis.NewUniversalClient(&redis.UniversalOptions{
		ContextTimeoutEnabled: cfg.ContextTimeoutEnabled,
		Addrs:                 cfg.Addrs,
		Password:              cfg.Password,
		DB:                    cfg.DB,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis 连接失败: %w", err)
	}

	logger.Scene("init").Info("redis 初始化成功")
	return client, nil
}

func (p *redisProvider) Init(cfg Config) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.inited {
		return nil
	}

	client, err := p.initRedis(cfg)
	if err != nil {
		return fmt.Errorf("redis 初始化失败: %w", err)
	}

	p.rdb = client
	p.inited = true
	return nil
}

func (p *redisProvider) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.rdb == nil {
		return nil
	}

	if err := p.rdb.Close(); err != nil {
		return err
	}

	p.rdb = nil
	p.inited = false
	return nil
}

func (p *redisProvider) Client() (redis.UniversalClient, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.rdb == nil {
		return nil, fmt.Errorf("redis 未初始化，请先调用 cache.Init()")
	}
	return p.rdb, nil
}

func (p *redisProvider) IsInited() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.inited && p.rdb != nil
}

func NewRedisProvider() Provider {
	return &redisProvider{}
}
