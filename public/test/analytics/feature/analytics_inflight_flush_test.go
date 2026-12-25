package feature

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

type inflightFlusher interface {
	FlushProject(ctx context.Context, projectID string) error
	Shutdown(ctx context.Context) error
}

func batchHasProject(dest any, projectID string) bool {
	switch v := dest.(type) {
	case []*analyticsmodel.PageViewEntity:
		for _, row := range v {
			if row != nil && row.ProjectID == projectID {
				return true
			}
		}
	case *[]*analyticsmodel.PageViewEntity:
		if v == nil {
			return false
		}
		for _, row := range *v {
			if row != nil && row.ProjectID == projectID {
				return true
			}
		}
	case *analyticsmodel.PageViewEntity:
		return v != nil && v.ProjectID == projectID
	}
	return false
}

func registerShutdownCleanup(t *testing.T, svc any) {
	t.Helper()
	t.Cleanup(func() {
		if f, ok := svc.(inflightFlusher); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = f.Shutdown(ctx)
		}
	})
}

func TestSummaryAndPathViewsWaitForInFlightSameProjectFlush(t *testing.T) {
	f := newAnalyticsFixture(t)
	registerShutdownCleanup(t, f.svc)

	var (
		mu      sync.Mutex
		started chan struct{}
		delay   time.Duration
		once    sync.Once
	)
	if err := f.db.Callback().Create().Before("gorm:create").Register("test:inflight_same_project", func(db *gorm.DB) {
		if !batchHasProject(db.Statement.Dest, f.projectID) {
			return
		}
		mu.Lock()
		ch := started
		d := delay
		mu.Unlock()
		if ch != nil {
			once.Do(func() { close(ch) })
		}
		if d > 0 {
			time.Sleep(d)
		}
	}); err != nil {
		t.Fatalf("注册 Create 回调失败: %v", err)
	}

	// 1. Summary 等待已被定时器取走且写库阻塞 400ms 的同工程打点
	mu.Lock()
	started = make(chan struct{})
	delay = 400 * time.Millisecond
	once = sync.Once{}
	summaryStarted := started
	mu.Unlock()

	if rec := f.postCollect(t, url.Values{"path": {"/wait-summary"}, "visitor": {"v1"}, "session": {"s1"}}, testUA); rec.Code != http.StatusNoContent {
		t.Fatalf("打点应回 204，实际 %d", rec.Code)
	}
	select {
	case <-summaryStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("等待定时器取走打点并进入 InsertBatch 超时")
	}

	start := time.Now()
	res, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{ProjectID: f.projectID})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Summary 失败: %v", err)
	}
	if res.Total != 1 {
		t.Fatalf("Summary 应等待在途刷盘完成并返回 Total=1，实际 %d（耗时 %v）", res.Total, elapsed)
	}
	if elapsed < 200*time.Millisecond {
		t.Fatalf("Summary 耗时 %v 过短，疑似未等待在途写完成", elapsed)
	}

	// 2. PathViews 同样等待已被定时器取走且写库阻塞 400ms 的同工程打点
	mu.Lock()
	started = make(chan struct{})
	delay = 400 * time.Millisecond
	once = sync.Once{}
	pvStarted := started
	mu.Unlock()

	if rec := f.postCollect(t, url.Values{"path": {"/wait-pathviews"}, "visitor": {"v2"}, "session": {"s2"}}, testUA); rec.Code != http.StatusNoContent {
		t.Fatalf("打点应回 204，实际 %d", rec.Code)
	}
	select {
	case <-pvStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("等待 PathViews 测试的定时器进入 InsertBatch 超时")
	}

	pathReader, ok := f.svc.(analyticscontract.PathViewReader)
	if !ok {
		t.Fatal("统计服务未实现 PathViewReader")
	}
	start = time.Now()
	pvRes, err := pathReader.PathViews(context.Background(), &analyticsdto.PathViewsReq{
		ProjectID: f.projectID,
		Paths:     []string{"/wait-pathviews"},
	})
	elapsed = time.Since(start)
	if err != nil {
		t.Fatalf("PathViews 失败: %v", err)
	}
	if got := pvRes.Paths["/wait-pathviews"]; got.Views != 1 {
		t.Fatalf("PathViews 应等待在途刷盘完成并返回 Views=1，实际 %+v（耗时 %v）", got, elapsed)
	}
	if elapsed < 200*time.Millisecond {
		t.Fatalf("PathViews 耗时 %v 过短，疑似未等待在途写完成", elapsed)
	}
}

