package contentmodel

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/editlog"
)

// AppendArticleChangesTx 只更新本工程的文章，分类等内容不能写入文章历史。
func (m *Model) AppendArticleChangesTx(ctx context.Context, tx *gorm.DB, projectID string, entries map[string]editlog.Entry) error {
	return editlog.AppendTx(ctx, tx.Model(&Entity{}).Where("entity_type = ?", "article"), projectID, entries)
}

func (m *Model) ArticleHistory(ctx context.Context, projectID, articleID string, page int) (*editlog.History, error) {
	var history *editlog.History
	err := m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var err error
		history, err = editlog.Load(ctx, tx.Model(&Entity{}).Where("entity_type = ?", "article"), projectID, articleID, page, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return history, nil
}
