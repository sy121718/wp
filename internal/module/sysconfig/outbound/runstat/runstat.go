// Package runstat 采集只读运行期指标，服务后台诊断页。
//
// 它是 sysconfig 的 outbound 适配：把「进程与依赖当前长什么样」读成页面事实。
// 所有依赖都是可选函数，未接线的组件返回 not_enabled，而不是报错。
package runstat

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"time"

	"gorm.io/gorm"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	"go_wp/pkg/cache"
	"go_wp/pkg/queue"
)

// Deps 是可选指标来源；nil 表示该组件未接线。
type Deps struct {
	DB             func() (*gorm.DB, error)
	CacheStats     func() (cache.LocalStats, bool)
	QueueStats     func(ctx context.Context) (queue.JobStats, error)
	RunnerInFlight func() int64
}

// Reader 实现 sysconfig 的诊断读口。
type Reader struct {
	deps Deps
}

// New 构造诊断读数器。
func New(deps Deps) *Reader { return &Reader{deps: deps} }

// Snapshot 采集一次快照。任何一项失败都降级为 not_enabled，不影响其他项。
func (r *Reader) Snapshot(ctx context.Context) *sysconfigdto.DiagnosticsPageResp {
	resp := &sysconfigdto.DiagnosticsPageResp{}
	resp.Sections = append(resp.Sections, runtimeSection())
	resp.Sections = append(resp.Sections, r.databaseSection())
	resp.Sections = append(resp.Sections, r.cacheSection())
	resp.Sections = append(resp.Sections, r.queueSection(ctx))
	resp.Sections = append(resp.Sections, r.taskSection())
	return resp
}

func runtimeSection() sysconfigdto.DiagnosticsSection {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	return sysconfigdto.DiagnosticsSection{
		Title:  "Runtime",
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Go", Value: runtime.Version()},
			{Label: "Goroutines", Value: strconv.Itoa(runtime.NumGoroutine())},
			{Label: "HeapAlloc", Value: fmt.Sprintf("%.1f MiB", float64(mem.HeapAlloc)/(1024*1024))},
			{Label: "HeapSys", Value: fmt.Sprintf("%.1f MiB", float64(mem.HeapSys)/(1024*1024))},
			{Label: "NumGC", Value: strconv.FormatUint(uint64(mem.NumGC), 10)},
			{Label: "GOMAXPROCS", Value: strconv.Itoa(runtime.GOMAXPROCS(0))},
		},
	}
}

func (r *Reader) databaseSection() sysconfigdto.DiagnosticsSection {
	if r.deps.DB == nil {
		return disabled("Database")
	}
	db, err := r.deps.DB()
	if err != nil || db == nil {
		return disabled("Database")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return disabled("Database")
	}
	stats := sqlDB.Stats()
	return sysconfigdto.DiagnosticsSection{
		Title:  "Database",
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Open", Value: strconv.Itoa(stats.OpenConnections)},
			{Label: "InUse", Value: strconv.Itoa(stats.InUse)},
			{Label: "Idle", Value: strconv.Itoa(stats.Idle)},
			{Label: "MaxOpen", Value: strconv.Itoa(stats.MaxOpenConnections)},
			{Label: "WaitCount", Value: strconv.FormatInt(stats.WaitCount, 10)},
			{Label: "WaitDuration", Value: stats.WaitDuration.Round(time.Millisecond).String()},
			{Label: "MaxIdleClosed", Value: strconv.FormatInt(stats.MaxIdleClosed, 10)},
		},
	}
}

func (r *Reader) cacheSection() sysconfigdto.DiagnosticsSection {
	if r.deps.CacheStats == nil {
		return disabled("Cache")
	}
	stats, ok := r.deps.CacheStats()
	if !ok {
		return disabled("Cache")
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  "Cache",
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Len", Value: strconv.Itoa(stats.Len)},
			{Label: "MissingLen", Value: strconv.Itoa(stats.MissingLen)},
			{Label: "Hits", Value: strconv.FormatInt(stats.Hits, 10)},
			{Label: "Misses", Value: strconv.FormatInt(stats.Misses, 10)},
			{Label: "StaleHits", Value: strconv.FormatInt(stats.StaleHits, 10)},
			{Label: "Evictions", Value: strconv.FormatInt(stats.Evictions, 10)},
		},
	}
}

func (r *Reader) queueSection(ctx context.Context) sysconfigdto.DiagnosticsSection {
	if r.deps.QueueStats == nil || !queue.IsInited() {
		return disabled("Queue")
	}
	stats, err := r.deps.QueueStats(ctx)
	if err != nil {
		return disabled("Queue")
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  "Queue",
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Available", Value: strconv.FormatInt(stats.Available, 10)},
			{Label: "Running", Value: strconv.FormatInt(stats.Running, 10)},
			{Label: "Completed", Value: strconv.FormatInt(stats.Completed, 10)},
			{Label: "Retryable", Value: strconv.FormatInt(stats.Retryable, 10)},
			{Label: "Discarded", Value: strconv.FormatInt(stats.Discarded, 10)},
		},
	}
}

func (r *Reader) taskSection() sysconfigdto.DiagnosticsSection {
	if r.deps.RunnerInFlight == nil {
		return disabled("Task Runner")
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  "Task Runner",
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "InFlight", Value: strconv.FormatInt(r.deps.RunnerInFlight(), 10)},
		},
	}
}

func disabled(title string) sysconfigdto.DiagnosticsSection {
	return sysconfigdto.DiagnosticsSection{Title: title, Status: "not_enabled"}
}
