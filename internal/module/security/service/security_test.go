package securityservice

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securitymodel "go_wp/internal/module/security/model"
	"go_wp/pkg/waf"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type adminStub bool

func (a adminStub) IsSuperAdmin(context.Context, uint64) (bool, error) { return bool(a), nil }

type memoryStore struct {
	store
	row             securitymodel.SettingsEntity
	err             error
	writeErr        error
	cleanupErr      error
	cleanupCalls    int
	conflict        bool
	creates         int
	onCreate        func()
	saved           []securitymodel.EventEntity
	eventReads      int
	statisticsReads int
	statisticsRows  securitymodel.StatisticsRows
}

func (m *memoryStore) Settings(context.Context) (*securitymodel.SettingsEntity, error) {
	if m.err != nil {
		return nil, m.err
	}
	r := m.row
	return &r, nil
}
func (m *memoryStore) PatchSettings(_ context.Context, r securitymodel.SettingsEntity, _ int64) (bool, error) {
	if m.writeErr != nil {
		return false, m.writeErr
	}
	if m.conflict {
		return false, nil
	}
	m.row = r
	return true, nil
}
func (m *memoryStore) CreateBatch(_ context.Context, rows []securitymodel.EventEntity) error {
	m.creates++
	if m.onCreate != nil {
		m.onCreate()
	}
	if m.writeErr == nil {
		m.saved = append(m.saved, rows...)
	}
	return m.writeErr
}
func (m *memoryStore) Count(context.Context, securitymodel.EventFilter) (int64, error) {
	m.eventReads++
	return int64(len(m.saved)), nil
}
func (m *memoryStore) List(context.Context, securitymodel.EventFilter, int, int) ([]securitymodel.EventEntity, error) {
	m.eventReads++
	return m.saved, nil
}
func (m *memoryStore) DeleteExpiredReviews(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}
func (m *memoryStore) DeleteExpired(context.Context, time.Time, int, int) error {
	m.cleanupCalls++
	return m.cleanupErr
}
func (m *memoryStore) StatisticsTx(context.Context, *gorm.DB, securitymodel.StatisticsScope) (securitymodel.StatisticsRows, error) {
	m.statisticsReads++
	return m.statisticsRows, m.err
}

// memoryTxPool 仅验证 service 事务边界，不执行 SQL；SQL 语义由真实 PG feature 验证。
type memoryTxPool struct{}

func (*memoryTxPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errors.New("unexpected SQL")
}
func (*memoryTxPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("unexpected SQL")
}
func (*memoryTxPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errors.New("unexpected SQL")
}
func (*memoryTxPool) QueryRowContext(context.Context, string, ...any) *sql.Row { return &sql.Row{} }
func (p *memoryTxPool) BeginTx(_ context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	if opts == nil || opts.Isolation != sql.LevelRepeatableRead || !opts.ReadOnly {
		return nil, errors.New("missing readonly repeatable-read")
	}
	return &memoryTransaction{memoryTxPool: p}, nil
}

type memoryTransaction struct{ *memoryTxPool }

func (*memoryTransaction) Commit() error   { return nil }
func (*memoryTransaction) Rollback() error { return nil }

func testService(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	e, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(nil, e, adminStub(true), nil, "observe", nil)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: &memoryTxPool{}}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	s.db = db
	c := waf.DefaultConfig()
	m := &memoryStore{row: securitymodel.SettingsEntity{ID: "64da5131-09ec-49c3-9f4a-d02d7952bf2e", Version: 1, Enabled: c.Enabled, BodyLimit: c.BodyLimit, ParanoiaLevel: c.ParanoiaLevel}}
	s.model = m
	if err := s.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, m
}

