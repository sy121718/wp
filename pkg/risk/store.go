package risk

import (
	"context"
	"crypto/sha256"
	"time"
)

// Bucket 只传递不可逆短期标识，禁止加入账号、地址、原始指纹等明文。
// Scope 隔离动作、工程与站点，Actor 是实际计数主体；注册时它可能不同于 Account。
type Bucket struct {
	Day, Lifetime                                 int64    // UTC 自然日及当前桶剩余秒数
	Daily                                         []string // 当天起按天倒序的画像摘要
	Receipts                                      string
	Windows                                       [5]string
	Reputation                                    [2]string
	Correlation                                   bool
	Scope, Source, Network, Actor, Account, Token string
}

type DayCounts struct{ Good, Bad int }

type Counts struct {
	Daily                               []DayCounts
	Previous                            [4]int
	Good, Bad, FailedActors             int
	Attempts, Failures, Actors          int
	ActorAttempts, ActorFailures        int
	Profiles, AccountFailures, Networks int
}

// Store 以一次原子操作递增并返回快照。确认失败或启用信誉后的登录成功回填一次。
type Store interface {
	Attempt(context.Context, Bucket) (Counts, error)
	Finish(ctx context.Context, b Bucket, success bool) error
}

func NewSharedDetector(key []byte, store Store) *Detector {
	if len(key) < 32 || store == nil {
		panic("risk: 共享检测器需要至少 32 字节密钥和有效存储")
	}
	return &Detector{key: sha256.Sum256(key), store: store}
}

func (d *Detector) StoreFailures() uint64 { return d.failures.Load() }

func (d *Detector) sharedCounts(ctx context.Context, b Bucket, local Counts) (Counts, bool) {
	if d.store == nil {
		return local, false
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	counts, err := d.store.Attempt(ctx, b)
	if err != nil {
		d.failures.Add(1)
		return local, false
	}
	return counts, true
}

func (d *Detector) recordOutcome(b Bucket, success bool) {
	// 状态已写出，客户端断开不应令已完成的结果消失。另给短预算且不持有请求。
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := d.store.Finish(ctx, b, success); err != nil {
		d.failures.Add(1)
	}
}
