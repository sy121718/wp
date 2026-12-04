package runstat

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"go_wp/pkg/cache"
	"go_wp/pkg/queue"
)

func TestSnapshotDegradesWhenUnwired(t *testing.T) {
	resp := New(Deps{}).Snapshot(context.Background())

	if len(resp.Sections) != 5 {
		t.Fatalf("应固定输出 5 个分组，实际 %d", len(resp.Sections))
	}
	for _, section := range resp.Sections[1:] {
		if section.Status != "not_enabled" {
			t.Fatalf("未接线的 %s 应降级为 not_enabled，实际 %q", section.Title, section.Status)
		}
		if len(section.Metrics) != 0 {
			t.Fatalf("未接线的 %s 不应有指标：%+v", section.Title, section.Metrics)
		}
	}
	if resp.Sections[0].Title != "Runtime" || resp.Sections[0].Status != "ok" {
		t.Fatalf("Runtime 分组必须始终可用：%+v", resp.Sections[0])
	}
}

func TestSnapshotReadsCacheAndTaskMetrics(t *testing.T) {
	resp := New(Deps{
		CacheStats: func() (cache.LocalStats, bool) {
			return cache.LocalStats{Len: 3, MissingLen: 1, Hits: 7, Misses: 2}, true
		},
		RunnerInFlight: func() int64 { return 2 },
	}).Snapshot(context.Background())

	byTitle := map[string]bool{}
	for _, section := range resp.Sections {
		byTitle[section.Title] = section.Status == "ok"
	}
	if !byTitle["Cache"] || !byTitle["Task Runner"] {
		t.Fatalf("已接线的分组应为 ok：%+v", byTitle)
	}
}

func TestSnapshotQueueDegradesWhenNotInitialized(t *testing.T) {
	if queue.IsInited() {
		t.Skip("当前进程已初始化队列，跳过未启用分支")
	}
	resp := New(Deps{
		QueueStats: func(context.Context) (queue.JobStats, error) {
			t.Fatal("队列未初始化时不应调用 Stats")
			return queue.JobStats{}, nil
		},
	}).Snapshot(context.Background())

	for _, section := range resp.Sections {
		if section.Title == "Queue" && section.Status != "not_enabled" {
			t.Fatalf("队列未初始化应降级：%+v", section)
		}
	}
}

func TestSnapshotDatabaseDegradesOnError(t *testing.T) {
	resp := New(Deps{
		DB: func() (*gorm.DB, error) { return nil, context.DeadlineExceeded },
	}).Snapshot(context.Background())

	for _, section := range resp.Sections {
		if section.Title == "Database" && section.Status != "not_enabled" {
			t.Fatalf("DB 不可用应降级：%+v", section)
		}
	}
}
