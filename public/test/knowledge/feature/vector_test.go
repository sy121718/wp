package feature

import (
	"context"
	"strings"
	"testing"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/public/test/support"
)

type fakeEmbeddingAI struct{}

func (fakeEmbeddingAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return []aicontract.Provider{{
		ID: 1, ProviderKey: "fake", DisplayName: "Fake Embedding",
		Models: []aidto.ModelEntry{{ID: "fake-embed"}},
	}}, nil
}

func (fakeEmbeddingAI) Embed(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	vectors := make([][]float64, 0, len(req.Input))
	for _, input := range req.Input {
		vector := make([]float64, 1536)
		if strings.Contains(input, "退款") {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		vectors = append(vectors, vector)
	}
	return &aicontract.EmbeddingResult{ProviderKey: "fake", Model: req.Model, Dimensions: 1536, Vectors: vectors}, nil
}

// TestVectorSpaceHNSWSearch 验证 pgvector 空间构建、向量落库与 hybrid 检索。
func TestVectorSpaceHNSWSearch(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	var vectorEnabled bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'vector')").Scan(&vectorEnabled).Error; err != nil {
		t.Fatalf("探测 pgvector 失败: %v", err)
	}
	if !vectorEnabled {
		t.Skip("pgvector 未安装；标准档按 keyword/trgm 运行")
	}
	projectID := "12121212-1111-1111-1111-111111111111"
	seedProject(t, db, projectID, "向量测试站")
	svc := knowledgeservice.New(db, nil)
	svc.SetAI(fakeEmbeddingAI{})
	ctx := context.Background()
	if err := svc.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectID, DocKey: "refund", Title: "退款政策",
		Content: "退款需要订单号。退款期限为签收后七天。",
	}); err != nil {
		t.Fatalf("导入文档失败: %v", err)
	}
	if err := svc.SaveSpace(ctx, &knowledgedto.EmbeddingSpaceSaveReq{
		Project: projectID, SpaceKey: "default", Name: "默认空间", ProviderID: 1, Model: "fake-embed",
	}); err != nil {
		t.Fatalf("创建空间失败: %v", err)
	}
	page, err := svc.Page(ctx, projectID)
	if err != nil || len(page.Spaces) != 1 {
		t.Fatalf("空间列表不符: %+v %v", page, err)
	}
	if err := svc.BuildSpace(ctx, projectID, page.Spaces[0].ID); err != nil {
		t.Fatalf("构建向量失败: %v", err)
	}
	page, err = svc.Page(ctx, projectID)
	if err != nil || page.Spaces[0].Embeddings == 0 || page.Spaces[0].Status != "active" {
		t.Fatalf("向量未落库: %+v %v", page.Spaces, err)
	}
	result, err := svc.SearchPage(ctx, projectID, "退款期限", "hybrid")
	if err != nil {
		t.Fatalf("混合检索失败: %v", err)
	}
	if result.Mode != "hybrid" || len(result.Hits) == 0 {
		t.Fatalf("混合检索结果不符: %+v", result)
	}
}
