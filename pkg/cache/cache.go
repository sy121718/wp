package cache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"

	cacheprovider "go_wp/pkg/cache/provider"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

// Config 是缓存/Redis 组件的强类型配置。
type Config = cacheprovider.Config

const (
	defaultCacheProvider = "redis"
	rememberLoadTimeout  = 30 * time.Second
)

// ErrNotFound 表示回源确认目标不存在；配合负缓存原语使用时会被短时缓存以防穿透。
var ErrNotFound = errors.New("cache: not found")

// missingSentinel 是负缓存的固定哨兵字节：合法 JSON 不以 \x00 开头，永不冲突。
var missingSentinel = []byte("\x00gowp:miss")

func buildProvider(cfg Config) (cacheprovider.Provider, error) {
	providerName := strings.TrimSpace(strings.ToLower(cfg.Provider))
	if providerName == "" {
		providerName = defaultCacheProvider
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
	staleRefreshGrp singleflight.Group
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

func Init(cfg Config) error {
	provider, err := buildProvider(cfg)
	if err != nil {
		return err
	}
	if err := provider.Init(cfg); err != nil {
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
	// 集群跨槽不能执行多键 DEL。按节点并行提交，部分成功时调用方可重试。
	if _, cluster := client.(*redis.ClusterClient); cluster && len(keys) > 1 {
		_, err = client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
			for _, key := range keys {
				pipe.Del(ctx, key)
			}
			return nil
		})
	} else {
		err = client.Del(ctx, keys...).Err()
	}
	if err != nil {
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

// MGetBytes 按传入顺序批量读取原始字节，未命中或已过期的位置为 nil。
// 单机使用 MGET，集群按节点并行提交 GET，不保证跨节点原子快照。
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
	if _, cluster := client.(*redis.ClusterClient); cluster && len(keys) > 1 {
		pipe := client.Pipeline()
		cmds := make([]*redis.StringCmd, len(keys))
		for i, key := range keys {
			cmds[i] = pipe.Get(ctx, key)
		}
		if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
			return nil, err
		}
		// Exec 只返回首个错误，缺失键不能掩盖后续节点的读取错误。
		out := make([][]byte, len(keys))
		for i, cmd := range cmds {
			value, err := cmd.Bytes()
			if errors.Is(err, redis.Nil) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out[i] = value
		}
		return out, nil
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

// RememberJSONWithMissing 在 RememberJSON 之上加一层共享负缓存：
// 回源返回 ErrNotFound 时写入短时哨兵，后续请求不打 DB 直接得到 (zero, false, nil)。
//
// 返回值的第二个参数表示「值是否存在」：false 表示确认不存在（可能来自负缓存）。
func RememberJSONWithMissing[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	missingTTL time.Duration,
	jitter time.Duration,
	loader func(context.Context) (T, error),
) (T, bool, error) {
	var zero T

	payload, err := getRawBytes(ctx, key)
	switch {
	case err == nil:
		if bytes.Equal(payload, missingSentinel) {
			return zero, false, nil
		}
		var out T
		if jerr := json.Unmarshal(payload, &out); jerr != nil {
			return zero, false, fmt.Errorf("反序列化缓存 JSON 失败: %w", jerr)
		}
		return out, true, nil
	case !errors.Is(err, redis.Nil):
		return zero, false, err
	}

	if cerr := ctx.Err(); cerr != nil {
		return zero, false, cerr
	}

	ch := loadGroup.DoChan(key, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rememberLoadTimeout)
		defer cancel()

		loaded, lerr := loader(loadCtx)
		if lerr != nil {
			if errors.Is(lerr, ErrNotFound) {
				if serr := setRawBytes(loadCtx, key, missingSentinel, addTTLJitter(missingTTL, jitter)); serr != nil {
					return nil, serr
				}
				return missingSentinel, nil
			}
			return nil, lerr
		}
		payload, merr := json.Marshal(loaded)
		if merr != nil {
			return nil, fmt.Errorf("序列化缓存 JSON 失败: %w", merr)
		}
		if serr := setRawBytes(loadCtx, key, payload, addTTLJitter(ttl, jitter)); serr != nil {
			return nil, serr
		}
		return payload, nil
	})

	select {
	case <-ctx.Done():
		return zero, false, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return zero, false, res.Err
		}
		raw, ok := res.Val.([]byte)
		if !ok {
			return zero, false, fmt.Errorf("缓存加载结果类型断言失败")
		}
		if bytes.Equal(raw, missingSentinel) {
			return zero, false, nil
		}
		var out T
		if jerr := json.Unmarshal(raw, &out); jerr != nil {
			return zero, false, fmt.Errorf("反序列化缓存 JSON 失败: %w", jerr)
		}
		return out, true, nil
	}
}

// staleEnvelope 是 Redis 版 SWR 的轻量信封：Data 只在过了新鲜期但仍在宽限期时被读。
type staleEnvelope struct {
	FreshUntil int64           `json:"f"`
	Data       json.RawMessage `json:"d"`
}

