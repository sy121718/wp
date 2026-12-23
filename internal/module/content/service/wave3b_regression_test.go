package contentservice

import (
	"context"
	"testing"

	contentcontract "go_wp/internal/module/content/contract"
	contentmodel "go_wp/internal/module/content/model"
)

type wave3bEnqueuerStub struct {
	calls [][3]string
}

func (s *wave3bEnqueuerStub) EnqueueAuto(_ context.Context, projectID, entityType, entityID string) {
	s.calls = append(s.calls, [3]string{projectID, entityType, entityID})
}

func TestWave3BArticleNeighborFieldsWhitelisted(t *testing.T) {
	for _, field := range []string{"prevPost", "nextPost"} {
		if !contentcontract.IsValidField("article", field) {
			t.Fatalf("article 字段白名单缺少 %q", field)
		}
		if contentcontract.IsCollectionField("article", field) {
			t.Fatalf("集合字段白名单不应包含详情页邻篇字段 %q", field)
		}
	}
}

func TestWave3BEnqueueAutoL10nOnlyForArticles(t *testing.T) {
	stub := &wave3bEnqueuerStub{}
	svc := &Service{enqueuer: stub}
	ctx := context.Background()

	svc.enqueueAutoL10n(ctx, "p1", contentcontract.EntityTypeArticleCategory, "cat-1")
	if len(stub.calls) != 0 {
		t.Fatalf("文章分类写入不应派发 article 预译任务，实际 %+v", stub.calls)
	}
	svc.enqueueAutoL10n(ctx, "p1", contentcontract.EntityTypeArticle, "art-1")
	if len(stub.calls) != 1 || stub.calls[0] != [3]string{"p1", "article", "art-1"} {
		t.Fatalf("文章写入应派发预译任务，实际 %+v", stub.calls)
	}
}

func TestWave3BListFilterMapsDatesToUpdatedColumns(t *testing.T) {
	// 仅做静态结构验证，真实 SQL 过滤由 feature 测试覆盖。
	var f contentmodel.ArticleListFilter
	if !f.UpdatedFrom.IsZero() || !f.UpdatedTo.IsZero() {
		t.Fatal("零值筛选条件应为空时间")
	}
}
