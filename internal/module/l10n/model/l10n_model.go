package l10nmodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

// Model 是 sys_localization 的唯一读写入单元：所有访问都在工程作用域事务内。
type Model struct {
	db    *gorm.DB
	store *l10n.Store
}

// New 构造模型。
func New(db *gorm.DB) *Model {
	return &Model{db: db, store: l10n.NewStore(db)}
}

// Store 暴露内核写入口，供 service 在已开启的事务内调用。
func (m *Model) Store() *l10n.Store { return m.store }

// ApprovedRows 读取实体已审生效译文（草稿永不返回）。
func (m *Model) ApprovedRows(ctx context.Context, projectID, entityType string, entityIDs []string) ([]l10n.Row, error) {
	if len(entityIDs) == 0 {
		return nil, nil
	}
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]l10n.Row, error) {
		return m.store.ListTx(ctx, tx, projectID, l10n.Query{
			EntityType:   entityType,
			EntityIDs:    entityIDs,
			ApprovedOnly: true,
		})
	})
}

// Rows 在调用方事务内按条件读取，供编辑面与巡检使用。
func (m *Model) Rows(ctx context.Context, tx *gorm.DB, projectID string, q l10n.Query) ([]l10n.Row, error) {
	return m.store.ListTx(ctx, tx, projectID, q)
}

// PurgeEntityTx 删除实体全部槽位行；实体删除/还原入口统一走这里。
func (m *Model) PurgeEntityTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) (int64, error) {
	res := tx.WithContext(ctx).Where(
		"project_id = ? AND entity_type = ? AND entity_id = ?", projectID, entityType, entityID,
	).Delete(&l10n.Row{})
	return res.RowsAffected, res.Error
}

// PurgePrefixTx 删除某槽位前缀下的行（Repeater 删项级联）。
func (m *Model) PurgePrefixTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID, prefix string) (int64, error) {
	res := tx.WithContext(ctx).Where(
		"project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path LIKE ?",
		projectID, entityType, entityID, escapeLike(prefix)+"%",
	).Delete(&l10n.Row{})
	return res.RowsAffected, res.Error
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
