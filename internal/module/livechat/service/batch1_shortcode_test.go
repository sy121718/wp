package livechatservice

import (
	"context"
	"testing"

	livechatmodel "go_wp/internal/module/livechat/model"
)

type stubMultiProjects struct {
	stubLcProjects
	ids []string
}

func (p stubMultiProjects) ListProjectIDs(context.Context) ([]string, error) {
	return p.ids, nil
}

func TestBatch1ShortCodeAmbiguousAcrossProjectsReturnsNil(t *testing.T) {
	ctx := context.Background()
	convs := newMemConvStore()
	_ = convs.CreateTx(ctx, nil, &livechatmodel.ConversationEntity{ID: "c-1", ProjectID: "p-1", ShortCode: 7})
	_ = convs.CreateTx(ctx, nil, &livechatmodel.ConversationEntity{ID: "c-2", ProjectID: "p-2", ShortCode: 7})
	svc := &Service{
		convs:    convs,
		projects: stubMultiProjects{ids: []string{"p-1", "p-2"}},
	}
	if got := svc.findConvByShortCodeAcrossProjects(ctx, 7); got != nil {
		t.Fatalf("多工程命中同一短码应返回 nil 防止串线，实际返回 %+v", got)
	}
	_ = convs.CreateTx(ctx, nil, &livechatmodel.ConversationEntity{ID: "c-9", ProjectID: "p-1", ShortCode: 9})
	if got := svc.findConvByShortCodeAcrossProjects(ctx, 9); got == nil || got.ID != "c-9" {
		t.Fatalf("唯一命中短码 9 应返回 c-9，实际 %+v", got)
	}
}
