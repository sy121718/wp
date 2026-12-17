package pagemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	"go_wp/pkg/rls"
)

type StringArray = database.TextArray

func (m *Model) UpdateExcludedLangs(ctx context.Context, projectID, pageID string, langs []string) (err error) {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.UpdateExcludedLangsTx(ctx, tx, projectID, pageID, langs)
	})
}

func (m *Model) UpdateExcludedLangsTx(ctx context.Context, tx *gorm.DB, projectID, pageID string, langs []string) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	val := StringArray(langs)
	if val == nil {
		val = StringArray{}
	}
	res := tx.WithContext(ctx).Model(&PageEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", pageID, projectID).
		Updates(mergeInputChange(map[string]any{
			"excluded_langs": val,
		}, time.Now().UTC()))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {

		return gorm.ErrRecordNotFound
	}
	return nil
}
