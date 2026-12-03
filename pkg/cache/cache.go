package cache

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	cacheprovider "go_wp/pkg/cache/provider"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"golang.org/x/sync/singleflight"
)

const (
	defaultCacheProvider = "redis"
	rememberLoadTimeout  = 30 * time.Second
)

func buildProvider(v *viper.Viper) (cacheprovider.Provider, error) {
	providerName := defaultCacheProvider
	if v != nil {
		providerName = strings.TrimSpace(strings.ToLower(v.GetString("redis.provider")))
		if providerName == "" {
			providerName = defaultCacheProvider
		}
	}

	switch providerName {
	case defaultCacheProvider:
		return cacheprovider.NewRedisProvider(), nil
	default:
		return nil, fmt.Errorf("不支持的缓存 provider: %s", providerName)
	}
}

var (
	providerMu      sync.RWMutex
	defaultProvider cacheprovider.Provider = cacheprovider.NewRedisProvider()
	memOverride     *memoryStore
	loadGroup       singleflight.Group
)

func currentMemoryStore() *memoryStore {
	providerMu.RLock()
	m := memOverride
	providerMu.RUnlock()
	return m
}

func currentProvider() cacheprovider.Provider {
	providerMu.RLock()
	p := defaultProvider
	providerMu.RUnlock()
	return p
}

func Init(v *viper.Viper) error {
	provider, err := buildProvider(v)
	if err != nil {
		return err
	}
	if err := provider.Init(v); err != nil {
		return err
	}
	providerMu.Lock()
	defaultProvider = provider
	memOverride = nil
	providerMu.Unlock()
	return nil
}

func GetRedis() (redis.UniversalClient, error) {
	return currentProvider().Client()
}

func SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("序列化缓存 JSON 失败: %w", err)
	}
	return setRawBytes(ctx, key, payload, ttl)
}

func setRawBytes(ctx context.Context, key string, payload []byte, ttl time.Duration) error {
	if mem := currentMemoryStore(); mem != nil {
		mem.set(key, payload, ttl)
		return nil
	}
	client, err := GetRedis()
	if err != nil {
		return err
	}
	if err := client.Set(ctx, key, payload, ttl).Err(); err != nil {
		return fmt.Errorf("写入缓存失败: %w", err)
	}
	return nil
}

func SetJSONKeepTTLIfExists(ctx context.Context, key string, value any) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("序列化缓存 JSON 失败: %w", err)
	}
	if mem := currentMemoryStore(); mem != nil {
		return mem.setKeepTTLIfExists(key, payload), nil
	}

	client, err := GetRedis()
	if err != nil {
		return false, err
	}

	// XX 表示只在键存在时覆盖，KeepTTL 保留原有过期时间；键不存在时 go-redis 返回 redis.Nil。
	args := redis.SetArgs{KeepTTL: true, Mode: "XX"}
	if err := client.SetArgs(ctx, key, payload, args).Err(); err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("刷新缓存失败: %w", err)
	}
	return true, nil
}

func TTL(ctx context.Context, key string) (time.Duration, error) {
	if mem := currentMemoryStore(); mem != nil {
		return mem.ttl(key), nil
	}
	client, err := GetRedis()
	if err != nil {
		return 0, err
	}
	return client.TTL(ctx, key).Result()
}

func Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if mem := currentMemoryStore(); mem != nil {
		mem.del(keys...)
		return nil
	}
	client, err := GetRedis()
	if err != nil {
		return err
	}
	if err := client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("删除缓存失败: %w", err)
	}
	return nil
}

func getRawBytes(ctx context.Context, key string) ([]byte, error) {
	if mem := currentMemoryStore(); mem != nil {
		return mem.get(key)
	}
	client, err := GetRedis()
	if err != nil {
		return nil, err
	}
	return client.Get(ctx, key).Bytes()
}

// MGetBytes 在单次往返内批量读取多个键的原始字节；未命中或已过期的槽位为 nil。
func MGetBytes(ctx context.Context, keys ...string) ([][]byte, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	if mem := currentMemoryStore(); mem != nil {
		return mem.mget(keys...), nil
	}
	client, err := GetRedis()
	if err != nil {
		return nil, err
	}
	vals, err := client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make([][]byte, len(vals))
	for i, v := range vals {
		switch s := v.(type) {
		case string:
			out[i] = []byte(s)
		case []byte:
			out[i] = s
		}
	}
	return out, nil
}

func GetJSON[T any](ctx context.Context, key string) (T, error) {
	var zero T

	payload, err := getRawBytes(ctx, key)
	if err != nil {
		return zero, err
	}

	var result T
	if err := json.Unmarshal(payload, &result); err != nil {
		return zero, fmt.Errorf("反序列化缓存 JSON 失败: %w", err)
	}
	return result, nil
}

// RememberJSON 先查缓存；未命中时合并同键并发回源。
//
// 两项并发防呆（对标 laravel/go）：
//  1. 取消隔离：回源计算在脱离单个调用方取消信号的上下文里执行（带上限超时），
//     首个调用方断连只让它自己退出，不连坐拖死同键等待的其他正常请求；
//  2. 独立解码：singleflight 只传递序列化后的 []byte，每个并发调用方各自反序列化出
//     独立副本，避免调用方就地修改返回 slice/map/pointer 造成数据竞争。
func RememberJSON[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	jitter time.Duration,
	loader func(context.Context) (T, error),
) (T, error) {
	var zero T

	result, err := GetJSON[T](ctx, key)
	if err == nil {
		return result, nil
	}
	if !errors.Is(err, redis.Nil) {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}

	ch := loadGroup.DoChan(key, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rememberLoadTimeout)
		defer cancel()

		loaded, lerr := loader(loadCtx)
		if lerr != nil {
			return nil, lerr
		}
		payload, merr := json.Marshal(loaded)
		if merr != nil {
			return nil, fmt.Errorf("序列化缓存 JSON 失败: %w", merr)
		}
		cacheTTL := addTTLJitter(ttl, jitter)
		if serr := setRawBytes(loadCtx, key, payload, cacheTTL); serr != nil {
			return nil, serr
		}
		return payload, nil
	})

	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return zero, res.Err
		}
		payload, ok := res.Val.([]byte)
		if !ok {
			return zero, fmt.Errorf("缓存加载结果类型断言失败")
		}
		var out T
		if err := json.Unmarshal(payload, &out); err != nil {
			return zero, fmt.Errorf("反序列化缓存 JSON 失败: %w", err)
		}
		return out, nil
	}
}

func IsInited() bool {
	if currentMemoryStore() != nil {
		return true
	}
	return currentProvider().IsInited()
}

func Ready() error {
	if !IsInited() {
		return fmt.Errorf("缓存组件未初始化")
	}
	return nil
}

func Close() error {
	providerMu.Lock()
	memOverride = nil
	p := defaultProvider
	providerMu.Unlock()
	return p.Close()
}

func addTTLJitter(ttl time.Duration, jitter time.Duration) time.Duration {
	if ttl <= 0 || jitter <= 0 {
		return ttl
	}
	extra := time.Duration(rand.Int64N(int64(jitter)))
	return ttl + extra
}
