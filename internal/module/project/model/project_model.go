package projectmodel

import (
	"context"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"time"

	"gorm.io/gorm"
)

const tableNameProjects = "projects"

type ProjectEntity struct {
	ID        string          `gorm:"column:id;primaryKey"`
	Name      string          `gorm:"column:name;not null"`
	Settings  json.RawMessage `gorm:"column:settings;type:jsonb;not null"`
	CreatedAt time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt time.Time       `gorm:"column:update_time;not null"`

	AnalyticsRetentionDays int `gorm:"column:analytics_retention_days;->"`
}

func (ProjectEntity) TableName() string { return tableNameProjects }

type Model struct {
	db *gorm.DB
}

func NewProjectModel(db *gorm.DB) *Model {
	return &Model{db: db}
}

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&ProjectEntity{})
}

func (m *Model) ThemeDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&ThemeEntity{})
}

// Transaction 提供一个工程作用域内的事务，供主题设置等写入口统一提交。
func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

func (m *Model) Create(ctx context.Context, e *ProjectEntity) (err error) {
	return m.DB(ctx).Create(e).Error
}

// CreateTx 在调用方事务内创建站点工程记录。
func (m *Model) CreateTx(ctx context.Context, tx *gorm.DB, e *ProjectEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListAll(ctx context.Context) (list []ProjectEntity, err error) {
	err = m.DB(ctx).Order("create_time ASC").Find(&list).Error
	return list, err
}

func (m *Model) GetByID(ctx context.Context, id string) (e *ProjectEntity, err error) {
	e = &ProjectEntity{}
	if err = database.DB(ctx, m.db).Where("id = ?", id).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) Update(ctx context.Context, id, name string, settings json.RawMessage, updatedAt time.Time) (err error) {
	return m.DB(ctx).Where("id = ?", id).Updates(map[string]any{
		"name": name, "settings": settings, "update_time": updatedAt,
	}).Error
}

// GetModuleSettings 读取 projects.settings->'modules'->namespace；工程不存在返回 gorm.ErrRecordNotFound，命名空间未设返回 nil, nil。
func (m *Model) GetModuleSettings(ctx context.Context, projectID, namespace string) (json.RawMessage, error) {
	var row struct {
		Raw string `gorm:"column:raw"`
	}
	res := database.DB(ctx, m.db).
		Table(tableNameProjects).
		Select("COALESCE((settings->'modules'->?)::text, '') AS raw", namespace).
		Where("id = ?", projectID).
		Limit(1).
		Scan(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if row.Raw == "" || row.Raw == "null" {
		return nil, nil
	}
	return json.RawMessage(row.Raw), nil
}

// SaveModuleSettings 原子写入 projects.settings->'modules'->namespace（不覆盖其它键与兄弟命名空间）。
func (m *Model) SaveModuleSettings(ctx context.Context, projectID, namespace string, raw json.RawMessage, updatedAt time.Time) error {
	expr := gorm.Expr(
		`jsonb_set(
			jsonb_set(
				CASE WHEN jsonb_typeof(settings) IS DISTINCT FROM 'object' THEN '{}'::jsonb ELSE settings END,
				'{modules}',
				CASE WHEN jsonb_typeof(settings->'modules') IS DISTINCT FROM 'object' THEN '{}'::jsonb ELSE settings->'modules' END,
				true
			),
			ARRAY['modules', ?],
			CAST(? AS jsonb),
			true
		)`,
		namespace, string(raw),
	)
	res := database.DB(ctx, m.db).Model(&ProjectEntity{}).
		Where("id = ?", projectID).
		Updates(map[string]any{"settings": expr, "update_time": updatedAt})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) ListRetentionPolicies(ctx context.Context) (list []ProjectEntity, err error) {
	err = m.DB(ctx).
		Where("analytics_retention_days > 0").
		Order("create_time ASC, id ASC").
		Find(&list).Error
	return list, err
}
