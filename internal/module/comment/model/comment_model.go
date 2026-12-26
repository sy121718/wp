package commentmodel

import (
	"context"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	commentenums "go_wp/internal/module/comment/enums"
	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

type Entity struct {
	ID int64 `gorm:"column:id;primaryKey"`

	ProjectID string `gorm:"column:project_id"`

	EntityType string `gorm:"column:entity_type"`

	EntityID string `gorm:"column:entity_id"`

	UserID uint64 `gorm:"column:user_id"`

	ParentID *int64 `gorm:"column:parent_id"`

	Body string `gorm:"column:body"`

	Rating *int `gorm:"column:rating"`

	VerifiedPurchase bool `gorm:"column:verified_purchase"`

	Locale string `gorm:"column:locale"`

	Status string `gorm:"column:status"`

	AuthorIPHash string `gorm:"column:author_ip_hash"`

	ReviewedBy *uint64 `gorm:"column:reviewed_by"`

	ReviewedAt *time.Time `gorm:"column:reviewed_at"`

	CreateTime time.Time  `gorm:"column:create_time"`
	UpdateTime time.Time  `gorm:"column:update_time"`
	DeletedAt  *time.Time `gorm:"column:deleted_at"`
}

func (Entity) TableName() string { return "comments" }

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&Entity{})
}

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *Model) TransactionScoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (m *Model) Insert(ctx context.Context, e *Entity) error {
	if e == nil {
		return gorm.ErrInvalidData
	}
	return m.TransactionScoped(ctx, e.ProjectID, func(tx *gorm.DB) error {
		return m.InsertTx(ctx, tx, e)
	})
}

func (m *Model) InsertTx(ctx context.Context, tx *gorm.DB, e *Entity) error {
	if e == nil || tx == nil {
		return gorm.ErrInvalidData
	}
	now := time.Now()
	if e.CreateTime.IsZero() {
		e.CreateTime = now
	}
	if e.UpdateTime.IsZero() {
		e.UpdateTime = now
	}
	if strings.TrimSpace(e.Status) == "" {

		e.Status = commentenums.StatusPending
	}
	return tx.WithContext(ctx).Model(&Entity{}).Create(e).Error
}

func (m *Model) ListTopLevel(ctx context.Context, projectID, entityType, entityID string, limit, offset int) (list []*Entity, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		list, ierr = m.ListTopLevelTx(ctx, tx, projectID, entityType, entityID, limit, offset)
		return ierr
	})
	return list, err
}

func (m *Model) ListTopLevelTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, limit, offset int) (list []*Entity, err error) {
	err = tx.WithContext(ctx).Model(&Entity{}).
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status = ? AND parent_id IS NULL AND deleted_at IS NULL",
			projectID, entityType, entityID, commentenums.StatusApproved).
		Order("create_time DESC, id DESC").
		Limit(limit).Offset(offset).
		Find(&list).Error
	return list, err
}

func (m *Model) CountTopLevel(ctx context.Context, projectID, entityType, entityID string) (total int64, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		total, ierr = m.CountTopLevelTx(ctx, tx, projectID, entityType, entityID)
		return ierr
	})
	return total, err
}

func (m *Model) CountTopLevelTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) (total int64, err error) {
	err = tx.WithContext(ctx).Model(&Entity{}).
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status = ? AND parent_id IS NULL AND deleted_at IS NULL",
			projectID, entityType, entityID, commentenums.StatusApproved).
		Count(&total).Error
	return total, err
}

func (m *Model) ListRepliesOf(ctx context.Context, projectID, entityType, entityID string, parentIDs []int64) (list []*Entity, err error) {
	if len(parentIDs) == 0 {
		return nil, nil
	}
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		list, ierr = m.ListRepliesOfTx(ctx, tx, projectID, entityType, entityID, parentIDs)
		return ierr
	})
	return list, err
}

