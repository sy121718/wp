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
	"strings"
	"time"

	"gorm.io/gorm"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	"go_wp/pkg/cache"
	"go_wp/pkg/feature"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/queue"
	"go_wp/pkg/schedule"
)

// Deps 是可选指标来源；nil 表示该组件未接线。
type Deps struct {
	DB             func() (*gorm.DB, error)
	CacheStats     func() (cache.LocalStats, bool)
	QueueStats     func(ctx context.Context) (queue.JobStats, error)
	RunnerInFlight func() int64
	// TemplateStats 读出页面渲染器的只读统计（由组合根从 pkg/view/jet 的
	// PageRenderStats 适配而来）；nil 表示渲染层未接线。
	TemplateStats func() TemplateRenderStats
	// FlightRecorder 读出生产黑匣子的只读运行状态；nil 表示未接线。
	FlightRecorder func() (lifecycle.FlightRecorderStatus, bool)
	// FeatureStatus 读出特性开关管理器只读状态；nil 表示未接线。
	FeatureStatus func() (feature.ManagerStatus, bool)
	// ScheduleStatus 读出基础设施定时调度器只读状态；nil 表示未接线。
	ScheduleStatus func() (schedule.SchedulerStatus, bool)
}

// TemplateRenderStats 是一次模板渲染统计的只读快照。
//
// SlowThreshold 跟着渲染层的判定线走（模板侧常量为 50ms），
// 页面标签由它生成，避免两处各写一个阈值。
type TemplateRenderStats struct {
	Total         int64
	Slow          int64
	SlowThreshold time.Duration
	// LastErrorTemplate / LastErrorText 是最新一次失败摘要：模板名 + 已截断的一行错误，
	// 不含堆栈与引擎内部原文。
	LastErrorTemplate string
	LastErrorText     string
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
	resp.Sections = append(resp.Sections, r.templateSection())
	resp.Sections = append(resp.Sections, r.flightRecorderSection())
	resp.Sections = append(resp.Sections, r.featureSection())
	resp.Sections = append(resp.Sections, r.scheduleSection())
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

// templateSection 是模板渲染指标：渲染层未接线时降级为 not_enabled。
func (r *Reader) templateSection() sysconfigdto.DiagnosticsSection {
	const title = "模板渲染"
	if r.deps.TemplateStats == nil {
		return disabled(title)
	}
	stats := r.deps.TemplateStats()
	return sysconfigdto.DiagnosticsSection{
		Title:  title,
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "渲染总次数", Value: strconv.FormatInt(stats.Total, 10)},
			{Label: slowRenderLabel(stats.SlowThreshold), Value: strconv.FormatInt(stats.Slow, 10)},
			{Label: "最近错误", Value: lastRenderErrorValue(stats)},
		},
	}
}

func (r *Reader) flightRecorderSection() sysconfigdto.DiagnosticsSection {
	const title = "FlightRecorder"
	if r.deps.FlightRecorder == nil {
		return disabled(title)
	}
	st, ok := r.deps.FlightRecorder()
	if !ok || !st.Enabled {
		return disabled(title)
	}
	lastSnap := st.LastSnapshot
	if lastSnap == "" {
		lastSnap = "-"
	}
	lastAt := "-"
	if !st.LastCapture.IsZero() {
		lastAt = st.LastCapture.UTC().Format(time.RFC3339)
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  title,
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Enabled", Value: "true"},
			{Label: "Dir", Value: st.Dir},
			{Label: "Snapshots", Value: strconv.Itoa(st.SnapshotCnt)},
			{Label: "LastSnapshot", Value: lastSnap},
			{Label: "LastCapture", Value: lastAt},
		},
	}
}

func (r *Reader) featureSection() sysconfigdto.DiagnosticsSection {
	const title = "Feature Flags"
	if r.deps.FeatureStatus == nil {
		return disabled(title)
	}
	st, ok := r.deps.FeatureStatus()
	if !ok || !st.Enabled {
		return disabled(title)
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  title,
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "Enabled", Value: "true"},
			{Label: "CacheLen", Value: strconv.Itoa(st.CacheLen)},
			{Label: "Hits", Value: strconv.FormatInt(st.Hits, 10)},
			{Label: "Misses", Value: strconv.FormatInt(st.Misses, 10)},
		},
	}
}

func (r *Reader) scheduleSection() sysconfigdto.DiagnosticsSection {
	const title = "Schedule"
	if r.deps.ScheduleStatus == nil {
		return disabled(title)
	}
	st, ok := r.deps.ScheduleStatus()
	if !ok {
		return disabled(title)
	}
	tasks := strings.Join(st.Tasks, ", ")
	if tasks == "" {
		tasks = "-"
	}
	state := "stopped"
	if st.Started {
		state = "running"
	}
	return sysconfigdto.DiagnosticsSection{
		Title:  title,
		Status: "ok",
		Metrics: []sysconfigdto.DiagnosticsMetric{
			{Label: "State", Value: state},
			{Label: "TaskCount", Value: strconv.Itoa(st.TaskCount)},
			{Label: "Tasks", Value: tasks},
		},
	}
}

// slowRenderLabel 用渲染层给的判定线生成标签，阈值变了标签自己跟着变。
func slowRenderLabel(threshold time.Duration) string {
	if threshold <= 0 {
		return "慢渲染"
	}
	return fmt.Sprintf("慢渲染(>%s)", threshold.Round(time.Millisecond))
}

// lastRenderErrorValue 无错误时给 "-"，有错误时给「模板名：截断摘要」。
func lastRenderErrorValue(stats TemplateRenderStats) string {
	switch {
	case stats.LastErrorTemplate == "" && stats.LastErrorText == "":
		return "-"
	case stats.LastErrorTemplate == "":
		return stats.LastErrorText
	case stats.LastErrorText == "":
		return stats.LastErrorTemplate
	default:
		return stats.LastErrorTemplate + "：" + stats.LastErrorText
	}
}
