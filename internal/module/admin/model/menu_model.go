package adminmodel

import (
	"context"
	"go_wp/pkg/pagination"
	"time"

	"go_wp/pkg/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSysResource = "sys_resource"

const (
	MenuTypeDirectory = 1
	MenuTypeMenu      = 2
	MenuTypeExternal  = 5
)

const (
	MenuStatusDisabled = 0
	MenuStatusEnabled  = 1
)

type MenuEntity struct {
	ID uint64 `gorm:"column:id;primaryKey"`

	PermissionCode *string `gorm:"column:permission_code"`

	Method      string  `gorm:"column:method"`
	Module      string  `gorm:"column:module"`
	APIPath     string  `gorm:"column:api_path"`
	APIMethod   string  `gorm:"column:api_method"`
	Title       string  `gorm:"column:title"`
	TitleKey    *string `gorm:"column:title_key"`
	ParentID    uint64  `gorm:"column:parent_id;default:0"`
	Type        int     `gorm:"column:type;default:2"`
	Path        string  `gorm:"column:path"`
	ExternalURL string  `gorm:"column:external_url"`
	Icon        string  `gorm:"column:icon"`

	Status     int        `gorm:"column:status"`
	IsHidden   int        `gorm:"column:is_hidden;default:0"`
	IsPublic   int        `gorm:"column:is_public;default:0"`
	IsSystem   int        `gorm:"column:is_system;default:0"`
	SortOrder  int        `gorm:"column:sort_order;default:0"`
	Remark     *string    `gorm:"column:remark"`
	CreateBy   uint64     `gorm:"column:create_by"`
	CreateTime *time.Time `gorm:"column:create_time"`
	UpdateBy   uint64     `gorm:"column:update_by"`
	UpdateTime *time.Time `gorm:"column:update_time"`
	DeletedAt  *time.Time `gorm:"column:deleted_at"`
}

func (MenuEntity) TableName() string {
	return tableNameSysResource
}

type MenuModel struct {
	db *gorm.DB
}

func NewMenuModel(db *gorm.DB) *MenuModel {
	return &MenuModel{db: db}
}

func (m *MenuModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&MenuEntity{})
}

