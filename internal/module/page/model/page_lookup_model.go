package pagemodel

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strings"
)

func (m *Model) PageBuildInputs(ctx context.Context, projectID string, ids []string) (list []PageEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&PageEntity{}).Select("id", "draft_document", "draft_version").
			Where("project_id = ? AND id IN ? AND deleted_at IS NULL", projectID, ids).Find(&list).Error
	})
	return list, err
}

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

// ProjectIDByID 按页面 id 反查所属工程（轻量 project_id 投影，按候选工程作用域逐个探测以兼容 RLS）。
func (m *Model) ProjectIDByID(ctx context.Context, id string, projectIDs []string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", gorm.ErrRecordNotFound
	}
	found, err := m.LocateProjectIDs(ctx, []string{id}, projectIDs)
	if err != nil {
		return "", err
	}
	if pid, ok := found[id]; ok {
		return pid, nil
	}
	return "", gorm.ErrRecordNotFound
}

// LocateProjectIDs 批量按 id 反查 project_id 投影（每个候选工程一次 IN 查询，不再取出整行与草稿文档）。
func (m *Model) LocateProjectIDs(ctx context.Context, ids []string, projectIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 || len(projectIDs) == 0 {
		return out, nil
	}
	pending := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		pending = append(pending, id)
	}
	for _, projectID := range projectIDs {
		if len(pending) == 0 {
			break
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		type row struct {
			ID        string `gorm:"column:id"`
			ProjectID string `gorm:"column:project_id"`
		}
		var rows []row
		err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
			return tx.Model(&PageEntity{}).
				Select("id", "project_id").
				Where("project_id = ? AND id IN ? AND deleted_at IS NULL", projectID, pending).
				Find(&rows).Error
		})
		if err != nil {
			return out, err
		}
		if len(rows) == 0 {
			continue
		}
		hit := make(map[string]struct{}, len(rows))
		for _, r := range rows {
			out[r.ID] = r.ProjectID
			hit[r.ID] = struct{}{}
		}
		next := pending[:0]
		for _, id := range pending {
			if _, ok := hit[id]; !ok {
				next = append(next, id)
			}
		}
		pending = next
	}
	return out, nil
}
