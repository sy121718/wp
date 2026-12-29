package feature

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestRollupMergedLevelsAndAtomicReplacement(t *testing.T) {
	f := newAnalyticsFixture(t)
	ctx := t.Context()
	m := analyticsmodel.NewModel(f.db)
	other, err := projectservice.NewService(f.db).Create(ctx, &projectdto.CreateReq{Name: "其他工程"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	day := utcDay(time.Now()).AddDate(0, 0, -2)
	end := day.AddDate(0, 0, 1)
	// 其他工程站点和已删除站点的遗留明细也只能计入工程总数。
	seedSiteView(t, f, f.siteID, "/same", "seen", "", "desktop", "", day)
	seedSiteView(t, f, f.siteID, "/same", "", "", "desktop", "", day.Add(time.Hour))
	seedSiteView(t, f, foreign.ID, "/foreign", "seen", "", "desktop", "", day.Add(2*time.Hour))
	seedSiteView(t, f, uuid.NewString(), "/gone", "other", "", "desktop", "", day.Add(3*time.Hour))
	seedView(t, f, "/same", "seen", day.Add(4*time.Hour))
	var grouped int
	if err := f.db.Callback().Row().After("gorm:row").Register("test:daily_groups", func(db *gorm.DB) {
		if strings.Contains(db.Statement.SQL.String(), "GROUPING SETS") {
			grouped++
		}
	}); err != nil {
		t.Fatal(err)
	}
	recalc := func(sites ...string) error {
		return m.RollupDay(ctx, f.projectID, sites, day, day, end)
	}
	if err := recalc(f.siteID); err != nil {
		t.Fatal(err)
	}
	if grouped != 1 {
		t.Fatalf("单日应一次完成四类聚合，实际 %d 次", grouped)
	}
	read := func(date time.Time) []analyticsmodel.DailyStatEntity {
		t.Helper()
		var rows []analyticsmodel.DailyStatEntity
		if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
			return tx.Where("project_id = ? AND day = ?", f.projectID, dayStr(date)).Order("site_id NULLS FIRST, scope, path").Find(&rows).Error
		}); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	first := read(day)
	if len(first) != 6 || first[0].SiteID != nil || first[0].Scope != "all" || first[0].Path != "" || first[0].Views != 5 || first[0].Visitors != 2 {
		t.Fatalf("工程汇总错误 %+v", first)
	}
	for _, row := range first[4:] {
		if row.SiteID == nil || *row.SiteID != f.siteID || row.Views != 2 || row.Visitors != 1 || row.RolledAt != first[0].RolledAt {
			t.Fatalf("站点及路径汇总错误 %+v", row)
		}
	}
	paths, err := f.svc.PathViews(ctx, &analyticsdto.PathViewsReq{ProjectID: f.projectID, Paths: []string{"/same"}, From: dayStr(day), To: dayStr(day)})
	if err != nil || paths.Paths["/same"].Views != 3 || paths.Paths["/same"].Visitors != 1 {
		t.Fatalf("工程路径不得重复加上站点 PV/UV %+v %v", paths, err)
	}
	if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Create(&first[0]).Error
	}); !database.IsUniqueViolation(err) {
		t.Fatalf("工程汇总的空站点键应受唯一约束 %v", err)
	}
	// 故意让不属于该工程的站点通过候选集合，验证复合外键拦截和整日回滚。
	if err := recalc(f.siteID, foreign.ID); !database.IsForeignKeyViolation(err) {
		t.Fatalf("跨工程站点应被复合外键拒绝 %v", err)
	}
	if after := read(day); !reflect.DeepEqual(first, after) {
		t.Fatalf("重算失败后日报被修改 %+v", after)
	}
	if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND path = ?", f.projectID, "/gone").Delete(&analyticsmodel.PageViewEntity{}).Error
	}); err != nil {
		t.Fatal(err)
	}
	if err := recalc(); err != nil {
		t.Fatal(err)
	}
	if after := read(day); len(after) != 3 || after[0].Views != 4 || after[0].Visitors != 1 || after[1].Path != "/foreign" || after[2].Path != "/same" {
		t.Fatalf("重算应清理不再存在的站点分组和路径 %+v", after)
	}
	if err := m.RollupDay(ctx, f.projectID, []string{f.siteID}, end, end, end.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if empty := read(end); len(empty) != 1 || empty[0].SiteID != nil || empty[0].Scope != "all" || empty[0].Views != 0 || empty[0].Visitors != 0 {
		t.Fatalf("空日只应有工程零值总计 %+v", empty)
	}
}

