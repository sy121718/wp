package feature

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	fxenums "go_wp/internal/module/fx/enums"
	fxmodel "go_wp/internal/module/fx/model"
	"go_wp/pkg/rls"
)

func TestFXStaleAlertDaysZeroAndUpperBound(t *testing.T) {
	svc, _, pid := newFXFixture(t, &stubProvider{name: "ecb", rate: "7.10"})
	ctx := context.Background()

	// StaleAlertDays == 0 表示关闭过期告警，即使汇率很旧也不得误判过期或阻断。
	if _, err := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
		ProjectID: pid, AutoSyncEnabled: true, Provider: "ecb",
		DeviationThresholdPct: 20, StaleAlertDays: 0, BlockOnStale: true,
	}); err != nil {
		t.Fatalf("保存 StaleAlertDays=0 失败: %v", err)
	}
	if _, err := svc.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", Rate: "7.2",
		EffectiveAt: time.Now().UTC().Add(-365 * 24 * time.Hour).Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("录入旧汇率失败: %v", err)
	}
	got, err := svc.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: pid, Base: "USD", Quote: "CNY"})
	if err != nil {
		t.Fatalf("StaleAlertDays=0 时不应阻断汇率，实际报错: %v", err)
	}
	if got.StaleWarning {
		t.Fatalf("StaleAlertDays=0 时 StaleWarning 应为 false")
	}

	// 超上限（> 3650）必须被前置拒绝，防止 time.Duration 溢出。
	if _, err := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
		ProjectID: pid, AutoSyncEnabled: true, Provider: "ecb",
		DeviationThresholdPct: 20, StaleAlertDays: 100000, BlockOnStale: true,
	}); err == nil || err.Error() != fxenums.ErrRateInvalid {
		t.Fatalf("StaleAlertDays 超上限应返回 ErrRateInvalid，实际: %v", err)
	}
}

func TestFXSyncOnceDedupPendingReviewSameDay(t *testing.T) {
	prov := &stubProvider{name: "ecb", rate: "7.10"}
	svc, _, pid := newFXFixture(t, prov)
	ctx := context.Background()
	day1 := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if err := svc.SyncOnce(ctx, pid, day1); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}

	// 次日偏离超阈值：连续调用两次 SyncOnce，同日只应产生 1 条 pending_review。
	prov.rate = "15.00"
	day2 := day1.AddDate(0, 0, 1)
	if err := svc.SyncOnce(ctx, pid, day2); err != nil {
		t.Fatalf("第 1 次偏离同步失败: %v", err)
	}
	if err := svc.SyncOnce(ctx, pid, day2); err != nil {
		t.Fatalf("第 2 次偏离同步失败: %v", err)
	}
	pending, err := svc.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{ProjectID: pid, Status: fxenums.SyncStatusPendingReview})
	if err != nil {
		t.Fatalf("查询待确认日志失败: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("同日偏离重复同步只应产生 1 条 pending_review，实际 %d", len(pending))
	}
}

func TestFXResolvePendingRejectsEmptyProjectIDAndReadsScopedLog(t *testing.T) {
	svc, db, pid := newFXFixture(t, &stubProvider{name: "ecb", rate: "7.10"})
	ctx := context.Background()

	logID := uuid.NewString()
	rate := "7.50"
	prev := "7.10"
	dev := "5.63"
	day := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	m := fxmodel.NewModel(db)
	if err := rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
		return m.InsertSyncLogTx(ctx, tx, &fxmodel.SyncLogEntity{
			ID: logID, ProjectID: &pid, BaseCode: "CNY", QuoteCode: "USD",
			Rate: &rate, PreviousRate: &prev, DeviationPct: &dev,
			Source: fxenums.SourceAuto, SyncDay: day, Status: fxenums.SyncStatusPendingReview,
			Message: "scoped pending", CreateTime: time.Now().UTC(),
		})
	}); err != nil {
		t.Fatalf("插入工程级待确认日志失败: %v", err)
	}

	// 空 projectId 不得绕过归属校验。
	if err := svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{
		ProjectID: "", LogID: logID, Approve: true, OperatorName: "攻击者",
	}); err == nil {
		t.Fatal("空 projectId 不得审批工程级日志")
	}

	// 携带正确 projectId 应能在 RLS 上下文中读到并正常审批。
	if err := svc.ResolvePending(ctx, &fxcontract.ResolvePendingReq{
		ProjectID: pid, LogID: logID, Approve: true, OperatorName: "管理员",
	}); err != nil {
		t.Fatalf("正确工程 ID 应成功审批工程级日志，实际: %v", err)
	}
}

func TestFXSaveSettingsValidatesProviderAndConcurrentFirstSave(t *testing.T) {
	svc, _, pid := newFXFixture(t, &stubProvider{name: "ecb", rate: "7.10"})
	ctx := context.Background()

	// 未注册的 provider 必须拒绝。
	if _, err := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
		ProjectID: pid, AutoSyncEnabled: true, Provider: "unregistered",
		DeviationThresholdPct: 20, StaleAlertDays: 3,
	}); err == nil || err.Error() != fxenums.ErrCodeInvalid {
		t.Fatalf("未注册 provider 应返回 ErrCodeInvalid，实际: %v", err)
	}

	// 并发首次保存不得触发唯一冲突 500。
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
				ProjectID: pid, AutoSyncEnabled: true, Provider: "ecb",
				DeviationThresholdPct: 20 + i, StaleAlertDays: 3,
				OperatorID: "1", OperatorName: "并发测试",
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发首次保存 fx_settings 不应报错: %v", err)
	}
}

func TestFXRateAtRejectsInvalidAtAndUsesQueryTimeForStale(t *testing.T) {
	svc, _, pid := newFXFixture(t, &stubProvider{name: "ecb", rate: "7.10"})
	ctx := context.Background()

	// 非法 req.At 必须明确报错。
	if _, err := svc.RateAt(ctx, &fxcontract.RateAtReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", At: "not-a-timestamp",
	}); err == nil || err.Error() != fxenums.ErrCodeInvalid {
		t.Fatalf("非法 At 应返回 ErrCodeInvalid，实际: %v", err)
	}

	// 历史查价按目标时刻 at 判断是否过期，而非 time.Since。
	if _, err := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
		ProjectID: pid, AutoSyncEnabled: true, Provider: "ecb",
		DeviationThresholdPct: 20, StaleAlertDays: 3, BlockOnStale: true,
	}); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	eff := time.Now().UTC().Add(-30 * 24 * time.Hour)
	if _, err := svc.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: pid, Base: "USD", Quote: "CNY", Rate: "7.3",
		EffectiveAt: eff.Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("录入历史汇率失败: %v", err)
	}
	// 查询 eff+1h 时，该汇率在当时仅生效 1 小时，远未超过 3 天，不应被判过期阻断。
	got, err := svc.RateAt(ctx, &fxcontract.RateAtReq{
		ProjectID: pid, Base: "USD", Quote: "CNY",
		At: eff.Add(time.Hour).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("历史时刻查价不应被当前时刻误判过期: %v", err)
	}
	if got.StaleWarning {
		t.Fatal("历史时刻查价 StaleWarning 应为 false")
	}
}
