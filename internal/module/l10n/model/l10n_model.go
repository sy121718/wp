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

// PurgeEntityRowsTx 删除实体全部槽位行并返回被删行的 (lang, slot_path, approved_source_text) 供缓存失效。
func (m *Model) PurgeEntityRowsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string) ([]l10n.Row, error) {
	var rows []l10n.Row
	if err := tx.WithContext(ctx).
		Select("lang, slot_path, approved_source_text").
		Where("project_id = ? AND entity_type = ? AND entity_id = ?", projectID, entityType, entityID).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if err := tx.WithContext(ctx).Where(
		"project_id = ? AND entity_type = ? AND entity_id = ?", projectID, entityType, entityID,
	).Delete(&l10n.Row{}).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// PurgePrefixTx 删除某槽位前缀下的行（Repeater 删项级联）。
func (m *Model) PurgePrefixTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID, prefix string) (int64, error) {
	res := tx.WithContext(ctx).Where(
		"project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path LIKE ? ESCAPE '\\'",
		projectID, entityType, entityID, escapeLike(prefix)+"%",
	).Delete(&l10n.Row{})
	return res.RowsAffected, res.Error
}

// PurgePrefixRowsTx 删除某槽位前缀下的行并返回被删行的 (lang, slot_path, approved_source_text) 供缓存失效。
func (m *Model) PurgePrefixRowsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID, prefix string) ([]l10n.Row, error) {
	var rows []l10n.Row
	pattern := escapeLike(prefix) + "%"
	if err := tx.WithContext(ctx).
		Select("lang, slot_path, approved_source_text").
		Where("project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path LIKE ? ESCAPE '\\'",
			projectID, entityType, entityID, pattern).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if err := tx.WithContext(ctx).Where(
		"project_id = ? AND entity_type = ? AND entity_id = ? AND slot_path LIKE ? ESCAPE '\\'",
		projectID, entityType, entityID, pattern,
	).Delete(&l10n.Row{}).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
