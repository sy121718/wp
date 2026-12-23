package projectcontract

import (
	"context"

	"gorm.io/gorm"
)

// TemplateExistenceTxReader 在主题写事务内确认引用的结构模板仍存在。
type TemplateExistenceTxReader interface {
	MissingTemplateIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (missing []string, err error)
}