func (m *Model) ListRepliesOfTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, parentIDs []int64) (list []*Entity, err error) {
	if len(parentIDs) == 0 {
		return nil, nil
	}
	err = tx.WithContext(ctx).Model(&Entity{}).
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status = ? AND parent_id IN ? AND deleted_at IS NULL",
			projectID, entityType, entityID, commentenums.StatusApproved, parentIDs).
		Order("create_time ASC, id ASC").
		Find(&list).Error
	return list, err
}

func (m *Model) GetByID(ctx context.Context, projectID string, id int64) (e *Entity, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var row Entity
		ferr := tx.WithContext(ctx).Model(&Entity{}).
			Where("id = ? AND project_id = ? AND deleted_at IS NULL", id, projectID).
			First(&row).Error
		if ferr == gorm.ErrRecordNotFound {
			return nil
		}
		if ferr != nil {
			return ferr
		}
		e = &row
		return nil
	})
	return e, err
}

type ReviewQuery struct {
	ProjectID string

	IDs []int64

	Statuses []string

	EntityType  string
	EntityTypes []string

	// EntityIDs 是「按对象关键词解析出来的候选 id」；非空时只保留这些对象的评论。
	EntityIDs []string

	Rating       *int
	VerifiedOnly bool

	Keyword string
}

// reviewFilter 让同一工程事务中的计数和取数共用全部筛选条件。
func reviewFilter(ctx context.Context, tx *gorm.DB, q ReviewQuery) *gorm.DB {
	db := tx.WithContext(ctx).Model(&Entity{}).
		Where("project_id = ? AND deleted_at IS NULL", q.ProjectID)
	if len(q.IDs) > 0 {
		db = db.Where("id IN ?", q.IDs)
	}
	if len(q.Statuses) > 0 {
		db = db.Where("status IN ?", q.Statuses)
	}
	if len(q.EntityTypes) > 0 {
		db = db.Where("entity_type IN ?", q.EntityTypes)
	} else if q.EntityType != "" {
		db = db.Where("entity_type = ?", q.EntityType)
	}
	if len(q.EntityIDs) > 0 {
		db = db.Where("entity_id IN ?", q.EntityIDs)
	}
	if q.Rating != nil && *q.Rating >= 1 && *q.Rating <= 5 {
		db = db.Where("rating = ?", *q.Rating)
	}
	if q.VerifiedOnly {
		db = db.Where("verified_purchase = true")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {

		db = db.Where("body ILIKE ? ESCAPE '\\'", "%"+database.EscapeLikePattern(kw)+"%")
	}
	return db
}

func (m *Model) ListForReviewTx(ctx context.Context, tx *gorm.DB, q ReviewQuery, resolve pagination.Range) ([]*Entity, int64, error) {
	db := reviewFilter(ctx, tx, q)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	var list []*Entity
	err := db.
		Order("CASE WHEN status = '" + commentenums.StatusPending + "' THEN 0 ELSE 1 END ASC, create_time DESC, id DESC").
		Limit(limit).Offset(offset).Find(&list).Error
	return list, total, err
}

// CountApprovedByEntity 一次聚合出「每实体已通过评论数」，供内容/商品列表的评论列使用。
//
// 按 (entity_type, entity_id) 分组而不是逐条 Count：列表一屏 20 行，
// 逐条查就是 20 次往返。id 集合为空时直接返回空表，不构造空 IN。
func (m *Model) CountApprovedByEntity(ctx context.Context, projectID, entityType string, entityIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(entityIDs))
	if len(entityIDs) == 0 {
		return out, nil
	}
	type row struct {
		EntityID string `gorm:"column:entity_id"`
		N        int    `gorm:"column:n"`
	}
	rows := make([]row, 0, len(entityIDs))
	err := m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&Entity{}).
			Select("entity_id, COUNT(*) AS n").
			Where("project_id = ? AND entity_type = ? AND status = ? AND deleted_at IS NULL AND entity_id IN ?",
				projectID, entityType, commentenums.StatusApproved, entityIDs).
			Group("entity_id").
			Scan(&rows).Error
	})
	if err != nil {
		return map[string]int{}, err
	}
	for _, r := range rows {
		out[r.EntityID] = r.N
	}
	return out, nil
}

