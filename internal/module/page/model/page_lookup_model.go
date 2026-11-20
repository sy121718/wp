package pagemodel

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strings"
)

func (m *Model) FindPagesByIDs(ctx context.Context, projectID string, ids []string) (list []PageEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageEntity{}).Omit("draft_document").
			Where("project_id = ? AND id IN ? AND deleted_at IS NULL", projectID, ids).Find(&list).Error
	})
	return list, err
}

// ListBySourceArticle 按「来源文章」列出该文章复制出来的独立页面副本。
//
// 只按只读出处过滤（source_article_id 仅在创建时写入），不参与绑定判断；
// 工程作用域由 RLS 收紧，调用方必须显式给工程。
func (m *Model) ListBySourceArticle(ctx context.Context, projectID, articleID string) (list []PageEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if strings.TrimSpace(articleID) == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageEntity{}).
			Select("id", "project_id", "draft_path", "active_path").
			Where("project_id = ? AND source_article_id = ? AND deleted_at IS NULL", projectID, articleID).
			Order("create_time ASC, id ASC").
			Find(&list).Error
	})
	return list, err
}
