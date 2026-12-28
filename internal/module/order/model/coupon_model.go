package model

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

const (
	CouponTypePercent = "percent"
	CouponTypeFixed   = "fixed"
)

const (
	CouponStatusDisabled = 0
	CouponStatusEnabled  = 1
)

type CouponEntity struct {
	Eligibility json.RawMessage `gorm:"column:eligibility;type:jsonb;not null;default:'{}'"`
	AutoApply   bool            `gorm:"column:auto_apply;not null;default:false"`
	ID          uint64          `gorm:"column:id;primaryKey"`
	ProjectID   string          `gorm:"column:project_id"`

	Code string `gorm:"column:code"`
	Name string `gorm:"column:name"`

	DiscountType  string `gorm:"column:discount_type"`
	DiscountValue int64  `gorm:"column:discount_value"`

	MinSubtotal int64 `gorm:"column:min_subtotal"`

	MaxUses   int `gorm:"column:max_uses"`
	UsedCount int `gorm:"column:used_count"`

	PerUserLimit int        `gorm:"column:per_user_limit"`
	StartsAt     *time.Time `gorm:"column:starts_at"`
	EndsAt       *time.Time `gorm:"column:ends_at"`

	Status int `gorm:"column:status"`

	Remark     string    `gorm:"column:remark"`
	CreateBy   uint64    `gorm:"column:create_by"`
	UpdateBy   uint64    `gorm:"column:update_by"`
	CreateTime time.Time `gorm:"column:create_time"`
	UpdateTime time.Time `gorm:"column:update_time"`
}

func (CouponEntity) TableName() string { return "coupons" }

type CouponRedemptionEntity struct {
	ID        uint64 `gorm:"column:id;primaryKey"`
	CouponID  uint64 `gorm:"column:coupon_id"`
	ProjectID string `gorm:"column:project_id"`
	Code      string `gorm:"column:code"`
	OrderID   uint64 `gorm:"column:order_id"`
	OrderNo   string `gorm:"column:order_no"`

	DiscountAmount int64 `gorm:"column:discount_amount"`

	UserID     *uint64   `gorm:"column:user_id"`
	CreateTime time.Time `gorm:"column:create_time"`
}

func (CouponRedemptionEntity) TableName() string { return "coupon_redemptions" }

type CouponFilter struct {
	// IDs 非 nil 时只查这些优惠码；空切片表示没有可见项。
	IDs       []uint64
	ProjectID string
	Keyword   string

	Now       time.Time
	Status    *int
	Started   *bool
	Expired   *bool
	Exhausted *bool
}

type CouponRedemptionFilter struct {
	ProjectID string
	CouponID  uint64
	Code      string
	OrderID   uint64
	Offset    int
	Limit     int
}

type CouponModel struct{ db *gorm.DB }

func NewCouponModel(db *gorm.DB) *CouponModel { return &CouponModel{db: db} }

func (m *CouponModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&CouponEntity{})
}

func (m *CouponModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *CouponModel) Create(ctx context.Context, e *CouponEntity) (err error) {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return m.CreateTx(ctx, tx, e)
	})
}

func (m *CouponModel) CreateTx(ctx context.Context, tx *gorm.DB, e *CouponEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&CouponEntity{}).Create(e).Error
}