func (m *MenuModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

func (e *MenuEntity) BeforeCreate(tx *gorm.DB) error {
	now := time.Now()
	e.CreateTime = &now
	e.UpdateTime = &now
	return nil
}

func (e *MenuEntity) BeforeUpdate(tx *gorm.DB) error {
	now := time.Now()
	e.UpdateTime = &now
	return nil
}

func (m *MenuModel) GetByID(ctx context.Context, id uint64) (*MenuEntity, error) {
	db := m.DB(ctx)
	var entity MenuEntity
	err := db.Where("id = ? AND deleted_at IS NULL", id).First(&entity).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &entity, nil
}

func (m *MenuModel) ListAll(ctx context.Context) ([]MenuEntity, error) {
	var list []MenuEntity
	err := m.DB(ctx).Where("deleted_at IS NULL").Order("sort_order ASC, id ASC").Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

type MenuParentOption struct {
	ExternalURL string
	ID          uint64
	ParentID    uint64
	Title       string
	Type        int
	SortOrder   int
}

type MenuPageRow struct {
	MenuEntity

	HasChildren bool `gorm:"-"`

	Matched bool `gorm:"-"`
}

const menuRootFilter = `deleted_at IS NULL AND (parent_id = 0 OR NOT EXISTS (
				SELECT 1 FROM sys_resource p
				WHERE p.id = sys_resource.parent_id AND p.deleted_at IS NULL
			))`

func (m *MenuModel) ListMenuRootsPage(ctx context.Context, page, limit int) (rows []MenuPageRow, total int64, err error) {
	if limit < 1 {
		limit = 1
	}
	if page < 1 {
		page = 1
	}
	if err = m.DB(ctx).Where(menuRootFilter).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page = pagination.ClampPage(page, limit, total)
	var roots []MenuEntity
	if err = m.DB(ctx).Where(menuRootFilter).Order("sort_order ASC, id ASC").
		Offset((page - 1) * limit).Limit(limit).Find(&roots).Error; err != nil {
		return nil, 0, err
	}
	all, err := m.menuTreeDescendants(ctx, roots)
	if err != nil {
		return nil, 0, err
	}
	rows = menuRowsOf(all, nil)
	return rows, total, nil
}

const menuTreeMaxDepth = 8

func (m *MenuModel) menuTreeDescendants(ctx context.Context, roots []MenuEntity) ([]MenuEntity, error) {
	all := make([]MenuEntity, 0, len(roots))
	seen := make(map[uint64]struct{}, len(roots))
	layer := make([]uint64, 0, len(roots))
	for _, r := range roots {
		if _, ok := seen[r.ID]; ok {
			continue
		}
		seen[r.ID] = struct{}{}
		all = append(all, r)
		layer = append(layer, r.ID)
	}
	for depth := 0; depth < menuTreeMaxDepth && len(layer) > 0; depth++ {
		var children []MenuEntity
		if err := m.DB(ctx).Where("deleted_at IS NULL AND parent_id IN ?", layer).
			Order("sort_order ASC, id ASC").Find(&children).Error; err != nil {
			return nil, err
		}
		next := make([]uint64, 0, len(children))
		for _, c := range children {
			if _, ok := seen[c.ID]; ok {
				continue
			}
			seen[c.ID] = struct{}{}
			all = append(all, c)
			next = append(next, c.ID)
		}
		layer = next
	}
	return all, nil
}

func (m *MenuModel) ListSubtreeIDs(ctx context.Context, rootID uint64) (map[uint64]bool, error) {
	if rootID == 0 {
		return map[uint64]bool{}, nil
	}
	root, err := m.GetByID(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return map[uint64]bool{}, nil
	}
	nodes, err := m.menuTreeDescendants(ctx, []MenuEntity{*root})
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]bool, len(nodes))
	for _, n := range nodes {
		out[n.ID] = true
	}
	return out, nil
}

