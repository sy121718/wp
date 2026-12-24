package routers_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeenums "go_wp/internal/module/knowledge/enums"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/queue"
	queueprovider "go_wp/pkg/queue/provider"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

type spaceProviderAI struct{}

func (*spaceProviderAI) Embed(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	return makeUnitVectors(len(req.Input)), nil
}

func (*spaceProviderAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return []aicontract.Provider{{
		ID: 1, ProviderKey: "fake", DisplayName: "Fake",
		Models: []aidto.ModelEntry{{ID: "mock"}, {ID: "mock2"}},
	}}, nil
}

func TestOPS002WorkerCrashAfterClaimIsRecovered(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	var vecCount int64
	_ = db.Table("pg_extension").Where("extname = 'vector'").Count(&vecCount).Error
	if vecCount == 0 {
		t.Fatal("pgvector extension required for OPS-002 acceptance test")
	}

	projA, spaceA := seedKBProjectSpaceAndChunk(t, db)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	ai := &controllableEmbeddingAI{}
	ai.onEmbed = func(_ context.Context, callNo int, inputs []string) (*aicontract.EmbeddingResult, error) {
		if callNo == 1 {
			once.Do(func() { close(entered) })
			<-release
		}
		vecs := make([][]float64, len(inputs))
		for i := range vecs {
			v := make([]float64, 1536)
			v[0] = 1
			vecs[i] = v
		}
		return &aicontract.EmbeddingResult{Vectors: vecs}, nil
	}
	projSvc := projectservice.NewService(db)
	kbSvc := knowledgeservice.New(db, projSvc)
	kbSvc.Link(knowledgeservice.KnowledgeLinkDeps{AI: ai})

	// 旧进程只开一个消费协程，阻塞后不能由同进程的其他协程抢回这项任务。
	worker1 := queue.NewPostgresProvider(db,
		queueprovider.WithPostgresConcurrency(1),
		queueprovider.WithPostgresWorkerID("crash-worker"),
		queueprovider.WithPostgresPollInterval(15*time.Millisecond),
		queueprovider.WithPostgresLease(300*time.Millisecond, 50*time.Millisecond),
	)
	if err := worker1.Init(queue.Config{Provider: "postgres"}); err != nil {
		t.Fatalf("init worker1: %v", err)
	}
	t.Cleanup(queue.UseProvider(worker1))
	stopWorker1 := sync.OnceFunc(func() {
		close(release)
		if err := worker1.Shutdown(); err != nil {
			t.Errorf("shutdown worker1: %v", err)
		}
	})
	t.Cleanup(stopWorker1)
	kbSvc.RegisterTaskHandlers()
	job, err := kbSvc.EnqueueBuildSpace(ctx, projA, spaceA)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := worker1.Start(); err != nil {
		t.Fatalf("start worker1: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("worker1 未领取并进入构建")
	}
	kbModel := knowledgemodel.New(db)
	status, err := kbSvc.BuildSpaceStatus(ctx, projA, spaceA)
	if err != nil || status.SpaceStatus != "building" {
		t.Fatalf("worker1 claim 后空间应为 building，实际 %+v err=%v", status, err)
	}

	// 模拟 worker1 进程崩溃：任务停在 running 且租约已过期，但空间仍处于新鲜的 building。
	expiredAt := time.Now().UTC().Add(-time.Minute)
	if err := db.Exec(`UPDATE public.sys_jobs
		SET state = 'running', lease_owner = 'crashed-worker', lease_epoch = lease_epoch + 1, lease_until = ?
		WHERE id = ?`, expiredAt, job.JobID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := worker1.ReclaimExpired(ctx); err != nil {
		t.Fatalf("reclaim expired: %v", err)
	}
	worker2 := queue.NewPostgresProvider(db,
		queueprovider.WithPostgresWorkerID("recovery-worker"),
		queueprovider.WithPostgresPollInterval(15*time.Millisecond),
		queueprovider.WithPostgresLease(time.Second, 200*time.Millisecond),
	)
	if err := worker2.Init(queue.Config{Provider: "postgres"}); err != nil {
		t.Fatalf("init worker2: %v", err)
	}
	t.Cleanup(queue.UseProvider(worker2))
	if err := worker2.Start(); err != nil {
		t.Fatalf("start worker2: %v", err)
	}
	t.Cleanup(func() {
		if err := worker2.Shutdown(); err != nil {
			t.Errorf("shutdown worker2: %v", err)
		}
	})

	deadline := time.Now().Add(5 * time.Second)
	var after *knowledgedto.BuildSpaceJobResp
	for time.Now().Before(deadline) {
		after, err = kbSvc.BuildSpaceStatus(ctx, projA, spaceA)
		if err == nil && after.JobState == queue.JobStateCompleted && after.SpaceStatus == "active" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if after == nil || after.JobState != queue.JobStateCompleted || after.SpaceStatus != "active" {
		t.Fatalf("回收后的新 worker 应接管 building 并完成，实际 %+v err=%v", after, err)
	}
	embCnt, err := kbModel.CountEmbeddings(ctx, projA, spaceA)
	if err != nil || embCnt != 1 {
		t.Fatalf("恢复后应有 1 条向量，实际 %d err=%v", embCnt, err)
	}
	// 旧 worker 放行后不得覆盖已完成的 active 状态。
	stopWorker1()
	after, err = kbSvc.BuildSpaceStatus(ctx, projA, spaceA)
	if err != nil || after == nil || after.JobState != queue.JobStateCompleted || after.SpaceStatus != "active" {
		t.Fatalf("旧 worker 退出后新 worker 的完成状态被覆盖：%+v err=%v", after, err)
	}
	if err := kbSvc.BuildSpace(ctx, projA, spaceA); err != nil {
		t.Fatalf("已 active 空间可再次构建：%v", err)
	}
}

func TestOPS002SaveSpaceDuringBuildKeepsFence(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	var vecCount int64
	_ = db.Table("pg_extension").Where("extname = 'vector'").Count(&vecCount).Error
	if vecCount == 0 {
		t.Fatal("pgvector extension required for OPS-002 acceptance test")
	}
	projID, spaceID := seedKBProjectSpaceAndChunk(t, db)
	kbModel := knowledgemodel.New(db)
	claimed, claimTime, err := kbModel.TryClaimSpaceBuilding(ctx, projID, spaceID, time.Now().UTC().Add(-time.Minute))
	if err != nil || !claimed {
		t.Fatalf("claim fixture: claimed=%v err=%v", claimed, err)
	}
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{AI: &spaceProviderAI{}})
	if err := svc.SaveSpace(ctx, &knowledgedto.EmbeddingSpaceSaveReq{
		Project: projID, SpaceKey: "main", Name: "改名后的空间", ProviderID: 1, Model: "mock",
	}); err != nil {
		t.Fatalf("building 中编辑空间属性应成功：%v", err)
	}
	row, err := kbModel.SpaceByID(ctx, projID, spaceID)
	if err != nil || row == nil {
		t.Fatal(err)
	}
	if row.Status != "building" || !row.UpdateTime.UTC().Truncate(time.Microsecond).Equal(claimTime) {
		t.Fatalf("普通编辑不得破坏 building 围栏：status=%s update=%v claim=%v", row.Status, row.UpdateTime, claimTime)
	}
	if err := svc.SaveSpace(ctx, &knowledgedto.EmbeddingSpaceSaveReq{
		Project: projID, SpaceKey: "main", Name: "换模型空间", ProviderID: 1, Model: "mock2",
	}); err != nil {
		t.Fatalf("换模型保存：%v", err)
	}
	row, _ = kbModel.SpaceByID(ctx, projID, spaceID)
	if row.Status != "inactive" || row.Model != "mock2" {
		t.Fatalf("换模型应清向量并置 inactive，实际 status=%s model=%s", row.Status, row.Model)
	}
}

func TestOPS002EnqueueRejectsUnsupportedQueueProvider(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	var vecCount int64
	_ = db.Table("pg_extension").Where("extname = 'vector'").Count(&vecCount).Error
	if vecCount == 0 {
		t.Fatal("pgvector extension required for OPS-002 acceptance test")
	}
	projID, spaceID := seedKBProjectSpaceAndChunk(t, db)
	restore := queue.UseProvider(queueprovider.NewMemoryProvider())
	defer restore()
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{AI: &controllableEmbeddingAI{}})
	_, err := svc.EnqueueBuildSpace(ctx, projID, spaceID)
	if err == nil || !errors.Is(err, knowledgeenums.Err(knowledgeenums.ErrKnowledgeDependency)) {
		t.Fatalf("非事务队列应返回明确依赖错误，实际 %v", err)
	}
	var jobs int64
	if qerr := db.Table("public.sys_jobs").Where("kind = ?", knowledgeservice.TaskKnowledgeBuildSpace).Count(&jobs).Error; qerr != nil {
		t.Fatal(qerr)
	}
	if jobs != 0 {
		t.Fatalf("不支持事务入队时不得留下任务，实际 %d", jobs)
	}
	_ = rls.InProjectScope
}
