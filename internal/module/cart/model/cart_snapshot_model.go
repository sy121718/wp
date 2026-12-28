package cartmodel

import (
	"context"
	"go_wp/pkg/pagination"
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
	UserID              *uint64    `gorm:"column:user_id"`
	LastOrderID         *uint64    `gorm:"column:last_order_id"`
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
				"user_id":                gorm.Expr("COALESCE(EXCLUDED.user_id, cart_snapshots.user_id)"),
				"last_order_id":          gorm.Expr("CASE WHEN " + shouldReset + " THEN NULL ELSE cart_snapshots.last_order_id END"),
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

// SnapshotFilter 描述弃购监控查询的筛选条件。
type SnapshotFilter struct {
	Sites     []string
	ProjectID string
	Status    string
	Keyword   string
	From      *time.Time
	To        *time.Time
	Cutoff    time.Time
}

func applySnapshotFilter(q *gorm.DB, f SnapshotFilter) *gorm.DB {
	q = q.Where("project_id = ? AND site_id IN ?", f.ProjectID, f.Sites)
	switch f.Status {
	case "abandoned":
		q = q.Where("status = 'active' AND last_active_at < ?", f.Cutoff)
	case "active":
		q = q.Where("status = 'active' AND last_active_at >= ?", f.Cutoff)
	case "completed":
		q = q.Where("status = 'completed'")
	default:
		q = q.Where("status <> 'cleared'")
	}
	if f.From != nil {
		q = q.Where("last_active_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("last_active_at < ?", *f.To)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(email ILIKE ? OR visitor_key ILIKE ? OR recovery_coupon_code ILIKE ?)", like, like, like)
	}
	return q
}

// ListSnapshots 按展示状态筛选快照并分页；cutoff 之前仍为 active 的即「已弃购」。
func (m *Model) ListSnapshots(ctx context.Context, projectID string, sites []string, status string, cutoff time.Time, resolve pagination.Range) (rows []*SnapshotEntity, total int64, err error) {
	return m.ListSnapshotsFiltered(ctx, SnapshotFilter{
		ProjectID: projectID, Sites: sites, Status: status, Cutoff: cutoff,
	}, resolve)
}

// ListSnapshotsFiltered 按工程、状态、日期区间与关键词筛选快照并分页。
func (m *Model) ListSnapshotsFiltered(ctx context.Context, f SnapshotFilter, resolve pagination.Range) (rows []*SnapshotEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := applySnapshotFilter(tx.WithContext(ctx).Model(&SnapshotEntity{}), f)
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		return q.Order("last_active_at DESC").Offset(offset).Limit(limit).Find(&rows).Error
	})
	return rows, total, err
}

