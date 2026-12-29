package feature

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	securitydto "go_wp/internal/module/security/dto"
	securitymodel "go_wp/internal/module/security/model"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/waf"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

type securityAdmin bool

func (a securityAdmin) IsSuperAdmin(context.Context, uint64) (bool, error) { return bool(a), nil }

func TestSecurityPersistencePolicyAndEventQueries(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	svc := securityservice.NewService(db, engine, securityAdmin(true), nil, "observe", nil)
	if err := svc.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	initial, err := svc.Events(ctx, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !initial.Settings.Enabled || initial.Settings.ParanoiaLevel != 1 || initial.Settings.BodyLimit != 1<<20 {
		t.Fatal("出厂策略不是默认观察配置")
	}
	req := &securitydto.SettingsReq{Version: initial.Settings.Version, Enabled: true, BodyLimit: waf.MinBodyLimit, ParanoiaLevel: 2}
	if err := svc.SaveSettings(ctx, 1, req); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveSettings(ctx, 1, req); err == nil {
		t.Fatal("旧版本写入未拒绝")
	}
	secondEngine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	second := securityservice.NewService(db, secondEngine, securityAdmin(true), nil, "observe", nil)
	if err := second.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if secondEngine.Snapshot().Config != engine.Snapshot().Config {
		t.Fatal("其他实例没有读取持久化策略")
	}
	denied := securityservice.NewService(db, engine, securityAdmin(false), nil, "observe", nil)
	if _, err := denied.Events(ctx, 2, nil); err == nil {
		t.Fatal("普通管理员可读取全局事件")
	}
	if err := denied.SaveSettings(ctx, 2, req); err == nil {
		t.Fatal("普通管理员可修改全局策略")
	}
	for i := 0; i < 25; i++ {
		svc.Record(waf.Result{Metadata: waf.Metadata{RequestID: "request-safe", Route: "/api/items/{id}", ClientIP: "127.0.0.1"}, Method: "POST", Time: time.Now().UTC(), BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 942100, Severity: 2}}})
	}
	svc.Record(waf.Result{Metadata: waf.Metadata{RequestID: "meta-safe", Route: "__unmatched__", ClientIP: "127.0.0.1"}, Method: "GET", BodyInspection: waf.BodyInspectionMetadataLimit})
	if err := svc.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	report, err := svc.Events(ctx, 1, &securitydto.EventQuery{Page: "999", Limit: "10", RuleID: 942100, RequestID: "request-safe"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Events.Total != 25 || report.Events.Page != 3 || len(report.Events.Items) != 5 {
		t.Fatalf("筛选/有效分页错误: %+v", report.Events.PageFacts)
	}
	for _, event := range report.Events.Items {
		if event.ID == "" || event.Route != "/api/items/{id}" || len(event.Matches) != 1 {
			t.Fatalf("事件事实错误: %+v", event)
		}
	}
	meta, err := svc.Events(ctx, 1, &securitydto.EventQuery{Coverage: waf.BodyInspectionMetadataLimit})
	if err != nil {
		t.Fatal(err)
	}
	if meta.Events.Total != 1 {
		t.Fatal("元信息超限覆盖未持久化")
	}
	model := securitymodel.New(db)
	old := securitymodel.EventEntity{ID: uuid.NewString(), RequestID: "old", Route: "/old", Method: "POST", BodyInspection: waf.BodyInspectionMultipart, Matches: []waf.Match{}, CreateTime: time.Now().Add(-8 * 24 * time.Hour), UpdateTime: time.Now()}
	if err := model.CreateBatch(ctx, []securitymodel.EventEntity{old}); err != nil {
		t.Fatal(err)
	}
	if err := model.DeleteExpired(ctx, time.Now().Add(-7*24*time.Hour), 100000, 128); err != nil {
		t.Fatal(err)
	}
	n, err := model.Count(ctx, securitymodel.EventFilter{RequestID: "old"})
	if err != nil || n != 0 {
		t.Fatalf("过期事件未清理: n=%d err=%v", n, err)
	}
	if err := model.DeleteExpired(ctx, time.Now().Add(-7*24*time.Hour), 3, 128); err != nil {
		t.Fatal(err)
	}
	n, err = model.Count(ctx, securitymodel.EventFilter{})
	if err != nil || n != 3 {
		t.Fatalf("数量水位未生效: n=%d err=%v", n, err)
	}
}

func TestSecurityStatisticsUsePersistedEventsAndUTCBoundaries(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	svc := securityservice.NewService(db, engine, securityAdmin(true), nil, "observe", nil)
	if err := svc.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	readStatistics := func(query *securitydto.StatisticsQuery) *securityservice.Statistics {
		t.Helper()
		state, err := svc.Overview(ctx, 1, query)
		if err != nil {
			t.Fatal(err)
		}
		if state.Statistics == nil || state.Events != nil {
			t.Fatal("统计页应返回汇总，且不加载事件分页")
		}
		return state.Statistics
	}
	initial := readStatistics(nil)
	if initial.Period.Events != 0 || len(initial.Trend) != 7 {
		t.Fatal("空库没有连续零日")
	}
	from := initial.From
	today := time.Date(initial.AsOf.Year(), initial.AsOf.Month(), initial.AsOf.Day(), 0, 0, 0, 0, time.UTC)
	makeEvent := func(at time.Time, route, ip, country, coverage string, failed bool, matches ...waf.Match) securitymodel.EventEntity {
		return securitymodel.EventEntity{ID: uuid.NewString(), RequestID: uuid.NewString(), Route: route, Method: "POST", ClientIP: ip, CountryCode: country, BodyInspection: coverage, InspectionError: failed, Matches: append([]waf.Match{}, matches...), CreateTime: at, UpdateTime: at}
	}
	a := waf.Match{ID: 942100, Severity: 2}
	b := waf.Match{ID: 941100, Severity: 2}
	rows := []securitymodel.EventEntity{
		makeEvent(from.Add(-time.Microsecond), "/outside", "198.51.100.9", "FR", waf.BodyInspectionFull, false, a),
		makeEvent(from, "/api/editor", "198.51.100.1", "CN", waf.BodyInspectionFull, false, a, b),
		makeEvent(today.AddDate(0, 0, -3), "/api/upload", "198.51.100.2", "US", waf.BodyInspectionMultipart, false),
		makeEvent(today.Add(time.Microsecond), "/api/editor", "198.51.100.1", "CN", waf.BodyInspectionFull, false, a, a),
		makeEvent(today.Add(2*time.Microsecond), "/api/meta", "198.51.100.2", "US", waf.BodyInspectionMetadataLimit, false, b),
		makeEvent(today.Add(3*time.Microsecond), "/api/error", "198.51.100.3", "", waf.BodyInspectionReadError, true),
		makeEvent(today.AddDate(0, 0, 1), "/future", "198.51.100.9", "FR", waf.BodyInspectionFull, false, a),
	}
	model := securitymodel.New(db)
	if err := model.CreateBatch(ctx, rows); err != nil {
		t.Fatal(err)
	}
	stats := readStatistics(&securitydto.StatisticsQuery{Range: "7d"})
	want := securityservice.Counts{Events: 5, MatchedEvents: 3, LimitedEvents: 3, ErrorEvents: 1, RuleMatches: 5, UnlocatedEvents: 1}
	if stats.Period != want {
		t.Fatalf("期间统计重复计请求或越界: got=%+v want=%+v", stats.Period, want)
	}
	wantToday := securityservice.Counts{Events: 3, MatchedEvents: 2, LimitedEvents: 2, ErrorEvents: 1, RuleMatches: 3, UnlocatedEvents: 1}
	if stats.Today != wantToday {
		t.Fatalf("今日统计错误: %+v", stats.Today)
	}
	if len(stats.Trend) != 7 || stats.Trend[0].Events != 1 || stats.Trend[3].Events != 1 || stats.Trend[6].Events != 3 {
		t.Fatalf("每日趋势错误: %+v", stats.Trend)
	}
	for _, i := range []int{1, 2, 4, 5} {
		if stats.Trend[i].Events != 0 {
			t.Fatal("空日期没有补零")
		}
	}
	if len(stats.TopRules) != 2 || stats.TopRules[0].RuleID != 942100 || stats.TopRules[0].Events != 2 || stats.TopRules[0].Matches != 3 || stats.TopRules[1].Matches != 2 {
		t.Fatalf("规则事件数与规则命中次数未区分: %+v", stats.TopRules)
	}
	if len(stats.TopIPs) != 3 || stats.TopIPs[0].Value != "198.51.100.1" || stats.TopIPs[0].Events != 2 || stats.TopRoutes[0].Value != "/api/editor" || stats.TopRoutes[0].Events != 2 {
		t.Fatalf("IP或路由Top错误: %+v %+v", stats.TopIPs, stats.TopRoutes)
	}
	if stats.TopCoverage[0].Value != waf.BodyInspectionFull || stats.TopCoverage[0].Events != 2 {
		t.Fatalf("覆盖范围聚合错误: %+v", stats.TopCoverage)
	}
	if len(stats.Countries) != 2 || stats.Countries[0].CountryCode != "CN" || stats.Countries[0].Events != 2 || stats.Countries[1].CountryCode != "US" || stats.Countries[1].Events != 2 || stats.UnlocatedEvents != 1 {
		t.Fatalf("地图国家或未知值口径错误: %+v unknown=%d", stats.Countries, stats.UnlocatedEvents)
	}
	onlyToday := readStatistics(&securitydto.StatisticsQuery{Range: "today"})
	if onlyToday.Period != wantToday || len(onlyToday.Trend) != 1 || !onlyToday.From.Equal(today) {
		t.Fatalf("今日范围边界错误: %+v", onlyToday)
	}
	denied := securityservice.NewService(db, engine, securityAdmin(false), nil, "observe", nil)
	if _, err := denied.Overview(ctx, 2, nil); err == nil {
		t.Fatal("普通管理员可读全局统计")
	}
	if _, err := denied.State(ctx, 2); err == nil {
		t.Fatal("普通管理员可读全局状态")
	}
	more := make([]securitymodel.EventEntity, 0, 15)
	for i := 0; i < 15; i++ {
		more = append(more, makeEvent(today.Add(time.Microsecond), "/api/additional", "203.0.113."+strconv.Itoa(i+1), "US", waf.BodyInspectionMultipart, false))
	}
	if err := model.CreateBatch(ctx, more); err != nil {
		t.Fatal(err)
	}
	complete := readStatistics(nil)
	if complete.Period.Events != 20 || len(complete.TopIPs) != 10 || len(complete.Countries) != 2 || complete.Countries[0].Events != 17 {
		t.Fatalf("Top上限截断总量或国家汇总: %+v", complete)
	}
	// 首条汇总 SQL 已执行后在另一连接提交旧事件时间的记录，后续聚合仍须共享旧快照。
	var inserted atomic.Bool
	const callback = "security_test_concurrent_event"
	if err := db.Callback().Row().After("gorm:row").Register(callback, func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "today_events") && inserted.CompareAndSwap(false, true) {
			row := makeEvent(today.Add(time.Microsecond), "/api/concurrent", "198.51.100.100", "US", waf.BodyInspectionMultipart, false)
			if err := model.CreateBatch(ctx, []securitymodel.EventEntity{row}); err != nil {
				tx.AddError(err)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Row().Remove(callback) })
	snapshot := readStatistics(nil)
	if !inserted.Load() {
		t.Fatal("没有在聚合查询之间执行并发提交")
	}
	var trendEvents, countryEvents int64
	for _, row := range snapshot.Trend {
		trendEvents += row.Events
	}
	for _, row := range snapshot.Countries {
		countryEvents += row.Events
	}
	if snapshot.Period.Events != 20 || trendEvents != 20 || countryEvents+snapshot.UnlocatedEvents != 20 {
		t.Fatalf("同次统计没有共享只读快照: total=%d trend=%d countries+unknown=%d", snapshot.Period.Events, trendEvents, countryEvents+snapshot.UnlocatedEvents)
	}
	next := readStatistics(nil)
	if next.Period.Events != 21 {
		t.Fatal("后续快照没有读到新提交记录")
	}
}

func TestSecurityRetentionDeleteIsAtomic(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	m := securitymodel.New(db)
	now := time.Now().UTC()
	old, overflow, keep := uuid.NewString(), uuid.NewString(), uuid.NewString()
	rows := []securitymodel.EventEntity{{ID: old, RequestID: "expired", Route: "/safe", Method: "GET", BodyInspection: waf.BodyInspectionNone, Matches: []waf.Match{}, CreateTime: now.Add(-8 * 24 * time.Hour), UpdateTime: now}, {ID: overflow, RequestID: "overflow", Route: "/safe", Method: "GET", BodyInspection: waf.BodyInspectionNone, Matches: []waf.Match{}, CreateTime: now.Add(-3 * 24 * time.Hour), UpdateTime: now}, {ID: keep, RequestID: "keep", Route: "/safe", Method: "GET", BodyInspection: waf.BodyInspectionNone, Matches: []waf.Match{}, CreateTime: now, UpdateTime: now}}
	if err := m.CreateBatch(ctx, rows); err != nil {
		t.Fatal(err)
	}
	// 第一组过期删除可成功，第二组数量水位删除受外键拒绝；两组必须共同回滚。
	if err := db.Exec(`CREATE TABLE isolated_security_retention_guard(event_id uuid REFERENCES sys_security_events(id) ON DELETE RESTRICT)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO isolated_security_retention_guard(event_id)VALUES(?)`, overflow).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteExpired(ctx, now.Add(-7*24*time.Hour), 1, 10); err == nil {
		t.Fatal("保留清理故障被吞")
	}
	var count int64
	if err := db.Model(&securitymodel.EventEntity{}).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("数量删除失败后过期删除未回滚: count=%d err=%v", count, err)
	}
	if err := db.Exec(`DROP TABLE isolated_security_retention_guard`).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteExpired(ctx, now.Add(-7*24*time.Hour), 1, 10); err != nil {
		t.Fatal(err)
	}
	var retained []securitymodel.EventEntity
	if err := db.Find(&retained).Error; err != nil || len(retained) != 1 || retained[0].ID != keep {
		t.Fatalf("时间与数量保留口径错误: %+v %v", retained, err)
	}
}