func (m *Model) UpdateStatus(ctx context.Context, projectID string, ids []int64, status string, reviewerID uint64) (affected int64, err error) {
	return m.UpdateStatusGroups(ctx, projectID, map[string][]int64{status: ids}, reviewerID)
}

// UpdateStatusGroups 在一个事务里按状态分组落定：同一屏里「通过」和「驳回」混着点，
// 要么全部落下、要么一条都不落 —— 半批生效会让审核人无法复述发生了什么。
func (m *Model) UpdateStatusGroups(ctx context.Context, projectID string, groups map[string][]int64, reviewerID uint64) (affected int64, err error) {
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var uerr error
		affected, uerr = m.UpdateStatusGroupsTx(ctx, tx, projectID, groups, reviewerID)
		return uerr
	})
	return affected, err
}

// UpdateStatusGroupsTx 在调用方事务内按状态分组落定审核状态。
func (m *Model) UpdateStatusGroupsTx(ctx context.Context, tx *gorm.DB, projectID string, groups map[string][]int64, reviewerID uint64) (affected int64, err error) {
	statuses := make([]string, 0, len(groups))
	for status, ids := range groups {
		if len(ids) == 0 {
			continue
		}
		statuses = append(statuses, status)
	}
	if len(statuses) == 0 {
		return 0, nil
	}
	sort.Strings(statuses)
	now := time.Now()
	for _, status := range statuses {
		res := tx.WithContext(ctx).Model(&Entity{}).
			Where("id IN ? AND project_id = ? AND deleted_at IS NULL", groups[status], projectID).
			Updates(map[string]any{
				"status":      status,
				"reviewed_by": reviewerID,
				"reviewed_at": now,
				"update_time": now,
			})
		if res.Error != nil {
			return 0, res.Error
		}
		affected += res.RowsAffected
	}
	return affected, nil
}

// RatingCounts 聚合指定实体已过审评论的 1..5 星分布计数。
func (m *Model) RatingCounts(ctx context.Context, projectID, entityType, entityID string) (map[int]int, error) {
	var out map[int]int
	err := m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var rerr error
		out, rerr = m.RatingCountsTx(ctx, tx, projectID, entityType, entityID)
		return rerr
	})
	if err != nil {
		return make(map[int]int, 5), err
	}
	return out, nil
}

// RatingCountsTx 在调用方事务内聚合指定实体已过审评论的 1..5 星分布计数。
func (m *Model) RatingCountsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) (map[int]int, error) {
	out := make(map[int]int, 5)
	type row struct {
		Rating int `gorm:"column:rating"`
		N      int `gorm:"column:n"`
	}
	var rows []row
	err := tx.WithContext(ctx).Model(&Entity{}).
		Select("rating, COUNT(*)::int AS n").
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND status = ? AND rating IS NOT NULL AND deleted_at IS NULL",
			projectID, entityType, entityID, commentenums.StatusApproved).
		Group("rating").
		Scan(&rows).Error
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		if r.Rating >= 1 && r.Rating <= 5 {
			out[r.Rating] = r.N
		}
	}
	return out, nil
}

// ListByIDs 按工程与主键批量读取未删除评论（审核后触发同步钩子用）。
func (m *Model) ListByIDs(ctx context.Context, projectID string, ids []int64) (list []*Entity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var lerr error
		list, lerr = m.ListByIDsTx(ctx, tx, projectID, ids)
		return lerr
	})
	return list, err
}

// ListByIDsTx 在调用方事务内按工程与主键批量读取未删除评论。
func (m *Model) ListByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []int64) (list []*Entity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = tx.WithContext(ctx).Model(&Entity{}).
		Where("project_id = ? AND id IN ? AND deleted_at IS NULL", projectID, ids).
		Find(&list).Error
	return list, err
}
