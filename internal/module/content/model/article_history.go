package contentmodel

import (
	"context"
	"time"

	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
)

type ArticleChange struct {
	ID           int64 `gorm:"primaryKey"`
	ProjectID    string
	ArticleID    string
	Kind         string
	OperatorID   int64
	OperatorName string
	Changes      json.RawMessage
	CreatedAt    time.Time `gorm:"column:create_time"`
}

func (ArticleChange) TableName() string { return "article_changes" }

func (m *Model) AppendArticleChangesTx(ctx context.Context, tx *gorm.DB, rows []ArticleChange) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

// ArticleChangeStats 的上界让本页查询排除计数之后新追加的记录。
type ArticleChangeStats struct {
	Records   int64
	Edits     int64
	LastID    int64
	Revision  int64
	UpdatedAt time.Time
}

func (m *Model) ArticleHistoryStats(ctx context.Context, projectID, articleID string) (stats ArticleChangeStats, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		var article Entity
		if err := tx.Select("revision", "update_time").Where("project_id = ? AND id = ? AND entity_type = ?", projectID, articleID, "article").Take(&article).Error; err != nil {
			return err
		}
		if err := tx.Model(&ArticleChange{}).Where("project_id = ? AND article_id = ?", projectID, articleID).
			Select("COUNT(*) AS records, COUNT(*) FILTER (WHERE kind <> ?) AS edits, COALESCE(MAX(id), 0) AS last_id", "create").
			Scan(&stats).Error; err != nil {
			return err
		}
		stats.Revision, stats.UpdatedAt = article.Revision, article.UpdatedAt
		return nil
	})
	return stats, err
}

type ArticleHistoryRow struct {
	ArticleChange
	OperatorEdits int64
}

func (m *Model) ArticleHistoryPage(ctx context.Context, projectID, articleID string, lastID int64, offset, limit int) (rows []ArticleHistoryRow, err error) {
	err = m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		// 先按账号统计整篇文章，再分页。没有账号的记录不能算成同一人。
		return tx.Model(&ArticleChange{}).
			Select("kind, operator_id, operator_name, create_time, changes, COUNT(*) FILTER (WHERE kind <> ? AND operator_id > 0) OVER (PARTITION BY operator_id) AS operator_edits", "create").
			Where("project_id = ? AND article_id = ? AND id <= ?", projectID, articleID, lastID).
			Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	})
	return rows, err
}