// RememberStaleJSON 是 Redis 共享缓存上的 stale-while-revalidate 原语：
// 物理过期时间设为 ttl+stale，新鲜期过后的请求立返旧值并在后台静默刷新。
func RememberStaleJSON[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
	keepOnError bool,
	loader func(context.Context) (T, error),
) (T, error) {
	var zero T

	env, err := readStaleEnvelope(ctx, key)
	switch {
	case err == nil:
		if clock.Now(ctx).UnixNano() < env.FreshUntil {
			return decodeEnvelopeData[T](env)
		}
		// 处于 stale 宽限期：先返回旧值，再按去重的后台单飞静默刷新。
		out, derr := decodeEnvelopeData[T](env)
		if derr != nil {
			return zero, derr
		}
		refreshStaleAsync(ctx, key, ttl, stale, jitter, keepOnError, loader)
		return out, nil
	case !errors.Is(err, redis.Nil):
		return zero, err
	}

	if cerr := ctx.Err(); cerr != nil {
		return zero, cerr
	}

	ch := loadGroup.DoChan(key, func() (any, error) {
		return loadStaleEnvelope(ctx, key, ttl, stale, jitter, loader)
	})

	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return zero, res.Err
		}
		env, ok := res.Val.(staleEnvelope)
		if !ok {
			return zero, fmt.Errorf("缓存加载结果类型断言失败")
		}
		return decodeEnvelopeData[T](env)
	}
}

// loadStaleEnvelope 回源并写入新信封，返回给等待方。
func loadStaleEnvelope[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
	loader func(context.Context) (T, error),
) (staleEnvelope, error) {
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rememberLoadTimeout)
	defer cancel()

	loaded, err := loader(loadCtx)
	if err != nil {
		return staleEnvelope{}, err
	}
	env, err := buildStaleEnvelope(loadCtx, loaded, ttl, stale, jitter)
	if err != nil {
		return staleEnvelope{}, err
	}
	if serr := writeStaleEnvelope(loadCtx, key, env, ttl, stale, jitter); serr != nil {
		return staleEnvelope{}, serr
	}
	return env, nil
}

func buildStaleEnvelope[T any](
	ctx context.Context,
	loaded T,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
) (staleEnvelope, error) {
	raw, err := json.Marshal(loaded)
	if err != nil {
		return staleEnvelope{}, fmt.Errorf("序列化缓存 JSON 失败: %w", err)
	}
	return staleEnvelope{
		FreshUntil: clock.Now(ctx).Add(addTTLJitter(ttl, jitter)).UnixNano(),
		Data:       raw,
	}, nil
}

func writeStaleEnvelope(
	ctx context.Context,
	key string,
	env staleEnvelope,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("序列化缓存信封失败: %w", err)
	}
	return setRawBytes(ctx, key, payload, addTTLJitter(ttl+stale, jitter))
}

func readStaleEnvelope(ctx context.Context, key string) (staleEnvelope, error) {
	payload, err := getRawBytes(ctx, key)
	if err != nil {
		return staleEnvelope{}, err
	}
	var env staleEnvelope
	if jerr := json.Unmarshal(payload, &env); jerr != nil {
		return staleEnvelope{}, fmt.Errorf("反序列化缓存信封失败: %w", jerr)
	}
	return env, nil
}

func decodeEnvelopeData[T any](env staleEnvelope) (T, error) {
	var out T
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return out, fmt.Errorf("反序列化缓存 JSON 失败: %w", err)
	}
	return out, nil
}

// refreshStaleAsync 后台刷新陈旧信封；按 key 去重，失败策略由 keepOnError 决定。
func refreshStaleAsync[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
	keepOnError bool,
	loader func(context.Context) (T, error),
) {
	wrapped := func() (any, error) {
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rememberLoadTimeout)
		defer cancel()

		loaded, err := loader(refreshCtx)
		if err != nil {
			if keepOnError {
				extendStaleFreshUntil(refreshCtx, key, ttl, stale, jitter)
			} else if derr := Delete(refreshCtx, key); derr != nil {
				return nil, derr
			}
			return nil, err
		}
		env, err := buildStaleEnvelope(refreshCtx, loaded, ttl, stale, jitter)
		if err != nil {
			return nil, err
		}
		if serr := writeStaleEnvelope(refreshCtx, key, env, ttl, stale, jitter); serr != nil {
			return nil, serr
		}
		return env, nil
	}

	go func() {
		// 结果无人接收：后台刷新的成败只体现在缓存内容与下次读取上。
		// DoChan 让并发请求先拿到 channel 立即返回，由 singleflight 内部合并成一次执行。
		<-staleRefreshGrp.DoChan(key, wrapped)
	}()
}

// extendStaleFreshUntil 在 keepOnError 时把 FreshUntil 续一小段，避免每个请求都触发后台刷新。
func extendStaleFreshUntil(
	ctx context.Context,
	key string,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
) {
	env, err := readStaleEnvelope(ctx, key)
	if err != nil {
		return
	}
	window := ttl
	if window <= 0 {
		window = stale
	}
	if window <= 0 {
		window = time.Second
	}
	env.FreshUntil = clock.Now(ctx).Add(window).UnixNano()
	if serr := writeStaleEnvelope(ctx, key, env, ttl, stale, jitter); serr != nil {
		return
	}
}
