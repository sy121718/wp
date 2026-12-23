package cartmodel

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// SnapshotEntity 是 cart_snapshots 的一行（每工程每个访客一行）。
type SnapshotEntity struct {
	ID                  string     `gorm:"column:id;primaryKey"`
	ProjectID           string     `gorm:"column:project_id;not null"`
	SiteID              string     `gorm:"column:site_id;not null"`
	VisitorKey          string     `gorm:"column:visitor_key;not null"`
	Items               []byte     `gorm:"column:items;not null"`
	LineCount           int        `gorm:"column:line_count;not null"`
	ItemCount           int        `gorm:"column:item_count;not null"`
	Total               int64      `gorm:"column:total;not null"`
	Currency            string     `gorm:"column:currency;not null"`
	Status              string     `gorm:"column:status;not null"`
	LastActiveAt        time.Time  `gorm:"column:last_active_at;not null"`
	RecoveryCouponCode  string     `gorm:"column:recovery_coupon_code;not null"`
	RecoveryEmailSentAt *time.Time `gorm:"column:recovery_email_sent_at"`
	RecoveredAt         *time.Time `gorm:"column:recovered_at"`
	RecoveryAttempts    int        `gorm:"column:recovery_attempts;not null"`
	Email               string     `gorm:"column:email;not null"`
	CreateTime          time.Time  `gorm:"column:create_time;not null"`
	UpdateTime          time.Time  `gorm:"column:update_time;not null"`
}

func (SnapshotEntity) TableName() string { return "cart_snapshots" }

// Model 是购物车模块的数据访问入口（弃购快照与设置审计）。
type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// UpsertSnapshot 写入/更新一个访客在指定站点的购物车快照。
// 当复用已终态（completed / cleared）的访客行或本次直接清空时，重置挽回字段以避免复用失效券码或永久丧失自动挽回。
func (m *Model) UpsertSnapshot(ctx context.Context, e *SnapshotEntity) error {
	const shouldReset = "cart_snapshots.status IN ('completed', 'cleared') OR EXCLUDED.status = 'cleared'"
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "project_id"}, {Name: "site_id"}, {Name: "visitor_key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"items":                  gorm.Expr("EXCLUDED.items"),
				"line_count":             gorm.Expr("EXCLUDED.line_count"),
				"item_count":             gorm.Expr("EXCLUDED.item_count"),
				"total":                  gorm.Expr("EXCLUDED.total"),
				"currency":               gorm.Expr("EXCLUDED.currency"),
				"status":                 gorm.Expr("EXCLUDED.status"),
				"last_active_at":         gorm.Expr("EXCLUDED.last_active_at"),
				"update_time":            gorm.Expr("EXCLUDED.update_time"),
				"recovery_coupon_code":   gorm.Expr("CASE WHEN " + shouldReset + " THEN '' ELSE cart_snapshots.recovery_coupon_code END"),
				"recovery_email_sent_at": gorm.Expr("CASE WHEN " + shouldReset + " THEN NULL ELSE cart_snapshots.recovery_email_sent_at END"),
				"recovered_at":           gorm.Expr("CASE WHEN " + shouldReset + " THEN NULL ELSE cart_snapshots.recovered_at END"),
				"recovery_attempts":      gorm.Expr("CASE WHEN " + shouldReset + " THEN 0 ELSE cart_snapshots.recovery_attempts END"),
			}),
		}).Create(e).Error
	})
}

// MarkStatus 把某访客在指定站点的快照置为终态（completed / cleared）。
func (m *Model) MarkStatus(ctx context.Context, projectID, siteID, visitorKey, status string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).
			Updates(map[string]any{"status": status, "update_time": at, "last_active_at": at}).Error
	})
}

// ListSnapshots 按展示状态筛选快照并分页；cutoff 之前仍为 active 的即「已弃购」。
func (m *Model) ListSnapshots(ctx context.Context, projectID, status string, cutoff time.Time, offset, limit int) (rows []*SnapshotEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&SnapshotEntity{}).Where("project_id = ?", projectID)
		switch status {
		case "abandoned":
			q = q.Where("status = 'active' AND last_active_at < ?", cutoff)
		case "active":
			q = q.Where("status = 'active' AND last_active_at >= ?", cutoff)
		case "completed":
			q = q.Where("status = 'completed'")
		default:
			q = q.Where("status <> 'cleared'")
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		return q.Order("last_active_at DESC").Offset(offset).Limit(limit).Find(&rows).Error
	})
	return rows, total, err
}

