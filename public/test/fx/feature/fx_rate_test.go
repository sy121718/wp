package feature

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	fxenums "go_wp/internal/module/fx/enums"
	fxservice "go_wp/internal/module/fx/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

type stubProvider struct {
	name string
	rate string
	err  error
}

func (p *stubProvider) Name() string { return p.name }
func (p *stubProvider) Fetch(context.Context, string, string) (string, error) {
	return p.rate, p.err
}

func newFXFixture(t *testing.T, provider fxcontract.RateProvider) (*fxservice.Service, *gorm.DB, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil, nil, ""
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "汇率测试工程"})
	if err != nil {
		t.Fatalf("建工程失败: %v", err)
	}
	_ = sysconfigservice.NewService(db, func() {})
	var syscfg = &stubConfig{}
	providers := []fxcontract.RateProvider{}
	if provider != nil {
		providers = append(providers, provider)
	}
	svc := fxservice.NewService(fxservice.Deps{DB: db, Projects: projects, SysConfig: syscfg, Providers: providers})
	return svc, db, project.ID
}

// stubConfig 让主币种固定为 CNY，避免依赖 sys_config 种子。
type stubConfig struct{}

func (s *stubConfig) GetGroup(context.Context, string) (*sysconfigdto.Group, error) {
	return &sysconfigdto.Group{Key: "trade", Data: map[string]any{"default_currency": "CNY"}}, nil
}

var _ = sysconfigservice.NewService

func TestRateMissingIsExplicitError(t *testing.T) {
	svc, _, pid := newFXFixture(t, nil)
	_, err := svc.RateAt(context.Background(), &fxcontract.RateAtReq{ProjectID: pid, Base: "USD", Quote: "CNY"})
	if !errors.Is(err, fxenums.Err(fxenums.ErrRateNotFound)) {
		t.Fatalf("缺汇率必须报 ErrRateNotFound（不得按 1 处理），实际 %v", err)
	}
}

// 追加式：新汇率不影响旧时刻取价（冻结口径）。
func TestRateAtUsesEffectiveSnapshot(t *testing.T) {
	svc, _, pid := newFXFixture(t, nil)
	ctx := context.Background()
	old, err := svc.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", Rate: "7",
		EffectiveAt: time.Now().Add(-48 * time.Hour).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("录旧汇率失败: %v", err)
	}
	if _, err := svc.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", Rate: "9",
	}); err != nil {
		t.Fatalf("录新汇率失败: %v", err)
	}
	// 取 36 小时前 → 应命中 7，而不是新录入的 9。
	got, err := svc.RateAt(ctx, &fxcontract.RateAtReq{
		ProjectID: pid, Base: "USD", Quote: "CNY",
		At: time.Now().Add(-36 * time.Hour).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("按生效时刻取价失败: %v", err)
	}
	if got.Rate != "7" || got.RateID != old.RateID {
		t.Fatalf("历史时刻应取到旧汇率 7（id=%d），实际 %s（id=%d）", old.RateID, got.Rate, got.RateID)
	}
	// 现在 → 取 9。
	now, err := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "USD", Quote: "CNY"})
	if err != nil || now.Rate != "9" {
		t.Fatalf("当前取价应为 9，实际 %v / %v", now, err)
	}
}

// 追加表触发器：直接 UPDATE / DELETE 被拒。
func TestCurrencyRatesRejectsUpdateDelete(t *testing.T) {
	svc, db, pid := newFXFixture(t, nil)
	if _, err := svc.AddManualRate(context.Background(), &fxcontract.AddManualRateReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", Rate: "7",
	}); err != nil {
		t.Fatalf("录汇率失败: %v", err)
	}
	if err := db.Exec("UPDATE currency_rates SET rate = 1").Error; err == nil {
		t.Fatalf("对 currency_rates 执行 UPDATE 应被触发器拒绝")
	}
	if err := db.Exec("DELETE FROM currency_rates").Error; err == nil {
		t.Fatalf("对 currency_rates 执行 DELETE 应被触发器拒绝")
	}
}

// 自动同步四场景。
func TestSyncIdempotentAndDeviationGuard(t *testing.T) {
	prov := &stubProvider{name: "ecb", rate: "7.10"}
	svc, _, pid := newFXFixture(t, prov)
	ctx := context.Background()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	if err := svc.SyncOnce(ctx, pid, day); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}
	// 同日再同步：幂等，不重复写入。
	if err := svc.SyncOnce(ctx, pid, day); err != nil {
		t.Fatalf("同日重复同步失败: %v", err)
	}
	logs, err := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{Status: fxenums.SyncStatusOK})
	if err != nil {
		t.Fatalf("读同步日志失败: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("同日重复同步应只记一条 ok 日志，实际 %d", len(logs))
	}

	// 次日大幅偏离 → 暂不入表，转待确认。
	prov.rate = "15.00"
	nextDay := day.AddDate(0, 0, 1)
	if err := svc.SyncOnce(ctx, pid, nextDay); err != nil {
		t.Fatalf("次日同步失败: %v", err)
	}
	pending, _ := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{Status: fxenums.SyncStatusPendingReview})
	if len(pending) != 1 {
		t.Fatalf("偏离超阈值应产生一条待确认，实际 %d", len(pending))
	}
	// 当前取价仍是 7.10（未入表）。
	if got, _ := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "CNY", Quote: "USD"}); got != nil {
		_ = got
	}
	cur, err := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "CNY", Quote: "USD"})
	if err != nil {
		t.Fatalf("取价失败: %v", err)
	}
	if cur.Rate != "7.1" {
		t.Fatalf("偏离未确认前应仍是 7.1，实际 %s", cur.Rate)
	}

	// 人工确认 → 入表。
	if err := svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{
		ProjectID: pid, LogID: pending[0].ID, Approve: true, OperatorName: "张三",
	}); err != nil {
		t.Fatalf("确认待确认汇率失败: %v", err)
	}
	latest, err := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "CNY", Quote: "USD"})
	if err != nil || latest.Rate != "15" {
		t.Fatalf("确认后应生效 15，实际 %v / %v", latest, err)
	}
}

