package contentservice

import (
	"context"
	"testing"

	commentcontract "go_wp/internal/module/comment/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

type memModuleSettings struct {
	data map[string]json.RawMessage
}

func (m *memModuleSettings) GetModuleSettings(_ context.Context, projectID, namespace string) (json.RawMessage, error) {
	return m.data[projectID+":"+namespace], nil
}

func (m *memModuleSettings) SaveModuleSettings(_ context.Context, projectID, namespace string, raw json.RawMessage) error {
	if m.data == nil {
		m.data = make(map[string]json.RawMessage)
	}
	cp := make(json.RawMessage, len(raw))
	copy(cp, raw)
	m.data[projectID+":"+namespace] = cp
	return nil
}

var _ projectcontract.ModuleSettingsPort = (*memModuleSettings)(nil)

func TestContentSettingsAllowCommentsSwitch(t *testing.T) {
	const projID = "11111111-1111-4111-8111-111111111111"
	store := &memModuleSettings{}
	svc := NewService(nil, nil, nil)
	svc.Link(ContentLinkDeps{ModuleSettings: store})

	// 默认开启文章评论。
	got, err := svc.GetContentSettings(context.Background(), projID)
	if err != nil {
		t.Fatalf("GetContentSettings 默认读取失败: %v", err)
	}
	if !got.AllowComments || got.ArticlePageSize != defaultArticlePageSize {
		t.Fatalf("默认文章设置不符: %+v", got)
	}
	if !svc.CommentsEnabled(context.Background(), projID, "article") {
		t.Fatalf("默认应开启文章评论")
	}

	// 旧配置不含 allow_comments 字段时仍兼容默认开启。
	if err := store.SaveModuleSettings(context.Background(), projID, contentSettingsNamespace, json.RawMessage(`{"article_page_size":15}`)); err != nil {
		t.Fatalf("写入旧配置失败: %v", err)
	}
	legacy, err := svc.GetContentSettings(context.Background(), projID)
	if err != nil || !legacy.AllowComments || legacy.ArticlePageSize != 15 {
		t.Fatalf("旧配置默认应开启评论: %+v err=%v", legacy, err)
	}

	// 关闭文章评论后，CommentsEnabled 与 AllowComment 必须生效。
	if err := store.SaveModuleSettings(context.Background(), projID, contentSettingsNamespace, json.RawMessage(`{"article_page_size":15,"allow_comments":false}`)); err != nil {
		t.Fatalf("写入关闭配置失败: %v", err)
	}
	saved, err := svc.GetContentSettings(context.Background(), projID)
	if err != nil {
		t.Fatalf("GetContentSettings 失败: %v", err)
	}
	if saved.AllowComments || saved.ArticlePageSize != 15 {
		t.Fatalf("保存结果不符: %+v", saved)
	}
	if svc.CommentsEnabled(context.Background(), projID, "article") {
		t.Fatalf("关闭后 CommentsEnabled 应为 false")
	}
	denial, err := svc.AllowComment(context.Background(), &commentcontract.PolicyReq{
		ProjectID:  projID,
		EntityType: "article",
		EntityID:   "post-1",
		UserID:     1,
	})
	if err != nil || denial == nil {
		t.Fatalf("关闭文章评论时 AllowComment 必须拒绝: denial=%+v err=%v", denial, err)
	}

	// 商品实体不受文章开关限制。
	if !svc.CommentsEnabled(context.Background(), projID, "product") {
		t.Fatalf("文章策略不该干预商品开关")
	}
	if d, err := svc.AllowComment(context.Background(), &commentcontract.PolicyReq{
		ProjectID:  projID,
		EntityType: "product",
		EntityID:   "prod-1",
		UserID:     1,
	}); err != nil || d != nil {
		t.Fatalf("文章策略不该拒绝商品评论: denial=%+v err=%v", d, err)
	}
}
