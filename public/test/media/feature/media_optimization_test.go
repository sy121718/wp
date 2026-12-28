package feature

import (
	"bytes"
	"context"
	"github.com/google/uuid"
	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediamodel "go_wp/internal/module/media/model"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type optimizationFixture struct {
	project  string
	features *projectservice.Service
	db       *gorm.DB
	svc      *mediaservice.Service
	dir      string
	id       uint64
	original []byte
}

func newOptimizationFixture(t *testing.T) *optimizationFixture {
	t.Helper()
	dir := initDownloadEnv(t)
	db, svc := newMediaService(t)
	body := makeStoragePNG(t, dir, "test/optimization.png", 640, 480)
	id := seedDownloadAttachment(t, db, "optimization.png")
	pid := uuid.NewString()
	support.SeedProjectRow(t, db, pid, "优化测试")
	site := support.SeedDefaultSiteRow(t, db, pid)
	support.EnableFeatures(t, db, pid, site, projectcontract.FeatureMediaOptimize)
	features := projectservice.NewService(db)
	if err := features.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc.Link(mediaservice.MediaLinkDeps{Features: features})
	return &optimizationFixture{pid, features, db, svc, dir, id, body}
}
func (f *optimizationFixture) start(t *testing.T, kind string) mediamodel.OptimizationJob {
	t.Helper()
	if err := f.svc.StartOptimization(context.Background(), &mediadto.OptimizationStartReq{ProjectID: f.project, IDs: []uint64{f.id, f.id}, VariantType: kind, OperatorID: 1}); err != nil {
		t.Fatal(err)
	}
	var job mediamodel.OptimizationJob
	if err := f.db.Order("create_time DESC").Take(&job).Error; err != nil {
		t.Fatal(err)
	}
	return job
}
func (f *optimizationFixture) report(t *testing.T, id string) *mediacontract.OptimizationReport {
	t.Helper()
	r, err := f.svc.OptimizationStatus(context.Background(), &mediadto.OptimizationQuery{JobID: id})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func (f *optimizationFixture) claim(t *testing.T) mediacontract.OptimizationClaim {
	t.Helper()
	rows, err := f.svc.ClaimOptimizationItems(context.Background(), 1)
	if err != nil || len(rows) != 1 {
		t.Fatalf("无法领取: %+v %v", rows, err)
	}
	return rows[0]
}
func TestMediaOptimizationPublishesAndCountsActualBytes(t *testing.T) {
	f := newOptimizationFixture(t)
	ctx := context.Background()
	job := f.start(t, "small")
	if n, err := f.svc.ProcessOptimizationBatch(ctx, 2); err != nil || n != 1 {
		t.Fatalf("重复输入未归一: n=%d %v", n, err)
	}
	report := f.report(t, job.ID)
	if report.Total != 1 || report.Ready != 1 || report.SourceBytes != int64(len(f.original)) || report.SavedBytes != report.SourceBytes-report.OutputBytes || report.Active || report.CanResume {
		t.Fatalf("统计口径不符: %+v", report)
	}
	item := report.Items[0]
	actual, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(item.OutputKey)))
	if err != nil || int64(len(actual)) != item.OutputBytes || item.OutputWidth != 640 || item.OutputHeight != 480 {
		t.Fatalf("实际文件尺寸/字节不符: %+v %v", item, err)
	}
	source, err := os.ReadFile(filepath.Join(f.dir, "test/optimization.png"))
	if err != nil || !bytes.Equal(source, f.original) {
		t.Fatal("原图被改变")
	}
	if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: job.ID, Version: report.Job.Version}, "resume"); err == nil {
		t.Fatal("全成功批次恢复成无任务queued")
	}
	second := f.start(t, "small")
	if _, err := f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	r2 := f.report(t, second.ID)
	if !r2.Items[0].Reused || r2.SourceBytes != report.SourceBytes || r2.OutputBytes != report.OutputBytes {
		t.Fatalf("同字节复用不实: %+v", r2)
	}
}
func TestMediaOptimizationPauseCancelLeaseAndRestart(t *testing.T) {
	for _, action := range []string{"pause", "cancel"} {
		t.Run(action, func(t *testing.T) {
			f := newOptimizationFixture(t)
			ctx := context.Background()
			job := f.start(t, "full")
			claim := f.claim(t)
			if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: job.ID, Version: 1}, action); err != nil {
				t.Fatal(err)
			}
			if err := f.svc.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{Key: "stale-output.jpg", Bytes: 123}, "ready", ""); err != nil {
				t.Fatal(err)
			}
			var variants int64
			if err := f.db.Model(&mediamodel.MediaVariantEntity{}).Where("attachment_id=?", f.id).Count(&variants).Error; err != nil || variants != 0 {
				t.Fatalf("迟到提交发布了变体: %d %v", variants, err)
			}
			r := f.report(t, job.ID)
			if r.Ready != 0 || r.SourceBytes != 0 || r.OutputBytes != 0 {
				t.Fatal("无效提交计入统计")
			}
			if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: job.ID, Version: 1}, "resume"); err == nil {
				t.Fatal("旧控制版本生效")
			}
			if action == "pause" {
				if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: job.ID, Version: r.Job.Version}, "resume"); err != nil {
					t.Fatal(err)
				}
				f.svc = mediaservice.NewService(f.db, mediarender.Renderer{})
				f.svc.Link(mediaservice.MediaLinkDeps{Features: f.features})
				if _, err := f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
					t.Fatal(err)
				}
				if f.report(t, job.ID).Ready != 1 {
					t.Fatal("进程重启后没有续接")
				}
			} else {
				if rows, err := f.svc.ClaimOptimizationItems(ctx, 1); err != nil || len(rows) != 0 {
					t.Fatal("取消仍可领取")
				}
			}
		})
	}
	f := newOptimizationFixture(t)
	job := f.start(t, "full")
	old := f.claim(t)
	if err := f.db.Exec(`UPDATE media_optimization_items SET lease_until=now()-interval '1 minute' WHERE id=?`, old.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CompleteOptimizationClaim(context.Background(), old, mediacontract.OptimizationResult{}, "failed", "late"); err != nil {
		t.Fatal(err)
	}
	next := f.claim(t)
	if old.Token == next.Token {
		t.Fatal("过期租约没有新身份")
	}
	if err := f.svc.ProcessOptimizationClaim(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	if f.report(t, job.ID).Ready != 0 {
		t.Fatal("旧领取覆盖新任务")
	}
	if err := f.svc.ProcessOptimizationClaim(context.Background(), next); err != nil {
		t.Fatal(err)
	}
	if f.report(t, job.ID).Ready != 1 {
		t.Fatal("重启领取未完成")
	}
}
func TestMediaOptimizationSourceChangeAndFailedRecovery(t *testing.T) {
	f := newOptimizationFixture(t)
	ctx := context.Background()
	job := f.start(t, "small")
	claim := f.claim(t)
	makeStoragePNG(t, f.dir, "test/optimization.png", 320, 240)
	if err := f.db.Exec(`UPDATE sys_attachment SET generation=generation+1 WHERE id=?`, f.id).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ProcessOptimizationClaim(ctx, claim); err != nil {
		t.Fatal(err)
	}
	r := f.report(t, job.ID)
	if r.Stale != 1 || r.Ready != 0 || r.CanResume {
		t.Fatalf("换图后旧任务未失效: %+v", r)
	}
	if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: job.ID, Version: r.Job.Version}, "resume"); err == nil {
		t.Fatal("仅stale批次恢复成无任务queued")
	}
	second := f.start(t, "full")
	path := filepath.Join(f.dir, "test/optimization.png")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	r = f.report(t, second.ID)
	if r.Failed != 1 || !r.CanResume {
		t.Fatalf("失败未持久可恢复: %+v", r)
	}
	if err = os.WriteFile(path, body, 0644); err != nil {
		t.Fatal(err)
	}
	if err = f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: second.ID, Version: r.Job.Version}, "resume"); err != nil {
		t.Fatal(err)
	}
	if _, err = f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if f.report(t, second.ID).Ready != 1 {
		t.Fatal("失败重试未完成")
	}
}
func TestMediaOptimizationAtomicStartAndCommitFailure(t *testing.T) {
	f := newOptimizationFixture(t)
	ctx := context.Background()
	if err := f.db.Exec(`ALTER TABLE media_optimization_items ADD CONSTRAINT isolated_optimization_fault CHECK(false) NOT VALID`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.StartOptimization(ctx, &mediadto.OptimizationStartReq{ProjectID: f.project, IDs: []uint64{f.id}, VariantType: "small", OperatorID: 1}); err == nil {
		t.Fatal("冻结输入失败未回滚")
	}
	var count int64
	if err := f.db.Model(&mediamodel.OptimizationJob{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("残留半个批次: %d %v", count, err)
	}
	if err := f.db.Exec(`ALTER TABLE media_optimization_items DROP CONSTRAINT isolated_optimization_fault`).Error; err != nil {
		t.Fatal(err)
	}
	job := f.start(t, "full")
	claim := f.claim(t)
	if err := f.db.Exec(`ALTER TABLE media_optimization_items ADD CONSTRAINT isolated_commit_fault CHECK(state<>'ready') NOT VALID`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ProcessOptimizationClaim(ctx, claim); err == nil {
		t.Fatal("提交失败被吞")
	}
	var variants int64
	if err := f.db.Model(&mediamodel.MediaVariantEntity{}).Count(&variants).Error; err != nil || variants != 0 {
		t.Fatalf("结果未与变体原子发布: %d %v", variants, err)
	}
	if err := f.db.Exec(`ALTER TABLE media_optimization_items DROP CONSTRAINT isolated_commit_fault`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`UPDATE media_optimization_items SET lease_until=? WHERE id=?`, time.Now().Add(-time.Minute), claim.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if f.report(t, job.ID).Ready != 1 {
		t.Fatal("提交失败后租约恢复未完成")
	}
}

func TestMediaOptimizationWebPAndNegativeSavings(t *testing.T) {
	f := newOptimizationFixture(t)
	ctx := context.Background()
	job := f.start(t, "webp")
	if _, err := f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	r := f.report(t, job.ID)
	if r.Ready != 1 || r.Items[0].OutputWidth != 640 || r.Items[0].OutputHeight != 480 || filepath.Ext(r.Items[0].OutputKey) != ".webp" {
		t.Fatalf("WebP实际链路未完成: %+v", r)
	}
	tiny := makeStoragePNG(t, f.dir, "test/optimization.png", 1, 1)
	if err := f.db.Exec(`UPDATE sys_attachment SET generation=generation+1 WHERE id=?`, f.id).Error; err != nil {
		t.Fatal(err)
	}
	job = f.start(t, "full")
	if _, err := f.svc.ProcessOptimizationBatch(ctx, 1); err != nil {
		t.Fatal(err)
	}
	r = f.report(t, job.ID)
	if r.SourceBytes != int64(len(tiny)) || r.SavedBytes >= 0 || r.SavedBytes != r.SourceBytes-r.OutputBytes {
		t.Fatalf("字节增加被伪装成节省: %+v", r)
	}
}

func TestMediaOptimizationOwnerSwitch(t *testing.T) {
	f := newOptimizationFixture(t)
	ctx := t.Context()
	first := f.start(t, "small")
	held := f.claim(t)
	if held.ScopeProjectID != f.project {
		t.Fatal("授权工程未冻结")
	}
	second := f.start(t, "medium")
	other := uuid.NewString()
	support.SeedProjectRow(t, f.db, other, "另一个工程")
	site := support.SeedDefaultSiteRow(t, f.db, other)
	support.EnableFeatures(t, f.db, other, site, projectcontract.FeatureMediaOptimize)
	if err := f.db.Table("projects").Where("id=?", f.project).Update("feature_mask", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.features.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.svc.OptimizationEnabled() {
		t.Fatal("另一工程仍应具有该能力")
	}
	if _, err := f.svc.OptimizationStatus(ctx, &mediadto.OptimizationQuery{JobID: first.ID}); err == nil {
		t.Fatal("关闭后仍可访问状态")
	}
	if err := f.svc.ProcessOptimizationClaim(ctx, held); err == nil {
		t.Fatal("关闭后仍执行在途任务")
	}
	if err := f.svc.ControlOptimization(ctx, &mediadto.OptimizationControlReq{ID: second.ID, Version: 1}, "pause"); err == nil {
		t.Fatal("关闭后仍可写")
	}
	if got, err := f.svc.ClaimOptimizationItems(ctx, 2); err != nil || len(got) != 0 {
		t.Fatalf("其他工程代领了已停用任务 %v %+v", err, got)
	}
	board, err := f.svc.OptimizationBoard(ctx, &mediadto.OptimizationQuery{})
	if err != nil || len(board.Jobs) != 0 || len(board.Projects) != 1 || board.Projects[0].ID != other {
		t.Fatalf("列表范围错误 %+v %v", board, err)
	}
	if err := f.db.Table("projects").Where("id=?", other).Update("feature_mask", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.features.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("ALTER TABLE media_optimization_jobs RENAME TO disabled_jobs").Error; err != nil {
		t.Fatal(err)
	}
	if n, err := f.svc.ProcessOptimizationBatch(ctx, 2); err != nil || n != 0 {
		t.Fatalf("关闭后仍读取优化任务 %v", err)
	}
}
