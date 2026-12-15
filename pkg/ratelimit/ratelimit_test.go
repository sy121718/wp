package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// 对应原 pkg/middleware TestRequestRateLimitBlocksOverLimit 的下限语义：
// 前 limit 次放行、之后拒绝，剩余令牌随之递减。
func TestAllowBlocksAfterBurst(t *testing.T) {
	kl := NewKeyLimiter(2, time.Minute, 0)
	if kl == nil {
		t.Fatal("合法参数不应返回 nil")
	}
	for i, wantRemaining := range []int{1, 0} {
		allowed, remaining := kl.Allow("192.0.2.1|/api/demo")
		if !allowed {
			t.Fatalf("第 %d 次请求应放行", i+1)
		}
		if remaining != wantRemaining {
			t.Fatalf("第 %d 次请求剩余令牌: got=%d want=%d", i+1, remaining, wantRemaining)
		}
	}
	allowed, remaining := kl.Allow("192.0.2.1|/api/demo")
	if allowed {
		t.Fatal("超出 burst 的请求应被限流")
	}
	if remaining != 0 {
		t.Fatalf("被限流时剩余令牌应为 0: got=%d", remaining)
	}
}

// 对应原 TestOperationRateLimitSharesOnlySameClientMethodAndInstance 的键隔离语义：
// 同一 key 共享配额，不同 key 互不影响。
func TestAllowSharesQuotaPerKeyOnly(t *testing.T) {
	kl := NewKeyLimiter(1, time.Hour, 0)
	if ok, _ := kl.Allow("ip|GET"); !ok {
		t.Fatal("同一 key 首次请求应放行")
	}
	if ok, _ := kl.Allow("ip|GET"); ok {
		t.Fatal("同一 key 第二次请求应被限流")
	}
	if ok, _ := kl.Allow("ip|POST"); !ok {
		t.Fatal("不同 key 不应共用配额")
	}
	if ok, _ := kl.Allow("other-ip|GET"); !ok {
		t.Fatal("不同客户端不应共用配额")
	}
}

// 对应原 TestRequestRateLimitInstancesAreIndependent：限流器实例之间互不影响。
func TestAllowInstancesAreIndependent(t *testing.T) {
	first := NewKeyLimiter(1, time.Minute, 0)
	second := NewKeyLimiter(1, time.Minute, 0)

	if ok, _ := first.Allow("key"); !ok {
		t.Fatal("实例 A 首次请求应放行")
	}
	if ok, _ := first.Allow("key"); ok {
		t.Fatal("实例 A 第二次请求应被限流")
	}
	if ok, _ := second.Allow("key"); !ok {
		t.Fatal("实例 B 不应受实例 A 计数影响")
	}
}

// 对应原 TestRequestRateLimitSkipsInvalidParams：参数非法返回 nil（放行）。
func TestNewKeyLimiterRejectsInvalidParams(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limit  int
		window time.Duration
	}{
		{"limit=0", 0, time.Minute},
		{"limit<0", -1, time.Minute},
		{"window=0", 1, 0},
		{"window<0", 1, -time.Second},
	} {
		if kl := NewKeyLimiter(tc.limit, tc.window, 0); kl != nil {
			t.Fatalf("%s 应返回 nil", tc.name)
		}
	}

	kl := NewKeyLimiter(1, time.Minute, 0)
	if kl.ttl != BucketTTL {
		t.Fatalf("ttl<=0 应回落到默认 TTL: got=%v want=%v", kl.ttl, BucketTTL)
	}
}

// nil 限流器与空 key 是「不参与限流」的显式约定，任何调用都必须放行。
func TestNilLimiterAndEmptyKeyAlwaysAllow(t *testing.T) {
	var nilLimiter *KeyLimiter
	if ok, rem := nilLimiter.Allow("any"); !ok || rem != 0 {
		t.Fatalf("nil 限流器应放行: ok=%v remaining=%d", ok, rem)
	}
	kl := NewKeyLimiter(1, time.Minute, 0)
	for i := 0; i < 3; i++ {
		if ok, _ := kl.Allow(""); !ok {
			t.Fatalf("空 key 第 %d 次应放行", i+1)
		}
	}
}

func TestShardIndexStableAndInRange(t *testing.T) {
	for _, key := range []string{"", "a", "192.0.2.1|/api/demo", "u:42", "ip:deadbeef"} {
		first := shardIndex(key)
		if first != shardIndex(key) {
			t.Fatalf("同一 key 的分片必须稳定: key=%q", key)
		}
		if first >= shardCount {
			t.Fatalf("分片下标越界: key=%q got=%d shardCount=%d", key, first, shardCount)
		}
	}
}

// seedShard 直接填充某个分片的桶与游标顺序（同包内测试才做得到），
// 用 lastSeen 区分子「空闲过期」与「活跃」两类。
func seedShard(s *rateShard, now time.Time, expired, live int, expiredAt time.Time) {
	s.buckets = make(map[string]*rateBucket, expired+live)
	s.order = make([]string, 0, expired+live)
	for i := 0; i < expired+live; i++ {
		key := fmt.Sprintf("seeded-%d", i)
		lastSeen := now
		if i < expired {
			lastSeen = expiredAt
		}
		s.buckets[key] = &rateBucket{
			limiter:  rate.NewLimiter(rate.Limit(1), 1),
			lastSeen: lastSeen,
		}
		s.order = append(s.order, key)
	}
}