// CountSnapshotsByStatus 用单次聚合 SQL 返回 active / abandoned / completed 三态快照总数。
func (m *Model) CountSnapshotsByStatus(ctx context.Context, projectID string, cutoff time.Time) (map[string]int64, error) {
	out := map[string]int64{"active": 0, "abandoned": 0, "completed": 0}
	var row struct {
		Active    int64 `gorm:"column:active"`
		Abandoned int64 `gorm:"column:abandoned"`
		Completed int64 `gorm:"column:completed"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("cart_snapshots").
			Select(`COUNT(*) FILTER (WHERE status = 'active' AND last_active_at >= ?) AS active,
				COUNT(*) FILTER (WHERE status = 'active' AND last_active_at < ?) AS abandoned,
				COUNT(*) FILTER (WHERE status = 'completed') AS completed`, cutoff, cutoff).
			Where("project_id = ? AND status <> 'cleared'", projectID).
			Scan(&row).Error
	})
	if err != nil {
		return out, err
	}
	out["active"], out["abandoned"], out["completed"] = row.Active, row.Abandoned, row.Completed
	return out, nil
}

// SettingAuditEntity 是 setting_audit_logs 的一行（购物车模块）。
type SettingAuditEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    *string   `gorm:"column:project_id"`
	Module       string    `gorm:"column:module;not null"`
	SettingKey   string    `gorm:"column:setting_key;not null"`
	OldValue     string    `gorm:"column:old_value;not null"`
	NewValue     string    `gorm:"column:new_value;not null"`
	OperatorID   string    `gorm:"column:operator_id;not null"`
	OperatorName string    `gorm:"column:operator_name;not null"`
	CreateTime   time.Time `gorm:"column:create_time;not null"`
}

func (SettingAuditEntity) TableName() string { return "setting_audit_logs" }

// InProjectScopeTx 在本工程 RLS 事务内执行回调（供设置保存与审计同事务写入）。
func (m *Model) InProjectScopeTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// InsertCartSettingAuditTx 在调用方事务内写一条购物车/弃购设置审计。
func (m *Model) InsertCartSettingAuditTx(ctx context.Context, tx *gorm.DB, projectID, oldValue, newValue, operatorID, operatorName string, at time.Time) error {
	return tx.WithContext(ctx).Create(&SettingAuditEntity{
		ID: uuid.NewString(), ProjectID: &projectID, Module: "cart", SettingKey: "cart_settings",
		OldValue: oldValue, NewValue: newValue, OperatorID: operatorID, OperatorName: operatorName, CreateTime: at,
	}).Error
}

// InsertCartSettingAudit 写一条购物车/弃购设置审计。
func (m *Model) InsertCartSettingAudit(ctx context.Context, projectID, operatorID, operatorName string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.InsertCartSettingAuditTx(ctx, tx, projectID, "", "saved", operatorID, operatorName, at)
	})
}

// GetSnapshot 按 id 读一条快照（限本工程）。
func (m *Model) GetSnapshot(ctx context.Context, projectID, id string) (*SnapshotEntity, error) {
	e := &SnapshotEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).Where("project_id = ? AND id = ?", projectID, id).First(e).Error
	})
	return e, err
}

// SetRecoveryCouponIfEmpty 仅当快照仍为 active 且尚未绑定召回券码时写入新券码并累加挽回次数。
// 未命中时返回已存在的券码（或空串，表示快照已失效/删除），防止并发或部分失败覆盖已有券码。
func (m *Model) SetRecoveryCouponIfEmpty(ctx context.Context, projectID, id, code string, at time.Time) (applied bool, currentCode string, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND id = ? AND status = 'active' AND recovery_coupon_code = ''", projectID, id).
			Updates(map[string]any{
				"recovery_coupon_code": code,
				"recovery_attempts":    gorm.Expr("recovery_attempts + 1"),
				"update_time":          at,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 1 {
			applied = true
			currentCode = code
			return nil
		}
		var cur SnapshotEntity
		gerr := tx.WithContext(ctx).Select("recovery_coupon_code").
			Where("project_id = ? AND id = ?", projectID, id).
			First(&cur).Error
		if gerr != nil {
			return gerr
		}
		currentCode = strings.TrimSpace(cur.RecoveryCouponCode)
		return nil
	})
	return applied, currentCode, err
}

// ClaimRecoveryEmail 原子占位挽回邮件发送资格（加行锁核验 status / email / 24h 冷却，占位时先写发送时间并累加尝试次数）。
// 返回 claimed=false 表示不满足发送条件或处于冷却期；发信失败时调用方应通过 ReleaseRecoveryEmail 回滚发送时间（保留 attempts 计数）。
func (m *Model) ClaimRecoveryEmail(ctx context.Context, projectID, id string, now, coolBefore time.Time) (claimed bool, prevSentAt *time.Time, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var cur struct {
			ID                  string     `gorm:"column:id"`
			Status              string     `gorm:"column:status"`
			Email               string     `gorm:"column:email"`
			RecoveryEmailSentAt *time.Time `gorm:"column:recovery_email_sent_at"`
		}
		q := tx.WithContext(ctx).Table("cart_snapshots").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id, status, email, recovery_email_sent_at").
			Where("project_id = ? AND id = ?", projectID, id).
			Limit(1).Scan(&cur)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 || cur.ID == "" {
			return nil
		}
		if cur.Status != "active" || strings.TrimSpace(cur.Email) == "" {
			return nil
		}
		if cur.RecoveryEmailSentAt != nil && !cur.RecoveryEmailSentAt.Before(coolBefore) {
			return nil
		}
		if uerr := tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{
				"recovery_email_sent_at": now,
				"recovery_attempts":      gorm.Expr("recovery_attempts + 1"),
				"update_time":            now,
			}).Error; uerr != nil {
			return uerr
		}
		claimed = true
		prevSentAt = cur.RecoveryEmailSentAt
		return nil
	})
	return claimed, prevSentAt, err
}

// ReleaseRecoveryEmail 在发信失败后恢复 recovery_email_sent_at（保留已累加的 recovery_attempts，避免永久队头阻塞）。
func (m *Model) ReleaseRecoveryEmail(ctx context.Context, projectID, id string, prevSentAt *time.Time, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{"recovery_email_sent_at": prevSentAt, "update_time": at}).Error
	})
}

// MarkRecoveryEmail 记下最近一次挽回邮件的发送时间（不改状态）。
func (m *Model) MarkRecoveryEmail(ctx context.Context, projectID, id string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{"recovery_email_sent_at": at, "update_time": at}).Error
	})
}

// GetSnapshotByVisitor 按访客键读当前工程与站点的快照（无行返回 gorm.ErrRecordNotFound）。
func (m *Model) GetSnapshotByVisitor(ctx context.Context, projectID, siteID, visitorKey string) (*SnapshotEntity, error) {
	e := &SnapshotEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).First(e).Error
	})
	return e, err
}

// MarkCompleted 把指定站点访客快照置为 completed；recoveredAt 非空时同时记下弃购后回来下单的时间。
func (m *Model) MarkCompleted(ctx context.Context, projectID, siteID, visitorKey string, at time.Time, recoveredAt *time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		updates := map[string]any{"status": "completed", "update_time": at, "last_active_at": at}
		if recoveredAt != nil {
			updates["recovered_at"] = *recoveredAt
		}
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).
			Updates(updates).Error
	})
}

// SetEmail 记下访客在指定站点结算流程里填写的邮箱（已有值会被新值覆盖）。
func (m *Model) SetEmail(ctx context.Context, projectID, siteID, visitorKey, email string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).
			Updates(map[string]any{"email": email, "update_time": at}).Error
	})
}

// ListPendingRecovery 查出已进入弃购区间、尚未发过挽回邮件、未超过最大尝试次数且已留存邮箱的活跃快照（限 limit 条）。
// 按尝试次数升序排列，避免反复失败的老快照造成永久队头阻塞。
func (m *Model) ListPendingRecovery(ctx context.Context, projectID string, cutoff time.Time, maxAttempts, limit int) (rows []*SnapshotEntity, err error) {
	if limit <= 0 {
		limit = 50
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND status = 'active' AND last_active_at < ? AND email <> '' AND recovery_email_sent_at IS NULL AND recovery_attempts < ?", projectID, cutoff, maxAttempts).
			Order("recovery_attempts ASC, update_time ASC, last_active_at ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
