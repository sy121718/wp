package feature

import (
	"testing"

	"github.com/spf13/viper"

	"go_wp/pkg/queue"
)

// enableFeatureQueue 在测试进程里显式启用队列：营销活动展开与投递只能走异步队列，
// 未启用时业务正确行为是拒绝（而不是同步兜底）。Redis 自动指向本地共享实例，
// 测试收尾恢复为未初始化状态，不影响同包其它走同步兜底的用例。
func enableFeatureQueue(t *testing.T) {
	t.Helper()
	if queue.IsInited() {
		t.Cleanup(func() { _ = queue.Shutdown() })
		return
	}
	cfg := viper.New()
	cfg.Set("queue.provider", "asynq")
	cfg.Set("queue.concurrency", 1)
	cfg.Set("queue.redis.host", "127.0.0.1")
	cfg.Set("queue.redis.port", 6379)
	cfg.Set("queue.redis.db", 0)
	if err := queue.Init(cfg); err != nil {
		t.Skipf("本地 Redis 不可用，跳过需要队列的用例：%v", err)
	}
	t.Cleanup(func() { _ = queue.Shutdown() })
}

// pendingMailLogs 在队列开启时读取尚未投递的日志条数：活动展开只入队不发送。
func pendingMailLogs(t *testing.T, f *fixture) int64 {
	t.Helper()
	_, total, err := f.m.ListLogs(t.Context(), "", "pending", 0, 1)
	if err != nil {
		t.Fatalf("读取待投递日志失败: %v", err)
	}
	return total
}
