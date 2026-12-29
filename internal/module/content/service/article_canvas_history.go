package contentservice

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
)

// RecordBlockDocumentTx 只用工程内的真实区块引用找到文章，不接受画布 URL 中的文章 ID。
// 保留画布的文章切回富文本后，仍可追溯这份画布自身的修改。
func (s *Service) RecordBlockDocumentTx(ctx context.Context, tx *gorm.DB, projectID, blockID string, before, after json.RawMessage) error {
	refs, err := s.m.ListArticleBodyRefsTx(ctx, tx, projectID, blockID)
	if err != nil || len(refs) == 0 {
		return err
	}

	// 区块服务已比较规范化文档，仅在内容实际变化时通知引用方。
	entry := editlog.NewEntry(ctx, "visual", "canvas", []editlog.Field{
		editlog.Summary("bodyCanvas", string(before), string(after)),
	})
	entries := make(map[string]editlog.Entry, len(refs))
	for _, ref := range refs {
		entries[ref.ID] = entry
	}
	return s.m.AppendArticleChangesTx(ctx, tx, projectID, entries)
}