func TestSecuritySettingsFailuresKeepRuntime(t *testing.T) {
	s, m := testService(t)
	before := s.engine.Snapshot().Config
	req := &securitydto.SettingsReq{Version: 1, Enabled: true, BodyLimit: waf.MinBodyLimit, ParanoiaLevel: 2}
	m.writeErr = errors.New("database rejected write")
	if err := s.SaveSettings(context.Background(), 1, req); err == nil {
		t.Fatal("写库失败未传回")
	}
	if got := s.engine.Snapshot().Config; got != before {
		t.Fatalf("写库失败改变运行策略: %+v", got)
	}
	m.writeErr = nil
	m.conflict = true
	if err := s.SaveSettings(context.Background(), 1, req); err == nil {
		t.Fatal("并发版本冲突被接受")
	}
	if got := s.engine.Snapshot().Config; got != before {
		t.Fatal("版本冲突改变运行策略")
	}
	m.conflict = false
	req.BodyLimit = waf.MaxBodyLimit + 1
	if err := s.SaveSettings(context.Background(), 1, req); err == nil {
		t.Fatal("无效策略被接受")
	}
	if m.row.Version != 1 || s.engine.Snapshot().Config != before {
		t.Fatal("编译失败留下新配置")
	}
	req.BodyLimit = waf.MinBodyLimit
	if err := s.SaveSettings(context.Background(), 1, req); err != nil {
		t.Fatal(err)
	}
	if m.row.Version != 2 || s.engine.Snapshot().BodyLimit != waf.MinBodyLimit {
		t.Fatal("有效策略没有同时持久化和生效")
	}
	m.row.Version = 1
	m.row.BodyLimit = before.BodyLimit
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.engine.Snapshot().BodyLimit != waf.MinBodyLimit {
		t.Fatal("旧版本覆盖刚保存的策略")
	}
}

func TestSecurityOnlySuperAdminCanReadAndWrite(t *testing.T) {
	s, m := testService(t)
	s.admins = adminStub(false)
	m.err = errors.New("禁止在授权前读取数据库")
	if _, err := s.Events(context.Background(), 2, nil); err == nil || err == m.err {
		t.Fatal("非超级管理员读取了全局安全记录")
	}
	if err := s.SaveSettings(context.Background(), 2, &securitydto.SettingsReq{}); err == nil || err == m.err {
		t.Fatal("非超级管理员修改了全局安全配置")
	}
}

func TestSecurityFlushIsBoundedWhenNewEventsKeepArriving(t *testing.T) {
	s, m := testService(t)
	event := waf.Result{Metadata: waf.Metadata{RequestID: "request-1", Route: "/api/example/{id}", ClientIP: "127.0.0.1"}, Method: "POST", BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 942100, Severity: 2}}}
	for i := 0; i < batchSize; i++ {
		s.Record(event)
	}
	m.onCreate = func() {
		for i := 0; i < batchSize; i++ {
			s.Record(event)
		}
	}
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.creates != 1 || len(s.queue) != batchSize {
		t.Fatalf("Flush未按调用时队列长度限定批次: creates=%d queued=%d", m.creates, len(s.queue))
	}
	if len(m.saved) != batchSize || m.saved[0].Route != "/api/example/{id}" || len(m.saved[0].Matches) != 1 {
		t.Fatal("保存的观察事实错误")
	}
}

func TestSecurityQueueAndPersistenceLossAreCounted(t *testing.T) {
	s, m := testService(t)
	event := waf.Result{BodyInspection: waf.BodyInspectionMultipart, Method: "POST"}
	for i := 0; i < queueCapacity+3; i++ {
		s.Record(event)
	}
	if s.dropped.Load() != 3 {
		t.Fatalf("队列溢出未计数: %d", s.dropped.Load())
	}
	m.writeErr = errors.New("storage unavailable")
	if err := s.Flush(context.Background()); err == nil {
		t.Fatal("持久化失败被隐藏")
	}
	if s.persistFailures.Load() != queueCapacity || len(s.queue) != 0 {
		t.Fatal("失败批次未计数或无限保留")
	}
}

