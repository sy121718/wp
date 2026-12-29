package contentservice

import (
	"bytes"
	"context"

	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentmodel "go_wp/internal/module/content/model"
	json "go_wp/pkg/jsonx"
)

// RecordBlockDocumentTx 只用工程内的真实区块引用找到文章，不接受画布 URL 中的文章 ID。
// 保留画布的文章切回富文本后，仍可追溯这份画布自身的修改。
func (s *Service) RecordBlockDocumentTx(ctx context.Context, tx *gorm.DB, projectID, blockID string, before, after json.RawMessage) error {
	if bytes.Equal(before, after) {
		return nil
	}
	refs, err := s.m.ListArticleBodyRefsTx(ctx, tx, projectID, blockID)
	if err != nil || len(refs) == 0 {
		return err
	}

	// PostgreSQL 的 jsonb 与编辑器序列化的键顺序、空白不同。仅格式变化不记为修改。
	old, current := before.Clone(), after.Clone()
	if err := old.Canonicalize(); err != nil {
		return err
	}
	if err := current.Canonicalize(); err != nil {
		return err
	}
	if bytes.Equal(old, current) {
		return nil
	}

	changes, err := json.Marshal([]contentdto.ArticleFieldChange{{Field: "bodyCanvas", Before: string(old), After: string(current)}})
	if err != nil {
		return err
	}
	rows := make([]contentmodel.ArticleChange, 0, len(refs))
	for _, r := range refs {
		rows = append(rows, articleHistoryRow(ctx, projectID, r.ID, "visual", changes))
	}
	return s.m.AppendArticleChangesTx(ctx, tx, rows)
}
