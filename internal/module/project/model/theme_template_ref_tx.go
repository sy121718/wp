package projectmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// LockThemeTx 在工程作用域内锁定主题行并核对存在。
func (m *Model) LockThemeTx(ctx context.Context, tx *gorm.DB, projectID, themeID string) (*ThemeEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var row ThemeEntity
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", themeID, projectID).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateThemeTx 在调用方事务内更新主题名称与设置。
func (m *Model) UpdateThemeTx(ctx context.Context, tx *gorm.DB, projectID, id, name string, settings json.RawMessage, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	res := tx.WithContext(ctx).Model(&ThemeEntity{}).Where("id = ? AND project_id = ?", id, projectID).
		Updates(map[string]any{"name": name, "settings": settings, "update_time": at})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ThemeTemplateRefRow 是工程主题 settings 绑定结构模板的查询行。
type ThemeTemplateRefRow struct {
	ID         string
	Name       string
	Slot       string
	TemplateID string
}

// ListThemeTemplateRefsTx 检查工程主题 settings 中绑定的结构模板（headerTemplateId / footerTemplateId / slotTemplates.*）（BUG-062）。
func (m *Model) ListThemeTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs []string) ([]ThemeTemplateRefRow, error) {
	if len(templateIDs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []ThemeTemplateRefRow
	if err := tx.WithContext(ctx).Raw(`
		SELECT t.id, t.name, ref.slot, ref.template_id
		FROM public.themes t
		CROSS JOIN LATERAL (
			SELECT 'headerTemplateId' AS slot, t.settings->>'headerTemplateId' AS template_id
			UNION ALL
			SELECT 'footerTemplateId' AS slot, t.settings->>'footerTemplateId' AS template_id
			UNION ALL
			SELECT kv.key AS slot, kv.value AS template_id
			FROM jsonb_each_text(
				CASE WHEN jsonb_typeof(t.settings->'slotTemplates') = 'object'
					THEN t.settings->'slotTemplates' ELSE '{}'::jsonb END
			) AS kv(key, value)
		) AS ref
		WHERE t.project_id = ?
		  AND ref.template_id IS NOT NULL
		  AND ref.template_id <> ''
		  AND ref.template_id IN ?
		ORDER BY t.id ASC, ref.slot ASC
	`, projectID, templateIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