func TestSummaryNotBlockedByOtherProjectInFlightWrite(t *testing.T) {
	f := newAnalyticsFixture(t)
	registerShutdownCleanup(t, f.svc)

	projects := projectservice.NewService(f.db)
	projectB, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "慢写工程B"})
	if err != nil {
		t.Fatalf("创建工程 B 失败: %v", err)
	}
	siteB, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(context.Background(), projectB.ID)
	if err != nil {
		t.Fatalf("读取工程 B 默认站点失败: %v", err)
	}

	bStarted := make(chan struct{})
	bRelease := make(chan struct{})
	var bOnce sync.Once
	var relOnce sync.Once
	releaseB := func() { relOnce.Do(func() { close(bRelease) }) }
	defer releaseB()

	if err := f.db.Callback().Create().Before("gorm:create").Register("test:inflight_slow_project_b", func(db *gorm.DB) {
		if !batchHasProject(db.Statement.Dest, projectB.ID) {
			return
		}
		bOnce.Do(func() { close(bStarted) })
		select {
		case <-bRelease:
		case <-time.After(1200 * time.Millisecond):
		}
	}); err != nil {
		t.Fatalf("注册工程 B 慢写回调失败: %v", err)
	}

	if rec := f.postCollectWithScope(t, projectB.ID, siteB.ID, url.Values{"path": {"/b"}, "visitor": {"vb"}, "session": {"sb"}}, testUA); rec.Code != http.StatusNoContent {
		t.Fatalf("工程 B 打点应回 204，实际 %d", rec.Code)
	}
	if rec := f.postCollect(t, url.Values{"path": {"/a"}, "visitor": {"va"}, "session": {"sa"}}, testUA); rec.Code != http.StatusNoContent {
		t.Fatalf("工程 A 打点应回 204，实际 %d", rec.Code)
	}

	select {
	case <-bStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("等待工程 B 慢写开始超时")
	}

	start := time.Now()
	resA, err := f.svc.Summary(context.Background(), &analyticsdto.SummaryReq{ProjectID: f.projectID})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("工程 A Summary 失败: %v", err)
	}
	if resA.Total != 1 {
		t.Fatalf("工程 A Summary 应返回 Total=1，实际 %d", resA.Total)
	}
	if elapsed >= 800*time.Millisecond {
		t.Fatalf("工程 A 查询耗时 %v，被工程 B 慢写阻塞", elapsed)
	}
}

func TestFlushProjectTimesOutOnInFlightWrite(t *testing.T) {
	f := newAnalyticsFixture(t)
	registerShutdownCleanup(t, f.svc)

	flusher, ok := f.svc.(inflightFlusher)
	if !ok {
		t.Fatal("统计服务未实现 FlushProject")
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var relOnce sync.Once
	releaseAll := func() { relOnce.Do(func() { close(release) }) }
	defer releaseAll()

	if err := f.db.Callback().Create().Before("gorm:create").Register("test:inflight_timeout", func(db *gorm.DB) {
		if !batchHasProject(db.Statement.Dest, f.projectID) {
			return
		}
		startOnce.Do(func() { close(started) })
		select {
		case <-release:
		case <-time.After(1 * time.Second):
		}
	}); err != nil {
		t.Fatalf("注册超时测试回调失败: %v", err)
	}

	if rec := f.postCollect(t, url.Values{"path": {"/timeout"}, "visitor": {"vt"}, "session": {"st"}}, testUA); rec.Code != http.StatusNoContent {
		t.Fatalf("打点应回 204，实际 %d", rec.Code)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("等待在途写开始超时")
	}

	timeoutCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := flusher.FlushProject(timeoutCtx, f.projectID)
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("FlushProject 应在超时后返回 context.DeadlineExceeded，实际 %v（耗时 %v）", err, elapsed)
	}
	if elapsed >= 500*time.Millisecond {
		t.Fatalf("FlushProject 超时返回过慢：%v", elapsed)
	}
}
