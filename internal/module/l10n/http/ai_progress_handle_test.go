package l10nhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	l10nservice "go_wp/internal/module/l10n/service"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/realtime"
	"go_wp/pkg/task"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

// 进度聚合口径：按状态求和、终态百分比、失败原因 Top N、最早开始时刻只看执行中。
func TestAIProgressAggregatesStatusBuckets(t *testing.T) {
	older := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	rows := []l10nservice.JobBucket{
		{Status: "pending", Count: 3},
		{Status: "running", Count: 2, Oldest: &newer},
		{Status: "running", Count: 1, Oldest: &older},
		{Status: "done", Count: 6},
		{Status: "skipped", Count: 1},
		{Status: "failed", Count: 2, ErrorKey: "l10nJobNoAI"},
		{Status: "failed", Count: 1, ErrorKey: "l10nJobSlug"},
		{Status: "failed", Count: 4, ErrorKey: "l10nJobMedia"},
	}

	got := l10nservice.AggregateJobBuckets(rows)

	if got.Total != 20 {
		t.Fatalf("Total = %d，期望 20", got.Total)
	}
	if got.Statuses["running"] != 3 || got.Statuses["failed"] != 7 || got.Statuses["pending"] != 3 {
		t.Fatalf("状态计数 = %v，期望 running=3 failed=7 pending=3", got.Statuses)
	}
	// 终态 = done 6 + skipped 1 + failed 7 + canceled 0 = 14，占 20 的 70%。
	if got.Finished != 14 || got.Percent != 70 {
		t.Fatalf("Finished/Percent = %d/%d，期望 14/70", got.Finished, got.Percent)
	}
	if got.Oldest == nil || !got.Oldest.Equal(older) {
		t.Fatalf("Oldest = %v，期望最早的执行中作业 %v", got.Oldest, older)
	}
	if len(got.Failed) != 3 {
		t.Fatalf("失败原因条数 = %d，期望 3", len(got.Failed))
	}
	if got.Failed[0].ErrorKey != "l10nJobMedia" || got.Failed[0].Count != 4 {
		t.Fatalf("失败原因首位 = %+v，期望 l10nJobMedia/4", got.Failed[0])
	}
	// 状态行顺序固定：排队 → 执行 → 终态。
	wantOrder := []string{"pending", "running", "done", "failed", "skipped"}
	if len(got.Rows) != len(wantOrder) {
		t.Fatalf("状态行 = %+v，期望 %v", got.Rows, wantOrder)
	}
	for i, status := range wantOrder {
		if got.Rows[i].Status != status {
			t.Fatalf("状态行第 %d 位 = %s，期望 %s", i, got.Rows[i].Status, status)
		}
	}
}

// 失败原因超过 Top N 时只留计数最高的若干条。
func TestAIProgressFailureRankIsCapped(t *testing.T) {
	rows := make([]l10nservice.JobBucket, 0, 8)
	for i, key := range []string{"k1", "k2", "k3", "k4", "k5", "k6", "k7"} {
		rows = append(rows, l10nservice.JobBucket{Status: "failed", ErrorKey: key, Count: i + 1})
	}
	got := l10nservice.AggregateJobBuckets(rows)
	if len(got.Failed) != l10nservice.AIProgressErrorTopN {
		t.Fatalf("失败原因条数 = %d，期望 %d", len(got.Failed), l10nservice.AIProgressErrorTopN)
	}
	if got.Failed[0].ErrorKey != "k7" {
		t.Fatalf("首条 = %s，期望计数最高的 k7", got.Failed[0].ErrorKey)
	}
}

func newHub(t *testing.T) *realtime.Hub {
	t.Helper()
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	t.Cleanup(func() { _ = hub.Close() })
	return hub
}

