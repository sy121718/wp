package pagemodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ListPublicationsByPageTx 读取页面全部已发布语种记录（事务内，调用方已设 RLS 作用域）。
func (m *Model) ListPublicationsByPageTx(ctx context.Context, tx *gorm.DB, projectID, pageID string) (list []PublicationEntity, err error) {
	if tx == nil {
		return nil, ErrProjectRequired
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	err = tx.WithContext(ctx).Model(&PublicationEntity{}).
		Where("page_id = ?", strings.TrimSpace(pageID)).
		Order("lang ASC").Find(&list).Error
	return list, err
}

// MovePublishedLangPathTx 把某语种激活路径迁移到新路径。
func (m *Model) MovePublishedLangPathTx(ctx context.Context, tx *gorm.DB, projectID, pageID, lang, newPath string) error {
	if tx == nil {
		return ErrProjectRequired
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&PublicationEntity{}).
		Where("page_id = ? AND lang = ?", strings.TrimSpace(pageID), strings.TrimSpace(lang)).
		Updates(map[string]any{"active_path": strings.TrimSpace(newPath)}).Error
}
