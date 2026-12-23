package feature

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	aicontract "go_wp/internal/module/ai/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/public/test/support"
)

type stubWave5CKBAI struct{}

func (stubWave5CKBAI) Embed(context.Context, *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	return &aicontract.EmbeddingResult{}, nil
}
func (stubWave5CKBAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return []aicontract.Provider{{ID: 1, ProviderKey: "openai", Models: []aicontract.ModelEntry{{ID: "text-embedding-3-small"}}}}, nil
}

func TestWave5C_ConcurrentImportAndSaveSpaceNoConflictPG(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	pid := uuid.NewString()
	seedProject(t, db, pid, "kb-w5c")
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{AI: stubWave5CKBAI{}})

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
				Project: pid,
				DocKey:  "concurrent-doc",
				Title:   "并发测试",
				Content: "版本内容-" + strings.Repeat("x", idx+1),
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("BUG-395 并发 Import 不应冲突失败: %v", err)
	}

	// 若 pgvector 可用，一并验证并发 SaveSpace 创建相同 space_key 不报 23505
	var count int64
	_ = db.Table("pg_extension").Where("extname = ?", "vector").Count(&count).Error
	if count > 0 {
		spaceErrs := make(chan error, 6)
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := svc.SaveSpace(ctx, &knowledgedto.EmbeddingSpaceSaveReq{
					Project: pid, SpaceKey: "concurrent-space", Name: "并发空间", ProviderID: 1, Model: "text-embedding-3-small",
				}); err != nil {
					spaceErrs <- err
				}
			}()
		}
		wg.Wait()
		close(spaceErrs)
		for err := range spaceErrs {
			t.Fatalf("BUG-395 并发 SaveSpace 不应冲突失败: %v", err)
		}
	}
}