func (m *CouponModel) GetByID(ctx context.Context, projectID string, id uint64) (e *CouponEntity, err error) {
	e = &CouponEntity{}
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&CouponEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *CouponModel) GetByCode(ctx context.Context, projectID string, code string) (e *CouponEntity, err error) {
	e = &CouponEntity{}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&CouponEntity{}).Where("project_id = ? AND code = ?", projectID, code).First(e).Error
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *CouponModel) GetByCodeTx(ctx context.Context, tx *gorm.DB, projectID string, code string) (*CouponEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	e := &CouponEntity{}
	if err := tx.WithContext(ctx).Model(&CouponEntity{}).Where("project_id = ? AND code = ?", projectID, code).First(e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *CouponModel) LockByIDTx(ctx context.Context, tx *gorm.DB, projectID string, id uint64) (e *CouponEntity, err error) {
	if strings.TrimSpace(projectID) != "" {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return nil, serr
		}
	}
	e = &CouponEntity{}
	q := tx.WithContext(ctx).Model(&CouponEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)
	if strings.TrimSpace(projectID) != "" {
		q = q.Where("project_id = ?", projectID)
	}
	if err = q.First(e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

// LockByIDsTx 在同一工程内按 id 升序锁定多张券，供批量写在同一事务里复核存在性。
// 稳定的 id 升序是避免两个批量请求反序加锁而死锁的前提。
func (m *CouponModel) LockByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64) (list []*CouponEntity, err error) {
	if tx == nil || len(ids) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	err = tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

// DeleteTx 在调用方事务内删除一张券并返回受影响行数。
// 具名 Tx 方法自带工程作用域：跨工程批次在同一事务里逐段切换，不依赖调用方兜底。
func (m *CouponModel) DeleteTx(ctx context.Context, tx *gorm.DB, projectID string, id uint64) (affected int64, err error) {
	if tx == nil || strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	res := tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("project_id = ? AND id = ?", projectID, id).
		Delete(&CouponEntity{})
	return res.RowsAffected, res.Error
}

// UpdateStatusTx 在调用方事务内只改状态（附带审计列），不整行覆盖其它字段。
// 具名 Tx 方法自带工程作用域，跨工程批次逐段切换。
func (m *CouponModel) UpdateStatusTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64,
	status int, updateBy uint64, now time.Time) (affected int64, err error) {
	if tx == nil || strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	res := tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Updates(map[string]any{
			"status":      status,
			"update_by":   updateBy,
			"update_time": now,
		})
	return res.RowsAffected, res.Error
}

func (m *CouponModel) List(ctx context.Context, f CouponFilter, resolve pagination.Range) (list []*CouponEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.listLocked(tx, f, resolve, &list, &total)
	})
	return list, total, err
}

func (m *CouponModel) listLocked(tx *gorm.DB, f CouponFilter, resolve pagination.Range, list *[]*CouponEntity, total *int64) error {
	q := tx.Model(&CouponEntity{}).Where("project_id = ?", f.ProjectID)
	if f.IDs != nil {
		if len(f.IDs) == 0 {
			return nil
		}
		q = q.Where("id IN ?", f.IDs)
	}
	if f.Status != nil {
		q = q.Where("status = ?", *f.Status)
	}
	if f.Started != nil {
		if *f.Started {
			q = q.Where("starts_at IS NULL OR starts_at <= ?", f.Now)
		} else {
			q = q.Where("starts_at > ?", f.Now)
		}
	}
	if f.Expired != nil {
		if *f.Expired {
			q = q.Where("ends_at IS NOT NULL AND ends_at < ?", f.Now)
		} else {
			q = q.Where("ends_at IS NULL OR ends_at >= ?", f.Now)
		}
	}
	if f.Exhausted != nil {
		if *f.Exhausted {
			q = q.Where("max_uses > 0 AND used_count >= max_uses")
		} else {
			q = q.Where("max_uses = 0 OR used_count < max_uses")
		}
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if err := q.Count(total).Error; err != nil {
		return err
	}
	offset, limit := resolve(*total)
	return q.Order("id DESC").Offset(offset).Limit(limit).Find(list).Error
}

func (m *CouponModel) UpdateFields(ctx context.Context, projectID string, id uint64, fields map[string]any) (err error) {
	if strings.TrimSpace(projectID) == "" {
		return ErrProjectRequired
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&CouponEntity{}).Where("id = ? AND project_id = ?", id, projectID).Updates(fields).Error
	})
}

func (m *CouponModel) CountRedemptions(ctx context.Context, projectID string, couponID uint64, userID *uint64) (n int64, err error) {
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return countRedemptions(ctx, tx.Model(&CouponRedemptionEntity{}), projectID, couponID, userID, &n)
	})
	return n, err
}