// shardKey 返回一个落在指定分片的键，用于触发该分片的清扫。
func shardKey(shard uint32) string {
	for i := 0; ; i++ {
		key := fmt.Sprintf("trigger-%d", i)
		if shardIndex(key) == shard {
			return key
		}
	}
}

// 一轮清扫必须清掉且只清掉过期桶，活跃桶保持不动。
func TestSweepRemovesOnlyExpiredBuckets(t *testing.T) {
	kl := NewKeyLimiter(1, time.Minute, time.Minute)
	now := time.Now()
	s := &kl.shards[0]
	const expired, live = 96, 32
	seedShard(s, now, expired, live, now.Add(-time.Hour))
	s.lastSweep = now.Add(-2 * sweepMin)

	key := shardKey(0)
	deadline := len(s.order)/sweepBatch + 2
	for i := 0; i < deadline && (s.swept != 0 || i == 0); i++ {
		kl.Allow(key)
	}
	if s.swept != 0 {
		t.Fatalf("一轮清扫应在 %d 次 Allow 内完成: swept=%d", deadline, s.swept)
	}

	if len(s.order) != live+1 { // 剩余活跃桶 + 触发用的 key
		t.Fatalf("一轮扫完应只剩活跃桶: got=%d want=%d", len(s.order), live+1)
	}
	for i := 0; i < live; i++ {
		if _, ok := s.buckets[fmt.Sprintf("seeded-%d", expired+i)]; !ok {
			t.Fatalf("活跃桶不应被清扫: seeded-%d", expired+i)
		}
	}
	for i := 0; i < expired; i++ {
		if _, ok := s.buckets[fmt.Sprintf("seeded-%d", i)]; ok {
			t.Fatalf("过期桶应被清扫: seeded-%d", i)
		}
	}
}

// 单次 Allow 在分片锁内的清扫条数上限必须等于 sweepBatch（=64），
// 即使分片里有大量过期桶也只能删除一批。
func TestSweepBatchIsBounded(t *testing.T) {
	kl := NewKeyLimiter(1, time.Minute, time.Minute)
	now := time.Now()
	s := &kl.shards[0]
	const expired = 5000
	seedShard(s, now, expired, 0, now.Add(-time.Hour))
	s.lastSweep = now.Add(-2 * sweepMin)

	key := shardKey(0)
	kl.Allow(key)

	if removed := (expired + 1) - len(s.buckets); removed > sweepBatch {
		t.Fatalf("单次 Allow 清扫条数应 <= %d: got=%d", sweepBatch, removed)
	}
	if removed := (expired + 1) - len(s.buckets); removed == 0 {
		t.Fatal("到期后单次 Allow 至少应清扫一批")
	}
	if s.swept == 0 {
		t.Fatal("一轮未扫完时游标应保留进度")
	}
}

// 游标续扫：分片内过期桶会在若干次 Allow 后被全部回收，且每次只推进一批。
func TestSweepCursorDrainsShard(t *testing.T) {
	kl := NewKeyLimiter(1, time.Minute, time.Minute)
	now := time.Now()
	s := &kl.shards[0]
	const expired = 5000
	seedShard(s, now, expired, 0, now.Add(-time.Hour))
	s.lastSweep = now.Add(-2 * sweepMin)

	key := shardKey(0)
	calls := 0
	for s.swept != 0 || calls == 0 {
		before := len(s.buckets)
		kl.Allow(key)
		if removed := before - len(s.buckets); removed > sweepBatch {
			t.Fatalf("第 %d 次 Allow 清扫条数应 <= %d: got=%d", calls+1, sweepBatch, removed)
		}
		calls++
		if calls > expired {
			t.Fatalf("游标未能收敛，剩余 %d 个桶", len(s.buckets))
		}
	}
	if len(s.buckets) != 1 {
		t.Fatalf("续扫结束后只应剩触发键的桶: got=%d", len(s.buckets))
	}
	if want := (expired + sweepBatch - 1) / sweepBatch; calls != want {
		t.Fatalf("清理 %d 个桶的批量轮次: got=%d want=%d", expired, calls, want)
	}
}

// 分片桶集合必须有硬上限：大量随机键不能把内存无限撑大。
func TestBucketCountIsBoundedPerShard(t *testing.T) {
	kl := NewKeyLimiter(10, time.Minute, time.Minute)
	for i := 0; i < 100000; i++ {
		kl.Allow(fmt.Sprintf("random-key-%d", i))
	}
	total := 0
	for i := range kl.shards {
		n := len(kl.shards[i].buckets)
		if n > maxBucketsPerShard {
			t.Fatalf("分片 %d 桶数超过硬上限: %d > %d", i, n, maxBucketsPerShard)
		}
		total += n
	}
	if total > shardCount*maxBucketsPerShard {
		t.Fatalf("总桶数超过硬上限: %d", total)
	}
}
