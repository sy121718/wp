package cartmodel

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// SnapshotEntity 是 cart_snapshots 的一行（每工程每个访客一行）。
type SnapshotEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    string    `gorm:"column:project_id;not null"`
	VisitorKey   string    `gorm:"column:visitor_key;not null"`
	Items        []byte    `gorm:"column:items;type:jsonb;not null"`
	LineCount    int       `gorm:"column:line_count;not null"`
	ItemCount    int       `gorm:"column:item_count;not null"`
	Total        int64     `gorm:"column:total;not null"`
	Currency     string    `gorm:"column:currency;not null"`
	Status       string    `gorm:"column:status;not null"`
	LastActiveAt time.Time `gorm:"column:last_active_at;not null"`
	RecoveryCouponCode  string     `gorm:"column:recovery_coupon_code;not null"`
	RecoveryEmailSentAt *time.Time `gorm:"column:recovery_email_sent_at"`
	RecoveredAt         *time.Time `gorm:"column:recovered_at"`
	RecoveryAttempts    int        `gorm:"column:recovery_attempts;not null"`
	Email               string     `gorm:"column:email;not null"`
	CreateTime   time.Time `gorm:"column:create_time;not null"`
	UpdateTime   time.Time `gorm:"column:update_time;not null"`
}

func (SnapshotEntity) TableName() string { return "cart_snapshots" }

// Model 是购物车模块的数据访问入口（弃购快照与设置）。
type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// UpsertSnapshot 写入/更新一个访客的购物车快照。
func (m *Model) UpsertSnapshot(ctx context.Context, e *SnapshotEntity) error {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "visitor_key"}},
			DoUpdates: clause.AssignmentColumns([]string{"items", "line_count", "item_count", "total", "currency", "status", "last_active_at", "update_time"}),
		}).Create(e).Error
	})
}

// MarkStatus 把某访客的快照置为终态（completed / cleared）。
func (m *Model) MarkStatus(ctx context.Context, projectID, visitorKey, status string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND visitor_key = ?", projectID, visitorKey).
			Updates(map[string]any{"status": status, "update_time": at, "last_active_at": at}).Error
	})
}

// SettingsEntity 是 cart_settings 的一行（每工程一行）。
type SettingsEntity struct {
	ID                  string    `gorm:"column:id;primaryKey"`
	ProjectID           string    `gorm:"column:project_id;not null"`
	TrackingEnabled     bool      `gorm:"column:tracking_enabled;not null"`
	AbandonAfterMinutes int       `gorm:"column:abandon_after_minutes;not null"`
	RecoveryEnabled            bool   `gorm:"column:recovery_enabled;not null"`
	RecoveryCouponEnabled      bool   `gorm:"column:recovery_coupon_enabled;not null"`
	RecoveryCouponType         string `gorm:"column:recovery_coupon_type;not null"`
	RecoveryCouponAmount       int    `gorm:"column:recovery_coupon_amount;not null"`
	RecoveryCouponExpireDays   int    `gorm:"column:recovery_coupon_expire_days;not null"`
	RecoveryEmailEnabled       bool   `gorm:"column:recovery_email_enabled;not null"`
	RecoveryEmailTemplateKey   string `gorm:"column:recovery_email_template_key;not null"`
	CreateTime          time.Time `gorm:"column:create_time;not null"`
	UpdateTime          time.Time `gorm:"column:update_time;not null"`
}

func (SettingsEntity) TableName() string { return "cart_settings" }

// GetSettings 读购物车/弃购设置；无行返回 gorm.ErrRecordNotFound。
func (m *Model) GetSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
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

// SaveSettings 保存购物车/弃购设置并写设置审计（同一事务）。
func (m *Model) SaveSettings(ctx context.Context, e *SettingsEntity, operatorID, operatorName string) error {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"tracking_enabled", "abandon_after_minutes", "recovery_enabled",
				"recovery_coupon_enabled", "recovery_coupon_type", "recovery_coupon_amount", "recovery_coupon_expire_days",
				"recovery_email_enabled", "recovery_email_template_key", "update_time"}),
		}).Create(e).Error; err != nil {
			return err
		}
		return tx.WithContext(ctx).Create(&SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &e.ProjectID, Module: "cart", SettingKey: "cart_settings",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: e.UpdateTime,
		}).Error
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

// SetRecoveryCoupon 记下为快照生成的召回券码并累加挽回次数。
func (m *Model) SetRecoveryCoupon(ctx context.Context, projectID, id, code string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{
				"recovery_coupon_code": code,
				"recovery_attempts":    gorm.Expr("recovery_attempts + 1"),
				"update_time":          at,
			}).Error
	})
}

// MarkRecoveryEmail 记下最近一次挽回邮件的发送时间（不改状态）。
func (m *Model) MarkRecoveryEmail(ctx context.Context, projectID, id string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{"recovery_email_sent_at": at, "update_time": at}).Error
	})
}

// GetSnapshotByVisitor 按访客键读当前工程的快照（无行返回 gorm.ErrRecordNotFound）。
func (m *Model) GetSnapshotByVisitor(ctx context.Context, projectID, visitorKey string) (*SnapshotEntity, error) {
	e := &SnapshotEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND visitor_key = ?", projectID, visitorKey).First(e).Error
	})
	return e, err
}

// MarkCompleted 把快照置为 completed；recoveredAt 非空时同时记下弃购后回来下单的时间。
func (m *Model) MarkCompleted(ctx context.Context, projectID, visitorKey string, at time.Time, recoveredAt *time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		updates := map[string]any{"status": "completed", "update_time": at, "last_active_at": at}
		if recoveredAt != nil {
			updates["recovered_at"] = *recoveredAt
		}
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND visitor_key = ?", projectID, visitorKey).
			Updates(updates).Error
	})
}

// SetEmail 记下访客在结算流程里填写的邮箱（已有值会被新值覆盖）。
func (m *Model) SetEmail(ctx context.Context, projectID, visitorKey, email string, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND visitor_key = ?", projectID, visitorKey).
			Updates(map[string]any{"email": email, "update_time": at}).Error
	})
}