func TestRollupConcurrentReplacement(t *testing.T) {
	f := newAnalyticsFixture(t)
	ctx := t.Context()
	m := analyticsmodel.NewModel(f.db)
	day := utcDay(time.Now()).AddDate(0, 0, -1)
	end := day.AddDate(0, 0, 1)
	// 每次都需要分批落库，两个任务竞争首次汇总时尚无可以加锁的日报行。
	views := make([]*analyticsmodel.PageViewEntity, 501)
	for i := range views {
		views[i] = &analyticsmodel.PageViewEntity{
			ProjectID: f.projectID, SiteID: &f.siteID, ViewedAt: day, VisitorHash: "same", Path: fmt.Sprintf("/path/%d", i),
		}
	}
	if err := m.InsertBatch(ctx, views); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- m.RollupDay(ctx, f.projectID, []string{f.siteID}, day, day, end)
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Errorf("并发重算失败 %v", err)
		}
	}
	for _, siteID := range []string{"", f.siteID} {
		rows, err := m.RollupByDay(ctx, f.projectID, siteID, day, end)
		if err != nil || len(rows) != 1 || rows[0].Views != 501 || rows[0].Visitors != 1 {
			t.Fatalf("并发重算日报异常 %q %+v %v", siteID, rows, err)
		}
		count, err := m.RollupPathTotal(ctx, f.projectID, siteID, day, end)
		if err != nil || count != 501 {
			t.Fatalf("并发重算路径数异常 %q %d %v", siteID, count, err)
		}
	}
}

func TestRollupSiteCoverageAndExpiredDetails(t *testing.T) {
	f := newAnalyticsFixture(t)
	ctx := t.Context()
	m := analyticsmodel.NewModel(f.db)
	first := utcDay(time.Now()).AddDate(0, 0, -4)
	gap := first.AddDate(0, 0, 1)
	last := gap.AddDate(0, 0, 1)
	seed := func(at time.Time) { seedSiteView(t, f, f.siteID, "/main", "v", "", "mobile", "", at) }
	seed(first)
	seed(last)
	seedView(t, f, "/project", "outside", gap)
	roll := func(day time.Time, sites ...string) {
		t.Helper()
		if err := m.RollupDay(ctx, f.projectID, sites, day, day, day.AddDate(0, 0, 1)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(from, to time.Time, source string, pv, uv int64) {
		t.Helper()
		out, err := f.svc.Summary(ctx, &analyticsdto.SummaryReq{ProjectID: f.projectID, SiteID: f.siteID, From: dayStr(from), To: dayStr(to)})
		if err != nil || out.Source != source || out.Total != pv || out.Visitors != uv {
			t.Fatalf("站点窗口 %s 至 %s 期望 %s PV=%d UV=%d，实际 %+v %v", dayStr(from), dayStr(to), source, pv, uv, out, err)
		}
	}
	// 历史工程已统计、站点未统计时，仍有明细就从明细去重。
	roll(first)
	roll(gap)
	roll(last)
	check(first, last, analyticsdto.SourceDetail, 2, 1)
	roll(first, f.siteID)
	check(first, last, analyticsdto.SourceDetail, 2, 1)
	roll(last, f.siteID)
	check(first, last, analyticsdto.SourceSummary, 2, 1)
	// 原为空日的站点有迟到访问，不再视为已覆盖。
	seed(gap.Add(time.Hour))
	check(first, last, analyticsdto.SourceDetail, 3, 1)
	if err := rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND site_id = ? AND viewed_at < ?", f.projectID, f.siteID, last).Delete(&analyticsmodel.PageViewEntity{}).Error
	}); err != nil {
		t.Fatal(err)
	}
	// 只清理本站较早的明细，其他访问仍在。空日不能导致首日的历史报表丢失。
	check(first, last, analyticsdto.SourceSummary, 2, 2)
	if days, err := m.CountExpiredDetailDays(ctx, f.projectID, first, last.AddDate(0, 0, 1)); err != nil || days != 1 {
		t.Fatalf("工程过期天数不应与站点重复计数 %d %v", days, err)
	}
}

