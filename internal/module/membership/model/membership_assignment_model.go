package membershipmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SourceAuto   = "auto"
	SourceManual = "manual"
)

type AssignmentEntity struct {
	ID         int64      `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	UserID     uint64     `gorm:"column:user_id"`
	TierID     int64      `gorm:"column:tier_id"`
	Source     string     `gorm:"column:source"`
	AssignedAt time.Time  `gorm:"column:assigned_at"`
	ExpiresAt  *time.Time `gorm:"column:expires_at"`
	CreateTime time.Time  `gorm:"column:create_time"`
	UpdateTime time.Time  `gorm:"column:update_time"`
}

func (AssignmentEntity) TableName() string { return "membership_assignments" }

func (m *Model) GetAssignmentTx(ctx context.Context, tx *gorm.DB, projectID string, userID uint64) (e *AssignmentEntity, err error) {
	var row AssignmentEntity
	if err = tx.WithContext(ctx).Model(&AssignmentEntity{}).
		Where("project_id = ? AND user_id = ?", projectID, userID).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) UpsertManualTx(ctx context.Context, tx *gorm.DB, projectID string, userID uint64, tierID int64, expiresAt *time.Time) error {
	return manualUpsertStmt(ctx, tx, projectID, userID, tierID, expiresAt).Error
}

func manualUpsertStmt(ctx context.Context, tx *gorm.DB, projectID string, userID uint64, tierID int64, expiresAt *time.Time) *gorm.DB {
	now := time.Now()
	row := &AssignmentEntity{
		ProjectID: projectID, UserID: userID, TierID: tierID,
		Source: SourceManual, AssignedAt: now, ExpiresAt: expiresAt, CreateTime: now, UpdateTime: now,
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"tier_id":     tierID,
			"expires_at":  expiresAt,
			"source":      SourceManual,
			"assigned_at": now,
			"update_time": now,
		}),
	}).Model(&AssignmentEntity{}).Create(row)
}

func (m *Model) AssignmentUserIDsTx(ctx context.Context, tx *gorm.DB, projectID string) (ids []uint64, err error) {
	err = tx.WithContext(ctx).Model(&AssignmentEntity{}).Where("project_id=?", projectID).Pluck("user_id", &ids).Error
	return ids, err
}

func (m *Model) LockAssignmentsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64) (rows []AssignmentEntity, err error) {
	err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id=? AND user_id IN ?", projectID, ids).
		Order("user_id").Find(&rows).Error
	return rows, err
}

func (m *Model) UpsertAutoBatchTx(ctx context.Context, tx *gorm.DB, rows []AssignmentEntity) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	res := autoUpsertStmt(ctx, tx, rows)
	return int(res.RowsAffected), res.Error
}

func autoUpsertStmt(ctx context.Context, tx *gorm.DB, rows []AssignmentEntity) *gorm.DB {
	now := time.Now()
	for i := range rows {
		rows[i].Source = SourceAuto
		if rows[i].AssignedAt.IsZero() {
			rows[i].AssignedAt = now
		}
		rows[i].CreateTime, rows[i].UpdateTime = now, now
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"tier_id", "source", "assigned_at", "expires_at", "update_time"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "(membership_assignments.source <> ? OR membership_assignments.expires_at <= EXCLUDED.assigned_at)", Vars: []any{SourceManual}}}},
	}).Create(&rows)
}

func (m *Model) UnlockManualTx(ctx context.Context, tx *gorm.DB, projectID string, userID uint64) (int64, error) {
	res := unlockManualStmt(ctx, tx, projectID, userID)
	return res.RowsAffected, res.Error
}

func unlockManualStmt(ctx context.Context, tx *gorm.DB, projectID string, userID uint64) *gorm.DB {
	return tx.WithContext(ctx).Model(&AssignmentEntity{}).
		Where("project_id = ? AND user_id = ? AND source = ?", projectID, userID, SourceManual).
		Updates(map[string]any{"source": SourceAuto, "update_time": time.Now()})
}

func (m *Model) ListAssignmentsTx(ctx context.Context, tx *gorm.DB, projectID string, tierIDs []int64, source string, userID uint64, offset, size int) (list []*AssignmentEntity, err error) {
	err = listAssignmentsStmt(ctx, tx, projectID, tierIDs, source, userID, offset, size).Find(&list).Error
	return list, err
}

func listAssignmentsStmt(ctx context.Context, tx *gorm.DB, projectID string, tierIDs []int64, source string, userID uint64, offset, size int) *gorm.DB {
	q := tx.WithContext(ctx).Model(&AssignmentEntity{}).Where("project_id = ?", projectID)
	q = applyAssignmentFilters(q, tierIDs, source, userID)
	if size > 0 {
		q = q.Offset(offset).Limit(size)
	}
	return q.Order("tier_id DESC, user_id ASC")
}

func (m *Model) CountAssignmentsTx(ctx context.Context, tx *gorm.DB, projectID string, tierIDs []int64, source string, userID uint64) (total int64, err error) {
	err = countAssignmentsStmt(ctx, tx, projectID, tierIDs, source, userID).Count(&total).Error
	return total, err
}

func countAssignmentsStmt(ctx context.Context, tx *gorm.DB, projectID string, tierIDs []int64, source string, userID uint64) *gorm.DB {
	q := tx.WithContext(ctx).Model(&AssignmentEntity{}).Where("project_id = ?", projectID)
	return applyAssignmentFilters(q, tierIDs, source, userID)
}

func applyAssignmentFilters(q *gorm.DB, tierIDs []int64, source string, userID uint64) *gorm.DB {
	if len(tierIDs) == 1 {
		q = q.Where("tier_id = ?", tierIDs[0])
	} else if len(tierIDs) > 1 {
		q = q.Where("tier_id IN ?", tierIDs)
	}
	if source != "" {
		q = q.Where("source = ?", source)
	}
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	return q
}

func (m *Model) CountByTierTx(ctx context.Context, tx *gorm.DB, projectID string, tierID int64) (int64, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&AssignmentEntity{}).
		Where("project_id = ? AND tier_id = ?", projectID, tierID).
		Count(&n).Error
	return n, err
}
