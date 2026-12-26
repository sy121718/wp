package mediamodel

import (
	"context"
	"go_wp/pkg/database"
	"time"

	"gorm.io/gorm"
)

const tableNameSysFileCategory = "sys_file_category"

type FileCategoryEntity struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	CategoryName string     `gorm:"column:category_name"`
	CategoryCode string     `gorm:"column:category_code;uniqueIndex"`
	ParentID     uint64     `gorm:"column:parent_id;default:0"`
	SortOrder    int        `gorm:"column:sort_order;default:0"`
	Icon         *string    `gorm:"column:icon"`
	Status       int        `gorm:"column:status;default:1"`
	CreateBy     *uint64    `gorm:"column:create_by"`
	UpdateBy     *uint64    `gorm:"column:update_by"`
	CreateTime   *time.Time `gorm:"column:create_time"`
	UpdateTime   *time.Time `gorm:"column:update_time"`
}

func (FileCategoryEntity) TableName() string { return tableNameSysFileCategory }

type FileCategoryModel struct {
	db *gorm.DB
}

func NewFileCategoryModel(db *gorm.DB) *FileCategoryModel {
	return &FileCategoryModel{db: db}
}

func (m *FileCategoryModel) catDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&FileCategoryEntity{})
}

func (m *FileCategoryModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// LockTreeTx 在事务内获取文件分类树的咨询锁，串行化并发创建/改父级/删除，防止成环或重名竞争。
func (m *FileCategoryModel) LockTreeTx(ctx context.Context, tx *gorm.DB) error {
	return tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtext('sys_file_category_tree')::bigint)").Error
}

func (m *FileCategoryModel) ListAll(ctx context.Context) ([]FileCategoryEntity, error) {
	var list []FileCategoryEntity
	err := m.catDB(ctx).Where("status = ?", 1).Order("sort_order ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *FileCategoryModel) ListAllTx(ctx context.Context, tx *gorm.DB) ([]FileCategoryEntity, error) {
	var list []FileCategoryEntity
	err := tx.WithContext(ctx).Model(&FileCategoryEntity{}).Where("status = ?", 1).Order("sort_order ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *FileCategoryModel) CreateCategory(ctx context.Context, e *FileCategoryEntity) error {
	return m.catDB(ctx).Create(e).Error
}

func (m *FileCategoryModel) CreateCategoryTx(ctx context.Context, tx *gorm.DB, e *FileCategoryEntity) error {
	return tx.WithContext(ctx).Model(&FileCategoryEntity{}).Create(e).Error
}

func (m *FileCategoryModel) GetCategory(ctx context.Context, id uint64) (*FileCategoryEntity, error) {
	e := &FileCategoryEntity{}
	if err := m.catDB(ctx).Where("id = ? AND status = ?", id, 1).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *FileCategoryModel) GetCategoryTx(ctx context.Context, tx *gorm.DB, id uint64) (*FileCategoryEntity, error) {
	e := &FileCategoryEntity{}
	if err := tx.WithContext(ctx).Model(&FileCategoryEntity{}).Where("id = ? AND status = ?", id, 1).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

// CategoryPatch 是分类的可编辑固定列；nil 表示不改。
type CategoryPatch struct {
	CategoryName *string
	SortOrder    *int
	ParentID     *uint64
	UpdatedAt    time.Time
}

func (m *FileCategoryModel) UpdateCategory(ctx context.Context, id uint64, patch CategoryPatch) error {
	return m.UpdateCategoryTx(ctx, m.db, id, patch)
}

func (m *FileCategoryModel) UpdateCategoryTx(ctx context.Context, tx *gorm.DB, id uint64, patch CategoryPatch) error {
	updates := map[string]any{"update_time": patch.UpdatedAt}
	if patch.CategoryName != nil {
		updates["category_name"] = *patch.CategoryName
	}
	if patch.SortOrder != nil {
		updates["sort_order"] = *patch.SortOrder
	}
	if patch.ParentID != nil {
		updates["parent_id"] = *patch.ParentID
	}
	return tx.WithContext(ctx).Model(&FileCategoryEntity{}).Where("id = ?", id).Updates(updates).Error
}

func (m *FileCategoryModel) HasChildren(ctx context.Context, id uint64) (bool, error) {
	return m.HasChildrenTx(ctx, m.db, id)
}

func (m *FileCategoryModel) HasChildrenTx(ctx context.Context, tx *gorm.DB, id uint64) (bool, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&FileCategoryEntity{}).Where("parent_id = ? AND status = ?", id, 1).Count(&n).Error
	return n > 0, err
}

func (m *FileCategoryModel) DeleteCategory(ctx context.Context, id uint64) error {
	return m.DeleteCategoryTx(ctx, m.db, id)
}

func (m *FileCategoryModel) DeleteCategoryTx(ctx context.Context, tx *gorm.DB, id uint64) error {
	return tx.WithContext(ctx).Model(&FileCategoryEntity{}).Where("id = ?", id).Update("status", 0).Error
}
