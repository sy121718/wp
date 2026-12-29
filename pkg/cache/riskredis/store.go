// Package riskredis 以短期同槽 Redis 数据实现跨实例行为计数。
package riskredis

import (
	"context"
	_ "embed"
	"errors"

	"github.com/redis/go-redis/v9"
	"go_wp/pkg/risk"
)

//go:embed counters.lua
var script string

var counters = redis.NewScript(script)

type Store struct {
	client redis.UniversalClient
	slots  chan struct{}
}

func New(client redis.UniversalClient) *Store {
	return &Store{client: client, slots: make(chan struct{}, 64)}
}

func keys(b risk.Bucket) []string {
	prefix := "gowp:risk:v1:{" + b.Scope + "}:"
	out := []string{prefix + "s:" + b.Source, prefix + "n:" + b.Network, prefix + "a:" + b.Account, prefix + "events" + b.Receipts}
	if b.Windows[0] != "" {
		for _, k := range b.Windows {
			out = append(out, prefix+"w:"+k)
		}
	}
	if b.Reputation[0] != "" {
		for _, k := range b.Reputation {
			out = append(out, prefix+"r:"+k)
		}
	}
	return out
}

type result struct {
	values []int64
	err    error
}

// 即使共享客户端的连接池等待或网络超时更长，也只等待风控预算。
// 在途请求达到上限直接走本地策略，不无限创建等待协程。
func (s *Store) run(ctx context.Context, op string, b risk.Bucket) ([]int64, error) {
	if s.client == nil {
		return nil, errors.New("riskredis: Redis 未初始化")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.slots <- struct{}{}:
	default:
		return nil, errors.New("riskredis: 在途计数达到上限")
	}
	done := make(chan result, 1)
	go func() {
		defer func() { <-s.slots }()
		values, err := counters.Run(ctx, s.client, keys(b), op, b.Token, b.Source, b.Actor, b.Network, b.Account, b.Windows[0] != "", b.Reputation[0] != "", b.Correlation).Int64Slice()
		done <- result{values, err}
	}()
	select {
	case r := <-done:
		return r.values, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Store) Attempt(ctx context.Context, b risk.Bucket) (risk.Counts, error) {
	v, err := s.run(ctx, "attempt", b)
	if err != nil {
		return risk.Counts{}, err
	}
	if len(v) != 15 {
		return risk.Counts{}, errors.New("riskredis: 非法计数响应")
	}
	return risk.Counts{Attempts: int(v[0]), Failures: int(v[1]), Actors: int(v[2]), ActorAttempts: int(v[3]), ActorFailures: int(v[4]), Profiles: int(v[5]), AccountFailures: int(v[6]), Networks: int(v[7]),
		Previous: [4]int{int(v[8]), int(v[9]), int(v[10]), int(v[11])},
		Good:     int(v[12]), Bad: int(v[13]), FailedActors: int(v[14])}, nil
}

func (s *Store) Finish(ctx context.Context, b risk.Bucket, success bool) error {
	op := "failure"
	if success {
		op = "success"
	}
	_, err := s.run(ctx, op, b)
	return err
}