func (m *CouponModel) CountRedemptionsTx(ctx context.Context, tx *gorm.DB, projectID string, couponID uint64, userID *uint64) (n int64, err error) {
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	if err = countRedemptions(ctx, tx.Model(&CouponRedemptionEntity{}), projectID, couponID, userID, &n); err != nil {
		return 0, err
	}
	return n, nil
}

func countRedemptions(ctx context.Context, q *gorm.DB, projectID string, couponID uint64, userID *uint64, n *int64) error {
	q = q.WithContext(ctx).Where("project_id = ? AND coupon_id = ?", projectID, couponID)
	if userID != nil {
		q = q.Where("user_id = ?", *userID)
	}
	return q.Count(n).Error
}

func (m *CouponModel) InsertRedemptionTx(ctx context.Context, tx *gorm.DB, e *CouponRedemptionEntity) (inserted bool, err error) {

	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return false, serr
	}
	res := tx.WithContext(ctx).Model(&CouponRedemptionEntity{}).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "coupon_id"}, {Name: "order_id"}},
			DoNothing: true,
		}).
		Create(e)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (m *CouponModel) GetRedemptionByOrderTx(ctx context.Context, tx *gorm.DB, orderID uint64) (e *CouponRedemptionEntity, err error) {
	if orderID == 0 {
		return nil, nil
	}
	e = &CouponRedemptionEntity{}
	if err = tx.WithContext(ctx).Model(&CouponRedemptionEntity{}).
		Where("order_id = ?", orderID).First(e).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return e, nil
}

func (m *CouponModel) ReleaseRedemptionByOrderTx(ctx context.Context, tx *gorm.DB, orderID uint64) (released bool, err error) {
	red, err := m.GetRedemptionByOrderTx(ctx, tx, orderID)
	if err != nil || red == nil {
		return false, err
	}
	res := tx.WithContext(ctx).Where("id = ?", red.ID).Delete(&CouponRedemptionEntity{})
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	dec := tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("id = ? AND used_count > 0", red.CouponID).
		UpdateColumns(map[string]any{"used_count": gorm.Expr("used_count - 1"), "update_time": time.Now()})
	if dec.Error != nil {
		return false, dec.Error
	}
	return true, nil
}

func (m *CouponModel) IncrementUsedTx(ctx context.Context, tx *gorm.DB, couponID uint64) (ok bool, err error) {
	res := tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("id = ? AND (max_uses = 0 OR used_count < max_uses)", couponID).
		UpdateColumns(map[string]any{"used_count": gorm.Expr("used_count + 1"), "update_time": time.Now()})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// 核销金额按原订单币种存储。保留无法关联订单的历史记录，不推测币种。
type CouponRedemptionRow struct {
	CouponRedemptionEntity
	Currency string
}

func (m *CouponModel) ListRedemptions(ctx context.Context, f CouponRedemptionFilter, resolve pagination.Range) (list []*CouponRedemptionRow, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.Model(&CouponRedemptionEntity{}).Where("coupon_redemptions.project_id = ?", f.ProjectID)
		if f.CouponID != 0 {
			q = q.Where("coupon_redemptions.coupon_id = ?", f.CouponID)
		}
		if code := strings.TrimSpace(f.Code); code != "" {
			q = q.Where("coupon_redemptions.code = ?", code)
		}
		if f.OrderID != 0 {
			q = q.Where("coupon_redemptions.order_id = ?", f.OrderID)
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		offset, limit := resolve(total)
		if total == 0 || limit <= 0 {
			return nil
		}
		return q.Select("coupon_redemptions.*, o.currency").
			Joins("LEFT JOIN orders AS o ON o.id = coupon_redemptions.order_id AND o.project_id = coupon_redemptions.project_id").
			Order("coupon_redemptions.id DESC").Offset(offset).Limit(limit).Find(&list).Error
	})
	return list, total, err
}

