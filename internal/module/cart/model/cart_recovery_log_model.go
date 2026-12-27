package cartmodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// RecoveryLogEntity 是 cart_recovery_logs 的一行（弃购挽回动作流水）。
type RecoveryLogEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id;not null"`
	SnapshotID   string    `gorm:"column:snapshot_id;not null"`
	UserID       *uint64   `gorm:"column:user_id"`
	OrderID      *uint64   `gorm:"column:order_id"`
	ActionType   string    `gorm:"column:action_type;not null"`
	CouponCode   string    `gorm:"column:coupon_code;not null"`
	Status       string    `gorm:"column:status;not null"`
	Note         string    `gorm:"column:note;not null"`
	OperatorID   uint64    `gorm:"column:operator_id;not null"`
	OperatorName string    `gorm:"column:operator_name;not null"`
	CreateTime   time.Time `gorm:"column:create_time;not null"`
}

func (RecoveryLogEntity) TableName() string { return "cart_recovery_logs" }

// CreateRecoveryLog 写入一条弃购挽回动作流水。
func (m *Model) CreateRecoveryLog(ctx context.Context, e *RecoveryLogEntity) error {
	if e == nil || strings.TrimSpace(e.ProjectID) == "" {
		return nil
	}
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return m.CreateRecoveryLogTx(ctx, tx, e)
	})
}

// CreateRecoveryLogTx 在调用方事务内写入一条弃购挽回动作流水。
func (m *Model) CreateRecoveryLogTx(ctx context.Context, tx *gorm.DB, e *RecoveryLogEntity) error {
	if e == nil {
		return nil
	}
	return tx.WithContext(ctx).Create(e).Error
}

// ListRecoveryLogs 按快照读取挽回动作流水（最新在前）。
func (m *Model) ListRecoveryLogs(ctx context.Context, projectID, snapshotID string, limit int) (rows []*RecoveryLogEntity, err error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&RecoveryLogEntity{}).
			Where("project_id = ? AND snapshot_id = ?", projectID, snapshotID).
			Order("create_time DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// CountRecoveryLogsBySnapshots 批量统计每条快照的挽回动作流水数。
func (m *Model) CountRecoveryLogsBySnapshots(ctx context.Context, projectID string, snapshotIDs []string) (map[string]int64, error) {
	out := make(map[string]int64, len(snapshotIDs))
	if strings.TrimSpace(projectID) == "" || len(snapshotIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		SnapshotID string `gorm:"column:snapshot_id"`
		Cnt        int64  `gorm:"column:cnt"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&RecoveryLogEntity{}).
			Select("snapshot_id, COUNT(*) AS cnt").
			Where("project_id = ? AND snapshot_id IN ?", projectID, snapshotIDs).
			Group("snapshot_id").Scan(&rows).Error
	})
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out[r.SnapshotID] = r.Cnt
	}
	return out, nil
}

// IncrementRecoveryAttemptsTx 在调用方事务内累加快照挽回尝试次数并刷新更新时间。
func (m *Model) IncrementRecoveryAttemptsTx(ctx context.Context, tx *gorm.DB, projectID, snapshotID string, at time.Time) error {
	return tx.WithContext(ctx).Model(&SnapshotEntity{}).
		Where("project_id = ? AND id = ?", projectID, snapshotID).
		Updates(map[string]any{
			"recovery_attempts": gorm.Expr("recovery_attempts + 1"),
			"update_time":       at,
		}).Error
}
