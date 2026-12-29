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
	return []string{prefix + "s:" + b.Source, prefix + "n:" + b.Network, prefix + "a:" + b.Account, prefix + "events"}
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
		values, err := counters.Run(ctx, s.client, keys(b), op, b.Token, b.Source, b.Actor, b.Network, b.Account).Int64Slice()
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
	if len(v) != 8 {
		return risk.Counts{}, errors.New("riskredis: 非法计数响应")
	}
	return risk.Counts{Attempts: int(v[0]), Failures: int(v[1]), Actors: int(v[2]), ActorAttempts: int(v[3]), ActorFailures: int(v[4]), Profiles: int(v[5]), AccountFailures: int(v[6]), Networks: int(v[7])}, nil
}

func (s *Store) Failure(ctx context.Context, b risk.Bucket) error {
	_, err := s.run(ctx, "failure", b)
	return err
}
