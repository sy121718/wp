package adminmodel

import (
	"context"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/pagination"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSysRole = "sys_role"

const (
	RoleStatusDisabled = 0
	RoleStatusEnabled  = 1
)

type RoleEntity struct {
	ID       uint64 `gorm:"column:id;primaryKey"`
	RoleCode string `gorm:"column:role_code;uniqueIndex"`
	RoleName string `gorm:"column:role_name"`

	Status     int        `gorm:"column:status"`
	IsSystem   int        `gorm:"column:is_system;default:0"`
	SortOrder  int        `gorm:"column:sort_order;default:0"`
	Remark     *string    `gorm:"column:remark"`
	CreateBy   uint64     `gorm:"column:create_by"`
	CreateTime *time.Time `gorm:"column:create_time"`
	UpdateBy   uint64     `gorm:"column:update_by"`
	UpdateTime *time.Time `gorm:"column:update_time"`
}

func (RoleEntity) TableName() string {
	return tableNameSysRole
}

type RoleModel struct {
	db *gorm.DB
}

func NewRoleModel(db *gorm.DB) *RoleModel {
	return &RoleModel{db: db}
}

func (m *RoleModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&RoleEntity{})
}

func (e *RoleEntity) BeforeCreate(tx *gorm.DB) error {
	now := time.Now()
	e.CreateTime = &now
	e.UpdateTime = &now
	return nil
}

func (e *RoleEntity) BeforeUpdate(tx *gorm.DB) error {
	now := time.Now()
	e.UpdateTime = &now
	return nil
}

func (m *RoleModel) GetByID(ctx context.Context, id uint64) (*RoleEntity, error) {
	var entity RoleEntity
	err := m.DB(ctx).Where("id = ?", id).First(&entity).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

func (m *RoleModel) GetByCode(ctx context.Context, code string) (*RoleEntity, error) {
	var entity RoleEntity
	err := m.DB(ctx).Where("role_code = ?", code).First(&entity).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

func (m *RoleModel) filteredList(ctx context.Context, keyword string) *gorm.DB {
	query := m.DB(ctx)
	if keyword != "" {
		escaped := "%" + database.EscapeLikePattern(keyword) + "%"
		query = query.Where("role_code LIKE ? ESCAPE '\\' OR role_name LIKE ? ESCAPE '\\'", escaped, escaped)
	}
	return query
}

func (m *RoleModel) ListPage(ctx context.Context, keyword string, resolve pagination.Range) ([]RoleEntity, int64, error) {
	q := m.filteredList(ctx, keyword)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	var rows []RoleEntity
	err := q.Order("sort_order ASC, id ASC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

func (m *RoleModel) ListByIDs(ctx context.Context, ids []uint64) ([]RoleEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []RoleEntity
	err := m.DB(ctx).Where("id IN ?", ids).Order("sort_order ASC, id ASC").Find(&list).Error
	return list, err
}

func (m *RoleModel) ListByCodes(ctx context.Context, codes []string) ([]RoleEntity, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	var list []RoleEntity
	err := m.DB(ctx).Where("role_code IN ?", codes).Find(&list).Error
	return list, err
}

func (m *RoleModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *RoleModel) CreateTx(ctx context.Context, tx *gorm.DB, e *RoleEntity) error {
	return tx.WithContext(ctx).Model(&RoleEntity{}).Create(e).Error
}

// LockByCodesTx 在调用方事务内锁住这批角色编码对应的角色行。
//
// ORDER BY id：加锁顺序由这条 SQL 决定。成员授予（AdminRoleSave / RoleUserSave）
// 与角色删除端都锁 sys_role，两端必须按同一顺序排队；用 WHERE role_code IN 只是筛行。
func (m *RoleModel) LockByCodesTx(ctx context.Context, tx *gorm.DB, codes []string) ([]RoleEntity, error) {
	var list []RoleEntity
	if len(codes) == 0 {
		return list, nil
	}
	err := tx.WithContext(ctx).Model(&RoleEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("role_code IN ?", codes).Order("id ASC").Find(&list).Error
	return list, err
}

func (m *RoleModel) LockByIDTx(ctx context.Context, tx *gorm.DB, id uint64) (*RoleEntity, error) {
	rows, err := m.LockByIDsTx(ctx, tx, []uint64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// LockByIDsTx 在调用方事务内按 id 升序一次锁定多条角色行，避免循环加锁与锁序反转。
func (m *RoleModel) LockByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([]RoleEntity, error) {
	var list []RoleEntity
	if len(ids) == 0 {
		return list, nil
	}
	err := tx.WithContext(ctx).Model(&RoleEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).Order("id ASC").Find(&list).Error
	return list, err
}

var roleUpdateColumns = []string{"role_name", "status", "sort_order", "remark", "update_by", "update_time"}

func (m *RoleModel) UpdateTx(ctx context.Context, tx *gorm.DB, e *RoleEntity) error {
	now := time.Now()
	e.UpdateTime = &now
	return tx.WithContext(ctx).Model(&RoleEntity{}).Where("id = ?", e.ID).
		Select(roleUpdateColumns).Updates(e).Error
}

func (m *RoleModel) Delete(ctx context.Context, id uint64) error {
	return m.DB(ctx).Where("id = ?", id).Delete(&RoleEntity{}).Error
}

func (m *RoleModel) DeleteTx(ctx context.Context, tx *gorm.DB, id uint64) error {
	_, err := m.deleteByIDsTx(ctx, tx, []uint64{id})
	return err
}

// DeleteByIDsTx 在调用方事务内批量删除，返回实际删除行数。
// 批量走一条 SQL：调用方据此判断「是不是全删掉了」，不逐条累计。
func (m *RoleModel) DeleteByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (int64, error) {
	return m.deleteByIDsTx(ctx, tx, ids)
}

func (m *RoleModel) deleteByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	result := tx.WithContext(ctx).Model(&RoleEntity{}).Where("id IN ?", ids).Delete(&RoleEntity{})
	return result.RowsAffected, result.Error
}

// RoleSnapshotRow 是快照需要的「启用角色」最小事实。
type RoleSnapshotRow struct {
	ID       uint64 `gorm:"column:id"`
	RoleCode string `gorm:"column:role_code"`
}

// ListEnabledRolesTx 读启用角色（事务内）。
func (m *RoleModel) ListEnabledRolesTx(ctx context.Context, tx *gorm.DB) ([]RoleSnapshotRow, error) {
	var rows []RoleSnapshotRow
	err := tx.WithContext(ctx).Model(&RoleEntity{}).
		Select("id, role_code").
		Where("status = ?", RoleStatusEnabled).
		Order("id ASC").
		Scan(&rows).Error
	return rows, err
}

// ListBasicAll 角色目录按需包含停用项，供管理员核对现有绑定。
func (m *RoleModel) ListBasicAll(ctx context.Context, enabledOnly bool) ([]RoleEntity, error) {
	var rows []RoleEntity
	q := m.DB(ctx).Select("id", "role_code", "role_name", "status")
	if enabledOnly {
		q = q.Where("status = ?", RoleStatusEnabled)
	}
	err := q.Order("sort_order ASC, id ASC").Find(&rows).Error
	return rows, err
}