func TestSecurityStateDoesNotReadEvents(t *testing.T) {
	s, m := testService(t)
	state, err := s.State(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if state.Settings.Version != 1 || state.RuntimeVersion != 1 || state.Events != nil || state.Statistics != nil || m.eventReads != 0 || m.statisticsReads != 0 {
		t.Fatal("轻量状态读触发了事件查询或丢失运行事实")
	}
	s.admins = adminStub(false)
	if _, err := s.State(context.Background(), 2); err == nil {
		t.Fatal("普通管理员读取了状态")
	}
	if _, err := s.Overview(context.Background(), 2, nil); err == nil || m.statisticsReads != 0 {
		t.Fatal("普通管理员触发了统计查询")
	}
	if _, err := s.Events(context.Background(), 2, nil); err == nil || m.eventReads != 0 {
		t.Fatal("普通管理员触发了事件查询")
	}
}

func TestSecurityEventsOnlyLoadsEventPage(t *testing.T) {
	s, m := testService(t)
	state, err := s.Events(context.Background(), 1, &securitydto.EventQuery{RuleID: 942100})
	if err != nil {
		t.Fatal(err)
	}
	if state.Events == nil || state.Events.Page != 1 || state.Filter.RuleID != 942100 || state.Statistics != nil || m.statisticsReads != 0 {
		t.Fatal("事件页缺少筛选、分页事实或额外读取了统计")
	}
}

func TestSecurityStatisticsScopeAndZeroDays(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 30, 0, 0, time.FixedZone("test", 8*60*60))
	key, scope, err := statisticsScope("", now)
	if err != nil {
		t.Fatal(err)
	}
	if key != "7d" || scope.From.Format(time.RFC3339) != "2025-12-25T00:00:00Z" || scope.Today.Format(time.RFC3339) != "2025-12-31T00:00:00Z" || !scope.Until.Equal(now) {
		t.Fatalf("UTC年界窗口错误: %+v", scope)
	}
	_, todayScope, err := statisticsScope("today", now)
	if err != nil || !todayScope.From.Equal(scope.Today) {
		t.Fatalf("今日窗口错误: %+v %v", todayScope, err)
	}
	if _, _, err := statisticsScope("30d", now); err == nil {
		t.Fatal("未定义范围被接受")
	}
	s, m := testService(t)
	_, current, err := statisticsScope("7d", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.statisticsRows = securitymodel.StatisticsRows{Period: Counts{Events: 1, MatchedEvents: 1, RuleMatches: 2}, Daily: []securitymodel.DailyRow{{Day: current.From.Format("2006-01-02"), EventCounts: Counts{Events: 1, MatchedEvents: 1, RuleMatches: 2}}}}
	statsState, err := s.Overview(context.Background(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if statsState.Statistics == nil || statsState.Events != nil || m.eventReads != 0 {
		t.Fatal("概览缺少统计或额外加载了事件列表")
	}
	stats := statsState.Statistics
	if len(stats.Trend) != 7 || stats.Trend[0].Events != 1 || stats.Trend[1].Events != 0 || stats.Period.RuleMatches != 2 || m.statisticsReads != 1 {
		t.Fatalf("连续趋势或统计口径错误: %+v", stats)
	}
	if _, err := s.Overview(context.Background(), 1, &securitydto.StatisticsQuery{Range: "bad"}); err == nil || m.statisticsReads != 1 {
		t.Fatal("无效范围进入了模型查询")
	}
}

func TestSecurityCountryFactsRemainUnknownWhenInvalid(t *testing.T) {
	s, m := testService(t)
	for _, code := range []string{"CN", "", "cn", "CN\n", "ABC"} {
		s.Record(waf.Result{Metadata: waf.Metadata{CountryCode: code}, BodyInspection: waf.BodyInspectionMultipart})
	}
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.saved) != 5 || m.saved[0].CountryCode != "CN" {
		t.Fatal("合法国家定位未保留")
	}
	for _, row := range m.saved[1:] {
		if row.CountryCode != "" {
			t.Fatal("非法或未知国家被猜测为已定位")
		}
	}
}

func TestSecurityCleanupFailureDoesNotInvalidateFlushedEvents(t *testing.T) {
	s, m := testService(t)
	m.cleanupErr = errors.New("retention unavailable")
	s.Record(waf.Result{Method: "GET", BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 942100}}})
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.saved) != 1 || m.cleanupCalls != 0 || s.persistFailures.Load() != 0 {
		t.Fatal("事件冲刷与保留清理仍混在一起")
	}
	if err := s.Cleanup(context.Background()); err == nil || s.cleanupFailures.Load() != 1 || len(m.saved) != 1 {
		t.Fatal("独立清理失败未留痕或影响已保存事件")
	}
}
func TestSecurityLifecycleStopFlushesAndCanRestart(t *testing.T) {
	s, m := testService(t)
	ctx, cancel := context.WithCancel(context.Background())
	finish := s.Start(ctx)
	s.Record(waf.Result{Method: "GET", BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 942100}}})
	cancel()
	finish()
	finish()
	if s.started.Load() || len(s.queue) != 0 || len(m.saved) != 1 {
		t.Fatal("停止未等待尾批或未释放生命周期")
	}
	second := s.Start(context.Background())
	second()
	if s.started.Load() {
		t.Fatal("重启停止后仍标记运行")
	}
}