// 提供方失败：写 failed 日志，沿用旧汇率。
func TestSyncProviderFailureKeepsOldRate(t *testing.T) {
	prov := &stubProvider{name: "ecb", rate: "7.10"}
	svc, _, pid := newFXFixture(t, prov)
	ctx := context.Background()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := svc.SyncOnce(ctx, pid, day); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}
	prov.err = errors.New("upstream down")
	if err := svc.SyncOnce(ctx, pid, day.AddDate(0, 0, 1)); err == nil {
		t.Fatalf("提供方失败应返回错误")
	}
	failed, _ := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{Status: fxenums.SyncStatusFailed})
	if len(failed) != 1 {
		t.Fatalf("应记一条 failed 日志，实际 %d", len(failed))
	}
	cur, err := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "CNY", Quote: "USD"})
	if err != nil || cur.Rate != "7.1" {
		t.Fatalf("提供方失败后应沿用 7.1，实际 %v / %v", cur, err)
	}
}

// 待确认只能被处理一次：重复确认被拒，且处理后不再出现在待办区。
func TestResolvePendingIsIdempotent(t *testing.T) {
	prov := &stubProvider{name: "ecb", rate: "7.10"}
	svc, _, pid := newFXFixture(t, prov)
	ctx := context.Background()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := svc.SyncOnce(ctx, pid, day); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}
	prov.rate = "15.00"
	if err := svc.SyncOnce(ctx, pid, day.AddDate(0, 0, 1)); err != nil {
		t.Fatalf("次日同步失败: %v", err)
	}
	pending, _ := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{ProjectID: pid, Status: fxenums.SyncStatusPendingReview})
	if len(pending) != 1 {
		t.Fatalf("应有 1 条待确认，实际 %d", len(pending))
	}
	id := pending[0].ID
	if err := svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{ProjectID: pid, LogID: id, Approve: true, OperatorName: "张三"}); err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}
	// 第二次确认必须被拒（唯一约束 + 前置检查）。
	if err := svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{ProjectID: pid, LogID: id, Approve: true, OperatorName: "李四"}); err == nil {
		t.Fatalf("重复确认应被拒绝")
	}
	// 待办区不再显示已处理的待确认。
	again, _ := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{ProjectID: pid, Status: fxenums.SyncStatusPendingReview})
	if len(again) != 0 {
		t.Fatalf("已处理的待确认不应出现在待办区，实际 %d", len(again))
	}
}

func TestResolvePendingConcurrentApprovalAndIgnore(t *testing.T) {
	prov := &stubProvider{name: "ecb", rate: "7.10"}
	svc, db, pid := newFXFixture(t, prov)
	ctx := t.Context()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := svc.SyncOnce(ctx, pid, day); err != nil {
		t.Fatal(err)
	}
	prov.rate = "15.00"
	if err := svc.SyncOnce(ctx, pid, day.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	req := &fxcontract.ListSyncLogsReq{ProjectID: pid, Status: fxenums.SyncStatusPendingReview}
	pending, err := svc.ListSyncLogs(ctx, req)
	if err != nil || len(pending) != 1 || !pending[0].CanResolve {
		t.Fatalf("待确认日志资格错误：%v %v", pending, err)
	}
	id := pending[0].ID
	start := make(chan struct{})
	results := make(chan error, 4)
	for i := range 4 {
		go func() {
			<-start
			results <- svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{ProjectID: pid, LogID: id, Approve: i%2 == 0, OperatorName: "管理员"})
		}()
	}
	close(start)
	success := 0
	for range 4 {
		if err := <-results; err == nil {
			success++
		} else if !errors.Is(err, fxenums.Err(fxenums.ErrSyncFailed)) {
			t.Errorf("意外错误 %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("并发处理成功 %d 次", success)
	}
	logs, err := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{ProjectID: pid})
	if err != nil || len(logs) != 2 {
		t.Fatalf("处理后应仅有初次同步和结果行 %v %v", logs, err)
	}
	wantRates := int64(1)
	for _, log := range logs {
		if log.CanResolve || log.ID == id {
			t.Errorf("处理后仍有可操作日志 %+v", log)
		}
		if log.Status == fxenums.SyncStatusApproved {
			wantRates++
		}
	}
	var count int64
	if err := db.Table("currency_rates").Where("base_code = ? AND quote_code = ?", "CNY", "USD").Count(&count).Error; err != nil || count != wantRates {
		t.Fatalf("汇率行 %d，预期 %d：%v", count, wantRates, err)
	}
}