func (m *MenuModel) ListMenuSearchForest(ctx context.Context, keyword string) ([]MenuPageRow, error) {
	pattern := "%" + database.EscapeLikePattern(keyword) + "%"
	var picked []MenuEntity
	if err := m.DB(ctx).Where("deleted_at IS NULL").
		Where(`(title LIKE ? ESCAPE '\' OR path LIKE ? ESCAPE '\' OR remark LIKE ? ESCAPE '\' OR external_url LIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern).
		Order("sort_order ASC, id ASC").Find(&picked).Error; err != nil {
		return nil, err
	}
	matched := make(map[uint64]bool, len(picked))
	all := make([]MenuEntity, 0, len(picked))
	seen := make(map[uint64]struct{}, len(picked))

	layer := make([]uint64, 0, len(picked))
	for _, p := range picked {
		matched[p.ID] = true
		if _, ok := seen[p.ID]; ok {
			continue
		}
		seen[p.ID] = struct{}{}
		all = append(all, p)
		if p.ParentID != 0 {
			layer = append(layer, p.ParentID)
		}
	}

	for steps := 0; steps < menuTreeMaxDepth && len(layer) > 0; steps++ {
		uniq := make([]uint64, 0, len(layer))
		for _, id := range layer {
			if _, ok := seen[id]; ok {
				continue
			}
			uniq = append(uniq, id)
		}
		if len(uniq) == 0 {
			break
		}
		var parents []MenuEntity
		if err := m.DB(ctx).Where("deleted_at IS NULL AND id IN ?", uniq).
			Order("sort_order ASC, id ASC").Find(&parents).Error; err != nil {
			return nil, err
		}
		layer = layer[:0]
		for _, p := range parents {
			if _, ok := seen[p.ID]; ok {
				continue
			}
			seen[p.ID] = struct{}{}
			all = append(all, p)
			if p.ParentID != 0 {
				layer = append(layer, p.ParentID)
			}
		}
	}
	rows := menuRowsOf(all, matched)
	return rows, nil
}

func menuRowsOf(all []MenuEntity, matched map[uint64]bool) []MenuPageRow {
	hasChild := make(map[uint64]struct{}, len(all))
	for _, m := range all {
		if m.ParentID != 0 {
			hasChild[m.ParentID] = struct{}{}
		}
	}
	out := make([]MenuPageRow, 0, len(all))
	for i := range all {
		_, has := hasChild[all[i].ID]
		out = append(out, MenuPageRow{
			MenuEntity:  all[i],
			HasChildren: has,
			Matched:     matched != nil && matched[all[i].ID],
		})
	}
	return out
}

func (m *MenuModel) ListParentOptions(ctx context.Context) ([]MenuParentOption, error) {
	var options []MenuParentOption
	err := m.DB(ctx).Select("id, parent_id, title, type, external_url, sort_order").
		Where("deleted_at IS NULL").Order("sort_order ASC, id ASC").Find(&options).Error
	return options, err
}

func (m *MenuModel) ListEnabled(ctx context.Context) ([]MenuEntity, error) {
	var list []MenuEntity
	err := m.DB(ctx).
		Where("deleted_at IS NULL AND status = ?", MenuStatusEnabled).
		Order("sort_order ASC, id ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// LockByIDsTx 在调用方事务内按 id 升序锁住这批菜单行。
//
// 权限授予端（RoleMenuSave / AdminMenuSave）和删除端要用同一批实体上的行锁：
// READ COMMITTED 下「A 读到菜单还活着 → B 把该菜单的权限码授予出去并提交 → A 删菜单」
// 是真实反例，只在删除端加锁不够。锁序按 id 升序，与 uniqueIDs 的排序一致，避免互相等待。
func (m *MenuModel) LockByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([]MenuEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []MenuEntity
	err := tx.WithContext(ctx).Model(&MenuEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ? AND deleted_at IS NULL", ids).Order("id ASC").Find(&list).Error
	return list, err
}

var menuUpdateColumns = []string{
	"title",
	"title_key",
	"parent_id",
	"type",
	"path", "method", "api_path", "api_method", "permission_code", "module",
	"external_url",
	"icon",
	"status",
	"is_hidden",
	"is_public",
	"sort_order",
	"remark",
	"update_time",
}

func (m *MenuModel) CreateTx(ctx context.Context, tx *gorm.DB, e *MenuEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *MenuModel) ReplaceTx(ctx context.Context, tx *gorm.DB, e *MenuEntity) error {
	return tx.WithContext(ctx).Model(&MenuEntity{}).Where("id = ? AND deleted_at IS NULL", e.ID).Select(menuUpdateColumns).Updates(e).Error
}

func (m *MenuModel) DeleteBatchTx(ctx context.Context, tx *gorm.DB, ids []uint64) (int64, error) {
	res := tx.WithContext(ctx).Model(&MenuEntity{}).Where("id IN ? AND deleted_at IS NULL", ids).Update("deleted_at", time.Now())
	return res.RowsAffected, res.Error
}

// 结构调整持有资源目录的行锁，确保并发移动不会制造环。
func (m *MenuModel) LockResourcesTx(ctx context.Context, tx *gorm.DB) ([]MenuEntity, error) {
	// 先锁固定的首行，再读取最新快照，避免在等待并发插入提交后仍使用旧快照。
	var rows []MenuEntity
	if err := tx.WithContext(ctx).Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Order("id ASC").Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("deleted_at IS NULL").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (m *MenuModel) ListMenuIDsByPermissionCodes(ctx context.Context, codes []string) ([]uint64, error) {
	var ids []uint64
	if len(codes) == 0 {
		return nil, nil
	}
	err := m.DB(ctx).Where("deleted_at IS NULL AND permission_code IN ?", codes).Order("id ASC").Pluck("id", &ids).Error
	return ids, err
}