type failingReviewStore struct {
	*memoryStore
	attempts     int
	retrySuccess bool
}

func (m *failingReviewStore) CreateReviews(_ context.Context, rows []securitymodel.ReviewEntity) error {
	m.attempts++
	if m.retrySuccess && m.attempts%2 == 0 {
		return nil
	}
	return errors.New("review storage unavailable")
}

func TestBoundedReviewQueueAndRetry(t *testing.T) {
	s, m := testService(t)
	faulty := &failingReviewStore{memoryStore: m}
	s.model = faulty
	s.ConfigureRisk(true, false, true)
	s.ConfigureReviewRetention(1)
	for range queueCapacity + 1 {
		s.risk.record(RiskEvent{At: time.Now().UTC(), Reasons: "edge_bot", RequestID: "client-id", TraceID: "client-trace"})
	}
	if state := s.risk.snapshot(); state.ReviewQueue != queueCapacity || state.ReviewDropped != 1 || faulty.attempts != 0 {
		t.Fatal(state, faulty.attempts)
	}
	if err := s.Flush(t.Context()); err == nil || faulty.attempts != 2 {
		t.Fatal(err, faulty.attempts)
	}
	state := s.risk.snapshot()
	if state.ReviewDropped != batchSize+1 || state.ReviewFailures != batchSize || state.ReviewQueue != queueCapacity-batchSize {
		t.Fatal(state)
	}
	faulty.retrySuccess = true
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	state = s.risk.snapshot()
	if state.ReviewDropped != batchSize+1 || state.ReviewFailures != queueCapacity || state.ReviewQueue != 0 {
		t.Fatal(state)
	}
}

func TestRefreshReusesIdenticalPolicyAndRetriesFailedVersion(t *testing.T) {
	s, m := testService(t)
	ctx := t.Context()
	before := s.engine.Snapshot().Config
	// 在内存配置源下，版本递增但规则相同，不应再次构建两套 CRS。
	allocs := testing.AllocsPerRun(2, func() {
		m.row.Version++
		if err := s.Refresh(ctx); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 100 || s.version != m.row.Version || !s.syncHealthy.Load() {
		t.Fatalf("同配置刷新分配 %.0f 次，运行版本 %d，配置版本 %d", allocs, s.version, m.row.Version)
	}
	m.row.Version++
	m.row.BodyLimit = waf.MaxBodyLimit + 1
	if err := s.Refresh(ctx); err == nil || s.version == m.row.Version || s.syncHealthy.Load() || s.engine.Snapshot().Config != before {
		t.Fatal("无效策略必须保留旧版本并报告失败")
	}
	m.row.BodyLimit = before.BodyLimit
	m.row.Enabled = false
	if err := s.Refresh(ctx); err != nil || s.version != m.row.Version || !s.syncHealthy.Load() || s.engine.Snapshot().Enabled {
		t.Fatalf("修正后重试同一版本未生效: %v", err)
	}
}
