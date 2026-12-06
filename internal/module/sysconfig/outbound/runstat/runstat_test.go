package runstat

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	"go_wp/pkg/cache"
	"go_wp/pkg/feature"
	"go_wp/pkg/queue"
	"go_wp/pkg/schedule"
)

func TestSnapshotDegradesWhenUnwired(t *testing.T) {
	resp := New(Deps{}).Snapshot(context.Background())

	if len(resp.Sections) != 9 {
		t.Fatalf("应固定输出 9 个分组，实际 %d", len(resp.Sections))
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
		FeatureStatus: func() (feature.ManagerStatus, bool) {
			return feature.ManagerStatus{Enabled: true, CacheLen: 4, Hits: 10}, true
		},
		ScheduleStatus: func() (schedule.SchedulerStatus, bool) {
			return schedule.SchedulerStatus{Started: true, TaskCount: 2, Tasks: []string{"a", "b"}}, true
		},
	}).Snapshot(context.Background())

	byTitle := map[string]bool{}
	for _, section := range resp.Sections {
		byTitle[section.Title] = section.Status == "ok"
	}
	if !byTitle["Cache"] || !byTitle["Task Runner"] || !byTitle["Feature Flags"] || !byTitle["Schedule"] {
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

// sectionOf 按标题取一个分组。
func sectionOf(t *testing.T, resp *sysconfigdto.DiagnosticsPageResp, title string) sysconfigdto.DiagnosticsSection {
	t.Helper()
	for _, section := range resp.Sections {
		if section.Title == title {
			return section
		}
	}
	t.Fatalf("缺少分组 %q：%+v", title, resp.Sections)
	return sysconfigdto.DiagnosticsSection{}
}

// metricOf 按标签取一个指标值。
func metricOf(t *testing.T, section sysconfigdto.DiagnosticsSection, label string) string {
	t.Helper()
	for _, metric := range section.Metrics {
		if metric.Label == label {
			return metric.Value
		}
	}
	t.Fatalf("分组 %s 缺少指标 %q：%+v", section.Title, label, section.Metrics)
	return ""
}

func TestTemplateSectionUnwiredIsNotEnabled(t *testing.T) {
	resp := New(Deps{}).Snapshot(context.Background())
	section := sectionOf(t, resp, "模板渲染")
	if section.Status != "not_enabled" {
		t.Fatalf("渲染层未接线应为 not_enabled：%+v", section)
	}
	if len(section.Metrics) != 0 {
		t.Fatalf("未接线不应有指标：%+v", section.Metrics)
	}
}

func TestTemplateSectionReadsRenderStats(t *testing.T) {
	resp := New(Deps{
		TemplateStats: func() TemplateRenderStats {
			return TemplateRenderStats{Total: 128, Slow: 3, SlowThreshold: 50 * time.Millisecond}
		},
	}).Snapshot(context.Background())

	section := sectionOf(t, resp, "模板渲染")
	if section.Status != "ok" {
		t.Fatalf("已接线应为 ok：%+v", section)
	}
	if got := metricOf(t, section, "渲染总次数"); got != "128" {
		t.Fatalf("渲染总次数应为 128，实际 %q", got)
	}
	if got := metricOf(t, section, "慢渲染(>50ms)"); got != "3" {
		t.Fatalf("慢渲染应为 3，实际 %q", got)
	}
	if got := metricOf(t, section, "最近错误"); got != "-" {
		t.Fatalf("无错误时应给 -，实际 %q", got)
	}
}

func TestTemplateSectionShowsLastError(t *testing.T) {
	resp := New(Deps{
		TemplateStats: func() TemplateRenderStats {
			return TemplateRenderStats{
				Total:             9,
				SlowThreshold:     50 * time.Millisecond,
				LastErrorTemplate: "admin/system/settings.html",
				LastErrorText:     "nil pointer evaluating .Groups…",
			}
		},
	}).Snapshot(context.Background())

	section := sectionOf(t, resp, "模板渲染")
	want := "admin/system/settings.html：nil pointer evaluating .Groups…"
	if got := metricOf(t, section, "最近错误"); got != want {
		t.Fatalf("最近错误应为 %q，实际 %q", want, got)
	}
}