// 无身份的请求必须被 SSE 端点拒绝：没有工程身份、没有会话用户都不给连接。
func TestAIProgressStreamRejectsAnonymous(t *testing.T) {
	cases := []struct {
		name     string
		userID   any
		projectQ string
		projects func(ctx context.Context, explicit string) (string, error)
	}{
		{name: "无会话用户", projectQ: "p1", projects: func(context.Context, string) (string, error) { return "p1", nil }},
		{name: "工程身份无法解析", userID: int64(7), projectQ: "bogus", projects: func(_ context.Context, explicit string) (string, error) {
			// query 的工程号必须原样交给服务端校验，不能在 handler 里被丢掉或改写。
			if explicit != "bogus" {
				return "", errors.New("explicit project id not forwarded: " + explicit)
			}
			return "", errors.New("project not found")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ph := newProgressHandle(nil, tc.projects, newHub(t))
			rec := httptest.NewRecorder()
			url := "/api/translations/ai/progress/stream"
			if tc.projectQ != "" {
				url += "?projectId=" + tc.projectQ
			}
			c := webtest.Context(httptest.NewRequest(http.MethodGet, url, nil), rec)
			if tc.userID != nil {
				c.Set("user_id", tc.userID)
			}
			if res := ph.AIProgressStream(c); res != nil {
				t.Fatalf("SSE 处理器已经自己写出响应，不应返回 Result：%#v", res)
			}
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("状态码 = %d，期望 401", rec.Code)
			}
		})
	}
}

// 状态变更后频道收到帧；帧体是进度快照，且只在事务提交之后才发出。
func TestPublishProgressAfterCommit(t *testing.T) {
	hub := newHub(t)
	ctx := context.Background()
	scope := realtime.Scope{ProjectID: "p1", UserID: "7"}
	sub, err := hub.Subscribe(ctx, scope, l10nservice.AIProgressChannel)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer sub.Close()

	snapshot := l10nservice.AIProgress{Total: 4, Finished: 2, Percent: 50}
	txCtx, hook, outer := task.EnterTxScope(ctx)
	if !outer {
		t.Fatal("EnterTxScope 应当成为最外层事务作用域")
	}
	l10nservice.PublishProgressAfterCommit(txCtx, nil, hub, "p1", snapshot)

	select {
	case frame := <-sub.C():
		t.Fatalf("事务提交前不得推送，却收到 %q", frame.Event)
	default:
	}

	hook.RunCommitted(nil)

	select {
	case frame := <-sub.C():
		if frame.Event != l10nservice.AIProgressEvent {
			t.Fatalf("事件名 = %s，期望 %s", frame.Event, l10nservice.AIProgressEvent)
		}
		var payload l10nservice.AIProgress
		if err := jsonx.Unmarshal(frame.Data, &payload); err != nil {
			t.Fatalf("帧体不是进度快照: %v（%s）", err, string(frame.Data))
		}
		if payload.Percent != 50 || payload.Total != 4 {
			t.Fatalf("帧体 = %+v，期望 percent=50 total=4", payload)
		}
		if !strings.Contains(string(frame.Data), `"percent":50`) {
			t.Fatalf("帧体缺少 percent 字段: %s", string(frame.Data))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("提交后没有收到进度帧")
	}
}

// 事务之外调用立即广播（领取作业这类已提交的写点）。
func TestPublishProgressOutsideTransactionIsImmediate(t *testing.T) {
	hub := newHub(t)
	ctx := context.Background()
	sub, err := hub.Subscribe(ctx, realtime.Scope{ProjectID: "p2", UserID: "9"}, l10nservice.AIProgressChannel)
	if err != nil {
		t.Fatalf("订阅失败: %v", err)
	}
	defer sub.Close()

	l10nservice.PublishProgressAfterCommit(ctx, nil, hub, "p2", l10nservice.AIProgress{Total: 1, Percent: 100})

	select {
	case frame := <-sub.C():
		if frame.Event != l10nservice.AIProgressEvent {
			t.Fatalf("事件名 = %s，期望 %s", frame.Event, l10nservice.AIProgressEvent)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("事务外调用应当立即广播")
	}
}

func TestAIProgressPanelPreservesProjectResolutionFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"没有工程身份", nil, http.StatusBadRequest},
		{"没有指定工程", projectenums.Err(projectenums.ErrProjectRequired), http.StatusBadRequest},
		{"工程不存在", projectenums.Err(projectenums.ErrProjectNotFound), http.StatusNotFound},
		{"工程查询失败", errors.New("private project details"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newProgressHandle(nil, func(context.Context, string) (string, error) { return "", tc.err }, nil)
			c := webtest.Context(httptest.NewRequest(http.MethodGet, "/progress", nil), httptest.NewRecorder())
			_, err := h.AIProgressPanel(c)
			if web.ErrorStatus(err) != tc.want || tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("工程身份错误未保留：%v，期望 %d", err, tc.want)
			}
		})
	}
}
