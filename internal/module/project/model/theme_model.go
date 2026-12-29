package projectmodel

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const tableNameThemes = "themes"

type ThemeEntity struct {
	ID        string          `gorm:"column:id;primaryKey"`
	ProjectID string          `gorm:"column:project_id;not null"`
	Name      string          `gorm:"column:name;not null"`
	Settings  json.RawMessage `gorm:"column:settings;type:jsonb;not null"`
	CreatedAt time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt time.Time       `gorm:"column:update_time;not null"`
}

func (ThemeEntity) TableName() string { return tableNameThemes }

func (m *Model) CreateThemeTx(ctx context.Context, tx *gorm.DB, e *ThemeEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListThemes(ctx context.Context, projectID string) (list []ThemeEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ThemeEntity{}).Where("project_id = ?", projectID).
			Order("create_time ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) ListThemesByBlockID(ctx context.Context, projectID, blockID string) (list []ThemeEntity, err error) {
	apply := func(q *gorm.DB) *gorm.DB {

		return q.Where("settings->>'headerBlockId' = ? OR settings->>'footerBlockId' = ?"+
			" OR EXISTS (SELECT 1 FROM jsonb_each_text(COALESCE(settings->'slots', '{}'::jsonb)) AS e(k, v) WHERE e.v = ?)",
			blockID, blockID, blockID).Order("create_time ASC")
	}
	if strings.TrimSpace(projectID) == "" {
		err = apply(m.ThemeDB(ctx)).Find(&list).Error
		return list, err
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return apply(tx.Model(&ThemeEntity{}).Where("project_id = ?", projectID)).Find(&list).Error
	})
	return list, err
}

func (m *Model) GetTheme(ctx context.Context, projectID, id string) (e *ThemeEntity, err error) {
	e = &ThemeEntity{}
	if strings.TrimSpace(projectID) == "" {
		if err = m.ThemeDB(ctx).Where("id = ?", id).First(e).Error; err != nil {
			return nil, err
		}
		return e, nil
	}
	if err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ThemeEntity{}).
			Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	}); err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) UpdateTheme(ctx context.Context, projectID, id, name string, settings json.RawMessage, updatedAt time.Time) (err error) {
	if strings.TrimSpace(projectID) == "" {
		return m.ThemeDB(ctx).Where("id = ?", id).Updates(map[string]any{
			"name": name, "settings": settings, "update_time": updatedAt,
		}).Error
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ThemeEntity{}).Where("id = ? AND project_id = ?", id, projectID).Updates(map[string]any{
			"name": name, "settings": settings, "update_time": updatedAt,
		}).Error
	})
}

func (m *Model) DeleteTheme(ctx context.Context, projectID, id string) (rows int64, err error) {
	if strings.TrimSpace(projectID) == "" {
		res := m.ThemeDB(ctx).Where("id = ?", id).Delete(&ThemeEntity{})
		return res.RowsAffected, res.Error
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&ThemeEntity{}).
			Where("id = ? AND project_id = ?", id, projectID).Delete(&ThemeEntity{})
		rows = res.RowsAffected
		return res.Error
	})
	return rows, err
}

func (m *Model) ExistsByName(ctx context.Context, projectID, name string, excludeID ...string) (bool, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (bool, error) {
		return m.ThemeNameExistsTx(ctx, tx, projectID, name, excludeID...)
	})
}

func (m *Model) ThemeNameExistsTx(ctx context.Context, tx *gorm.DB, projectID, name string, excludeID ...string) (bool, error) {
	var count int64
	q := tx.WithContext(ctx).Model(&ThemeEntity{}).Where("project_id = ? AND LOWER(name) = LOWER(?)", projectID, name)
	if len(excludeID) > 0 && strings.TrimSpace(excludeID[0]) != "" {
		q = q.Where("id <> ?", excludeID[0])
	}
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (m *Model) CountThemes(ctx context.Context, projectID string) (count int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ThemeEntity{}).Where("project_id = ?", projectID).Count(&count).Error
	})
	return count, err
}

// LocateThemeProjectID 按主题 id 反查所属工程（只读 project_id 投影，避免逐工程取整行设置）。
func (m *Model) LocateThemeProjectID(ctx context.Context, id string, projectIDs []string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", gorm.ErrRecordNotFound
	}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if strings.TrimSpace(projectID) == "" {
			continue
		}
		var found string
		err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
			return tx.Model(&ThemeEntity{}).Select("project_id").
				Where("id = ? AND project_id = ?", id, projectID).Take(&found).Error
		})
		if err == nil && found != "" {
			return found, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	return "", gorm.ErrRecordNotFound
}

// ListThemesByBlockIDInProjects 在候选工程范围内找出引用该块的主题（模型层完成逐工程作用域查询）。
func (m *Model) ListThemesByBlockIDInProjects(ctx context.Context, blockID string, projectIDs []string) (list []ThemeEntity, err error) {
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.TrimSpace(projectID) == "" {
			continue
		}
		var hit []ThemeEntity
		if lerr := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
			return applyThemesByBlockID(tx.Model(&ThemeEntity{}).Where("project_id = ?", projectID), blockID).
				Find(&hit).Error
		}); lerr != nil {
			return nil, lerr
		}
		list = append(list, hit...)
	}
	return list, nil
}

func applyThemesByBlockID(q *gorm.DB, blockID string) *gorm.DB {
	return q.Where("settings->>'headerBlockId' = ? OR settings->>'footerBlockId' = ?"+
		" OR EXISTS (SELECT 1 FROM jsonb_each_text(COALESCE(settings->'slots', '{}'::jsonb)) AS e(k, v) WHERE e.v = ?)",
		blockID, blockID, blockID).Order("create_time ASC")
}
