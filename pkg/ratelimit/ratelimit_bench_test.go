package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

const benchShardKeys = 100_000

// benchKeyForShard 返回一个落在指定分片的键；清扫只作用于 key 所属分片，
// 所以基准必须用同分片的键才能命中预先铺好的 10 万桶。
func benchKeyForShard(shard uint32) string {
	for i := 0; ; i++ {
		key := fmt.Sprintf("bench-trigger-%d", i)
		if shardIndex(key) == shard {
			return key
		}
	}
}

// benchSeedShard 往 0 号分片塞 n 个活跃桶，构造「IP 基数很大」的最坏分片。
// 生产里 10 万 key 分散到 32 个分片约 3125/分片，这里刻意压成单分片 10 万，
// 用来给出单次 Allow 的最坏持锁路径。
func benchSeedShard(n int) (*KeyLimiter, *rateShard, string) {
	kl := NewKeyLimiter(100, time.Second, time.Hour)
	s := &kl.shards[0]
	now := time.Now()
	s.buckets = make(map[string]*rateBucket, n)
	s.order = make([]string, 0, n)
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("192.0.%d.%d|/api/demo", i/256, i%256)
		s.buckets[key] = &rateBucket{
			limiter:  rate.NewLimiter(rate.Limit(100), 100),
			lastSeen: now,
		}
		s.order = append(s.order, key)
	}
	return kl, s, benchKeyForShard(0)
}

// BenchmarkAllowSteadyState 是热路径基线：分片已有桶、不触发清扫。
func BenchmarkAllowSteadyState(b *testing.B) {
	kl, _, key := benchSeedShard(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		kl.Allow(key)
	}
}

// BenchmarkAllowSweepShard100k 测量带清扫的 Allow：单分片 10 万桶，
// 每次调用在锁内推进一批（至多 sweepBatch=64 个桶）。
func BenchmarkAllowSweepShard100k(b *testing.B) {
	kl, s, key := benchSeedShard(benchShardKeys)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 单 goroutine 基准里直接让清扫间隔判定恒为真，保证每次都走清扫路径。
		s.lastSweep = s.lastSweep.Add(-2 * sweepMin)
		kl.Allow(key)
	}
}

// BenchmarkAllowSweep100kSpread 是生产形状：10 万个不同 key 经真实 Allow 铺进
// 32 个分片（约 3125/分片），再测带清扫的 Allow。
func BenchmarkAllowSweep100kSpread(b *testing.B) {
	kl := NewKeyLimiter(100, time.Second, time.Hour)
	key := benchKeyForShard(0)
	for i := 0; i < benchShardKeys; i++ {
		kl.Allow(fmt.Sprintf("192.0.%d.%d|/api/demo", i/256, i%256))
	}
	s := &kl.shards[0]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.lastSweep = s.lastSweep.Add(-2 * sweepMin)
		kl.Allow(key)
	}
}

// BenchmarkSweepFullShardReference 是改造前做法的参照实现：一次遍历整个分片。
// 只统计过期条数、不做删除（避免基准内部变形），用于量化「扫全分片 vs 扫 64 条」。
func BenchmarkSweepFullShardReference(b *testing.B) {
	_, s, _ := benchSeedShard(benchShardKeys)
	cutoff := time.Now().Add(-time.Hour)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		expired := 0
		for _, bucket := range s.buckets {
			if bucket.lastSeen.Before(cutoff) {
				expired++
			}
		}
		_ = expired
	}
}
