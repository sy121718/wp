package blockcontract

import (
	"context"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
)

// DocumentRecorder 由使用区块作为正文的模块实现，版本写入成功后在同一事务内记录差异。
type DocumentRecorder interface {
	RecordBlockDocumentTx(ctx context.Context, tx *gorm.DB, projectID, blockID string, before, after json.RawMessage) error
}