// ListSnapshotsByCustomer 按已登录客户 ID 或邮箱查询其在本工程内的购物车快照（不含 cleared）。
func (m *Model) ListSnapshotsByCustomer(ctx context.Context, projectID string, sites []string, userID uint64, email string, limit int) (rows []*SnapshotEntity, err error) {
	if strings.TrimSpace(projectID) == "" || (userID == 0 && strings.TrimSpace(email) == "") {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id IN ? AND status <> 'cleared'", projectID, sites)
		em := strings.TrimSpace(email)
		switch {
		case userID > 0 && em != "":
			q = q.Where("(user_id = ? OR LOWER(email) = LOWER(?))", userID, em)
		case userID > 0:
			q = q.Where("user_id = ?", userID)
		default:
			q = q.Where("LOWER(email) = LOWER(?)", em)
		}
		return q.Order("last_active_at DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// CountSnapshotsByStatus 用单次聚合 SQL 返回 active / abandoned / completed 三态快照总数。
func (m *Model) CountSnapshotsByStatus(ctx context.Context, projectID string, sites []string, cutoff time.Time) (map[string]int64, error) {
	return m.CountSnapshotsFiltered(ctx, projectID, sites, cutoff, nil, nil, "")
}

// CountSnapshotsFiltered 按日期区间和关键词聚合统计 active / abandoned / completed / recovered 数量。
func (m *Model) CountSnapshotsFiltered(ctx context.Context, projectID string, sites []string, cutoff time.Time, from, to *time.Time, keyword string) (map[string]int64, error) {
	out := map[string]int64{"active": 0, "abandoned": 0, "completed": 0, "recovered": 0}
	var row struct {
		Active    int64 `gorm:"column:active"`
		Abandoned int64 `gorm:"column:abandoned"`
		Completed int64 `gorm:"column:completed"`
		Recovered int64 `gorm:"column:recovered"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Table("cart_snapshots").
			Select(`COUNT(*) FILTER (WHERE status = 'active' AND last_active_at >= ?) AS active,
				COUNT(*) FILTER (WHERE status = 'active' AND last_active_at < ?) AS abandoned,
				COUNT(*) FILTER (WHERE status = 'completed') AS completed,
				COUNT(*) FILTER (WHERE status = 'completed' AND recovered_at IS NOT NULL) AS recovered`, cutoff, cutoff).
			Where("project_id = ? AND site_id IN ? AND status <> 'cleared'", projectID, sites)
		if from != nil {
			q = q.Where("last_active_at >= ?", *from)
		}
		if to != nil {
			q = q.Where("last_active_at < ?", *to)
		}
		if kw := strings.TrimSpace(keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("(email ILIKE ? OR visitor_key ILIKE ? OR recovery_coupon_code ILIKE ?)", like, like, like)
		}
		return q.Scan(&row).Error
	})
	if err != nil {
		return out, err
	}
	out["active"], out["abandoned"], out["completed"], out["recovered"] = row.Active, row.Abandoned, row.Completed, row.Recovered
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
		applied, currentCode, err = m.SetRecoveryCouponIfEmptyTx(ctx, tx, projectID, id, code, at)
		return err
	})
	return applied, currentCode, err
}

// SetRecoveryCouponIfEmptyTx 在调用方事务内条件写入召回券码，与创建优惠券同事务提交以消除孤儿券。
func (m *Model) SetRecoveryCouponIfEmptyTx(ctx context.Context, tx *gorm.DB, projectID, id, code string, at time.Time) (applied bool, currentCode string, err error) {
	res := tx.WithContext(ctx).Model(&SnapshotEntity{}).
		Where("project_id = ? AND id = ? AND status = 'active' AND recovery_coupon_code = ''", projectID, id).
		Updates(map[string]any{
			"recovery_coupon_code": code,
			"recovery_attempts":    gorm.Expr("recovery_attempts + 1"),
			"update_time":          at,
		})
	if res.Error != nil {
		return false, "", res.Error
	}
	if res.RowsAffected == 1 {
		return true, code, nil
	}
	var cur SnapshotEntity
	gerr := tx.WithContext(ctx).Select("recovery_coupon_code").
		Where("project_id = ? AND id = ?", projectID, id).
		First(&cur).Error
	if gerr != nil {
		return false, "", gerr
	}
	return false, strings.TrimSpace(cur.RecoveryCouponCode), nil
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

// MarkCompleted 把指定站点访客快照置为 completed；recoveredAt / userID / orderID 非空时一并回填。
func (m *Model) MarkCompleted(ctx context.Context, projectID, siteID, visitorKey string, at time.Time, recoveredAt *time.Time, userID, orderID *uint64) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		updates := map[string]any{"status": "completed", "update_time": at, "last_active_at": at}
		if recoveredAt != nil {
			updates["recovered_at"] = *recoveredAt
		}
		if userID != nil && *userID > 0 {
			updates["user_id"] = *userID
		}
		if orderID != nil && *orderID > 0 {
			updates["last_order_id"] = *orderID
		}
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).
			Updates(updates).Error
	})
}

// SetEmail 记下访客在指定站点结算流程里填写的邮箱（已有值会被新值覆盖）；userID 非空时同步回填。
func (m *Model) SetEmail(ctx context.Context, projectID, siteID, visitorKey, email string, userID *uint64, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		updates := map[string]any{"email": email, "update_time": at}
		if userID != nil && *userID > 0 {
			updates["user_id"] = *userID
		}
		return tx.WithContext(ctx).Model(&SnapshotEntity{}).
			Where("project_id = ? AND site_id = ? AND visitor_key = ?", projectID, siteID, visitorKey).
			Updates(updates).Error
	})
}
