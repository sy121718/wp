package projectcontract

import (
	"context"

	"gorm.io/gorm"
)

// TemplateExistenceTxReader 在主题写事务内确认引用的结构模板仍存在。
type TemplateExistenceTxReader interface {
	MissingTemplateIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (missing []string, err error)
}

// ThemeTemplateRef 是主题 settings 中绑定某个结构模板的事务内事实。
type ThemeTemplateRef struct {
	ID         string
	Name       string
	Slot       string
	TemplateID string
}

// ThemeTemplateRefTxReader 在调用方事务内反查工程主题 settings 引用的结构模板。
type ThemeTemplateRefTxReader interface {
	ListThemeTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs []string) ([]ThemeTemplateRef, error)
}
