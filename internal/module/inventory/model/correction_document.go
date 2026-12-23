package inventorymodel

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CorrectionDocument struct{}

func (d CorrectionDocument) ReadCorrectionTx(ctx context.Context, tx *gorm.DB, projectID, id string, lock bool) (map[string]any, error) {
	q := tx.WithContext(ctx).Table(OutboundOrderEntity{}.TableName()).Where("project_id=? AND id=?", projectID, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	row := map[string]any{}
	err := q.Take(&row).Error
	return row, err
}

func (d CorrectionDocument) PatchCorrectionTx(ctx context.Context, tx *gorm.DB, projectID, id string, fields map[string]any) error {
	res := tx.WithContext(ctx).Table(OutboundOrderEntity{}.TableName()).Where("project_id=? AND id=? AND frozen_at IS NOT NULL", projectID, id).Updates(fields)
	if res.Error == nil && res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}
