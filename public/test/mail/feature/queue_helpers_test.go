package feature

import (
	"go_wp/pkg/pagination"
	"context"
	"testing"

	"github.com/redis/go-redis/v9"

	"go_wp/pkg/queue"
)

const featureQueueRedisDB = 14

func flushQueueTestRedisDB(t *testing.T, db int) {
	t.Helper()
	if db == 0 {
		t.Fatal("禁止在测试中清空 Redis DB 0")
	}
	cli := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379", DB: db})
	defer func() { _ = cli.Close() }()
	_ = cli.FlushDB(context.Background()).Err()
}

// enableFeatureQueue 在测试进程里显式启用队列：营销活动展开与投递只能走异步队列，
// 未启用时业务正确行为是拒绝（而不是同步兜底）。使用独立测试 DB 并在前后清理，
// 避免不同隔离 PG 测试库复用同一 opKey（mail:send:1:1:1）时发生 TaskID 冲突。
func enableFeatureQueue(t *testing.T) {
	t.Helper()
	flushQueueTestRedisDB(t, featureQueueRedisDB)
	if queue.IsInited() {
		t.Cleanup(func() {
			_ = queue.Shutdown()
			flushQueueTestRedisDB(t, featureQueueRedisDB)
		})
		return
	}
	if err := queue.Init(queue.Config{
		Provider:    "asynq",
		Concurrency: 1,
		Redis:       queue.RedisConfig{Host: "127.0.0.1", Port: 6379, DB: featureQueueRedisDB},
	}); err != nil {
		t.Skipf("本地 Redis 不可用，跳过需要队列的用例：%v", err)
	}
	t.Cleanup(func() {
		_ = queue.Shutdown()
		flushQueueTestRedisDB(t, featureQueueRedisDB)
	})
}

// pendingMailLogs 在队列开启时读取尚未投递的日志条数：活动展开只入队不发送。
func pendingMailLogs(t *testing.T, f *fixture) int64 {
	t.Helper()
	_, total, err := f.m.ListLogs(t.Context(), "", "pending", pagination.ByPage(1, 1))
	if err != nil {
		t.Fatalf("读取待投递日志失败: %v", err)
	}
	return total
}