// LocateProjectIDs 按券 id 反查所属工程投影（每个候选工程一次 IN 查询，避免逐 id GetByID）。
func (m *CouponModel) LocateProjectIDs(ctx context.Context, ids []uint64, projectIDs []string) (map[uint64]string, error) {
	out := make(map[uint64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	pending := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		pending = append(pending, id)
	}
	err := m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, projectID := range projectIDs {
			if len(pending) == 0 || ctx.Err() != nil {
				break
			}
			pid := strings.TrimSpace(projectID)
			if pid == "" {
				continue
			}
			if serr := rls.ScopeTx(tx, pid); serr != nil {
				return serr
			}
			type row struct {
				ID        uint64 `gorm:"column:id"`
				ProjectID string `gorm:"column:project_id"`
			}
			var rows []row
			if qerr := tx.Model(&CouponEntity{}).Select("id", "project_id").
				Where("project_id = ? AND id IN ?", pid, pending).Find(&rows).Error; qerr != nil {
				return qerr
			}
			hit := make(map[uint64]struct{}, len(rows))
			for _, r := range rows {
				out[r.ID] = r.ProjectID
				hit[r.ID] = struct{}{}
			}
			next := pending[:0]
			for _, id := range pending {
				if _, ok := hit[id]; !ok {
					next = append(next, id)
				}
			}
			pending = next
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CountRedemptionsByCouponIDsTx 一次分组计数多张券的核销记录（批量删除消除逐券计数查询）。
func (m *CouponModel) CountRedemptionsByCouponIDsTx(ctx context.Context, tx *gorm.DB, projectID string, couponIDs []uint64) (map[uint64]int64, error) {
	out := make(map[uint64]int64, len(couponIDs))
	if tx == nil || len(couponIDs) == 0 {
		return out, nil
	}
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	type row struct {
		CouponID uint64 `gorm:"column:coupon_id"`
		N        int64  `gorm:"column:n"`
	}
	var rows []row
	if err := tx.WithContext(ctx).Model(&CouponRedemptionEntity{}).
		Select("coupon_id, COUNT(*) AS n").
		Where("project_id = ? AND coupon_id IN ?", projectID, couponIDs).
		Group("coupon_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.CouponID] = r.N
	}
	return out, nil
}

// DeleteByIDsTx 在调用方事务内一次删除同工程多张券。
func (m *CouponModel) DeleteByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64) (affected int64, err error) {
	if tx == nil || strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	res := tx.WithContext(ctx).Model(&CouponEntity{}).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Delete(&CouponEntity{})
	return res.RowsAffected, res.Error
}

// AutomaticCandidates 一次取本工程自动券，锁内复核时锁住候选行，禁截断后悄悄换最优结果。
func (m *CouponModel) AutomaticCandidates(ctx context.Context, projectID string, afterID uint64, limit int, now time.Time) (rows []*CouponEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Where("project_id=? AND auto_apply AND status=? AND id>?", projectID, CouponStatusEnabled, afterID).Where("(starts_at IS NULL OR starts_at<=?) AND (ends_at IS NULL OR ends_at>=?) AND (max_uses=0 OR used_count<max_uses)", now, now).Order("id").Limit(limit)
		if database.InTx(ctx) {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		return q.Find(&rows).Error
	})
	return
}
func (m *CouponModel) RedemptionCountsForUser(ctx context.Context, projectID string, ids []uint64, userID uint64) (map[uint64]int64, error) {
	out := map[uint64]int64{}
	if len(ids) == 0 || userID == 0 {
		return out, nil
	}
	var rows []struct {
		CouponID uint64
		N        int64
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&CouponRedemptionEntity{}).Select("coupon_id,COUNT(*) AS n").Where("project_id=? AND coupon_id IN ? AND user_id=?", projectID, ids, userID).Group("coupon_id").Scan(&rows).Error
	})
	for _, r := range rows {
		out[r.CouponID] = r.N
	}
	return out, err
}