func TestRollupForcedRLSAndUTCDay(t *testing.T) {
	f := newAnalyticsFixture(t)
	ctx := t.Context()
	other := uuid.NewString()
	support.SeedProjectRow(t, f.db, other, "日报隔离工程")
	day := utcDay(time.Now()).AddDate(0, 0, -2)
	end := day.AddDate(0, 0, 1)
	for _, at := range []time.Time{day.Add(-time.Second), day, end.Add(-time.Second), end} {
		seedSiteView(t, f, f.siteID, "/utc", "visitor", "", "mobile", "", at)
	}
	tx := f.db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer func() {
		if err := tx.Rollback().Error; err != nil {
			t.Error(err)
		}
	}()
	// 角色和授权仅在未提交的隔离库事务中有效。
	bypass, err := rls.BypassedRole(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if bypass {
		role := "daily_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		for _, q := range []string{
			"CREATE ROLE " + role + " NOLOGIN NOSUPERUSER NOBYPASSRLS",
			"GRANT USAGE ON SCHEMA public TO " + role,
			"GRANT SELECT ON page_views TO " + role,
			"GRANT SELECT, INSERT, DELETE ON page_views_daily TO " + role,
			"SET LOCAL ROLE " + role,
		} {
			if err := tx.Exec(q).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if bypass, err := rls.BypassedRole(ctx, tx); err != nil || bypass {
		t.Fatalf("需非绕过 RLS 的角色 %v %v", bypass, err)
	}
	if err := tx.Exec("SET LOCAL TIME ZONE 'America/Los_Angeles'").Error; err != nil {
		t.Fatal(err)
	}
	var forced int64
	if err := tx.Table("pg_class").Where("oid = 'public.page_views_daily'::regclass AND relrowsecurity AND relforcerowsecurity").Count(&forced).Error; err != nil || forced != 1 {
		t.Fatalf("日报未强制 RLS %d %v", forced, err)
	}
	m := analyticsmodel.NewModel(tx)
	for range 2 {
		if err := m.RollupDay(ctx, f.projectID, []string{f.siteID}, day, day, end); err != nil {
			t.Fatal(err)
		}
	}
	for _, siteID := range []string{"", f.siteID} {
		pv, uv, expired, err := m.RollupTotals(ctx, f.projectID, siteID, day, end)
		if err != nil || pv != 2 || uv != 1 || expired != 0 {
			t.Fatalf("UTC 边界错误 %q %d %d %d %v", siteID, pv, uv, expired, err)
		}
	}
	for project, want := range map[string]int64{f.projectID: 4, other: 0} {
		var n int64
		if err := rls.InProjectScope(ctx, tx, project, func(db *gorm.DB) error {
			return db.Model(&analyticsmodel.DailyStatEntity{}).Where("day = ?", dayStr(day)).Count(&n).Error
		}); err != nil || n != want {
			t.Fatalf("工程 %s 可见 %d 行，期望 %d，错误 %v", project, n, want, err)
		}
	}
}
