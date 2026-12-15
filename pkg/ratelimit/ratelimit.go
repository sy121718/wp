// Package ratelimit 提供按任意业务/请求键分片的令牌桶限流器。
//
// 本包只依赖标准库与 golang.org/x/time/rate：service 层需要限流时直接使用，
// 不必牵连 HTTP 中间件栈（pkg/web、pkg/view）。HTTP 适配留在 pkg/middleware。
package ratelimit

import (
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	// BucketTTL 是空闲桶的默认存活时长，调用方不指定 ttl 时使用。
	BucketTTL = 10 * time.Minute

	// shardCount 是分片数量，必须是 2 的幂（哈希取模用掩码）。
	shardCount = 32

	// sweepMin 是两轮清扫之间的最小间隔。
	sweepMin = time.Minute

	// sweepBatch 是单次 Allow 在分片锁内最多检查的桶数，构成持锁工作量的硬上界。
	sweepBatch = 64

	// maxBucketsPerShard 是单分片桶集合的硬上限（32 分片合计 ≤ 32768 个键），
	// 防止随机路径/伪造键把内存无限撑大；满时先驱逐过期桶，仍满则淘汰最旧桶。
	maxBucketsPerShard = 1024
)

// KeyLimiter 是基于 golang.org/x/time/rate 的分片令牌桶限流器。
// 分片锁降低多核并发竞争，惰性按分片清扫过期桶（零后台常驻 goroutine 泄漏）。
type KeyLimiter struct {
	ratePerSec rate.Limit
	burst      int
	ttl        time.Duration
	shards     [shardCount]rateShard
}

type rateShard struct {
	mu sync.Mutex

	buckets map[string]*rateBucket

	// order 是桶的插入序，为清扫提供稳定游标；map 中的每个键在 order 里恰好出现一次。
	order []string
	// cursor 是下一次清扫的续扫位置（order 下标）。
	cursor int
	// swept 是本轮已扫条数；非 0 表示这一轮还没扫完，后续 Allow 接着推进。
	swept     int
	lastSweep time.Time
}

type rateBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewKeyLimiter 构造按任意业务/请求键限流的分片令牌桶；参数非法返回 nil（放行）。
func NewKeyLimiter(limit int, window, ttl time.Duration) *KeyLimiter {
	if limit <= 0 || window <= 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = BucketTTL
	}
	return &KeyLimiter{
		ratePerSec: rate.Limit(float64(limit) / window.Seconds()),
		burst:      limit,
		ttl:        ttl,
	}
}

// Allow 判断 key 本次是否放行，并返回当前桶内剩余整令牌数。
func (kl *KeyLimiter) Allow(key string) (allowed bool, remaining int) {
	if kl == nil || key == "" {
		return true, 0
	}
	now := time.Now()
	s := &kl.shards[shardIndex(key)]

	s.mu.Lock()
	if s.buckets == nil {
		s.buckets = make(map[string]*rateBucket, 16)
		s.lastSweep = now
	} else if s.swept > 0 || now.Sub(s.lastSweep) >= sweepMin {
		// swept > 0 说明上一轮还没扫完，本次接着推进（每次仍然只扫一批）。
		kl.sweep(s, now)
	}

	b := s.buckets[key]
	if b == nil {
		// 分片达到硬上限时先做一轮至多 sweepBatch 个桶的过期清理，仍满再淘汰最旧桶；
		// 正在续扫（swept>0）时不额外驱逐，保证单次 Allow 的删除工作量有界。
		if len(s.buckets) >= maxBucketsPerShard && s.swept == 0 {
			kl.evictExpiredLocked(s, now, sweepBatch)
			for len(s.buckets) >= maxBucketsPerShard && len(s.order) > 0 {
				kl.evictOldestLocked(s)
			}
		}
		b = &rateBucket{limiter: rate.NewLimiter(kl.ratePerSec, kl.burst)}
		s.buckets[key] = b
		s.order = append(s.order, key)
	}
	b.lastSeen = now
	ok := b.limiter.AllowN(now, 1)
	rem := 0
	if ok {
		rem = int(math.Floor(b.limiter.TokensAt(now)))
		if rem < 0 {
			rem = 0
		}
	}
	s.mu.Unlock()
	return ok, rem
}

// sweep 在分片锁内把清扫游标推进至多 sweepBatch 个桶，进度留在分片上供下次续扫。
//
// 这里选「按插入序切片记录已扫到的位置」，而不是「先取一批 key 快照再删」：Go map
// 的 range 顺序不稳定，快照批次无法定义「一轮扫完」，同一批 key 会被反复重采、靠后
// 的 key 可能长期不被检查；按 order 推进下标则每个桶在一轮里恰好被检查一次，一轮
// 扫完（游标回到起点）才重新计时，单次持锁工作量恒有上界。
func (kl *KeyLimiter) sweep(s *rateShard, now time.Time) {
	cutoff := now.Add(-kl.ttl)
	batch := 0
	for batch < sweepBatch && s.cursor < len(s.order) {
		batch++
		k := s.order[s.cursor]
		b := s.buckets[k]
		if b != nil && !b.lastSeen.Before(cutoff) {
			s.cursor++
			continue
		}
		// 过期（或已不在 map 中的残留条目）：删除，并把末尾元素换到当前位置。
		// cursor 因此不推进——换过来的元素在本轮里接着判定，同样只计入 batch。
		delete(s.buckets, k)
		last := len(s.order) - 1
		s.order[s.cursor] = s.order[last]
		s.order[last] = ""
		s.order = s.order[:last]
	}
	s.swept += batch
	if s.cursor >= len(s.order) {
		// 一轮扫完：游标复位、本轮计数归零，重新开始计时。
		s.cursor = 0
		s.swept = 0
		s.lastSweep = now
	}
}

// evictExpiredLocked 在分片满时清理过期桶，最多删除 budget 个，保证单次 Allow 有界。
func (kl *KeyLimiter) evictExpiredLocked(s *rateShard, now time.Time, budget int) {
	cutoff := now.Add(-kl.ttl)
	removed := 0
	for i := len(s.order) - 1; i >= 0 && removed < budget; i-- {
		k := s.order[i]
		b := s.buckets[k]
		if b != nil && !b.lastSeen.Before(cutoff) {
			continue
		}
		delete(s.buckets, k)
		last := len(s.order) - 1
		s.order[i] = s.order[last]
		s.order[last] = ""
		s.order = s.order[:last]
		if s.cursor >= len(s.order) {
			s.cursor = 0
		}
		removed++
	}
}

// evictOldestLocked 淘汰游标位置的一个桶，把桶集合压回硬上限内。
func (kl *KeyLimiter) evictOldestLocked(s *rateShard) {
	idx := s.cursor
	if idx < 0 || idx >= len(s.order) {
		idx = 0
	}
	k := s.order[idx]
	delete(s.buckets, k)
	last := len(s.order) - 1
	s.order[idx] = s.order[last]
	s.order[last] = ""
	s.order = s.order[:last]
	if s.cursor >= len(s.order) {
		s.cursor = 0
	}
}

func shardIndex(key string) uint32 {
	// FNV-1a 32-bit 零分配哈希
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return h & (shardCount - 1)
}
