package projectmodel

import (
	"context"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// TransactionScoped 在绑定工程 RLS 作用域的单个事务内执行写操作。
func (m *Model) TransactionScoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

func (m *Model) Create(ctx context.Context, e *ProjectEntity) (err error) {
	return m.DB(ctx).Create(e).Error
}

// CreateTx 在调用方事务内创建站点工程记录。
func (m *Model) CreateTx(ctx context.Context, tx *gorm.DB, e *ProjectEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

// ListProjectOptions 仅查询授权范围选择所需的工程标识与名称。
func (m *Model) ListProjectOptions(ctx context.Context) ([]struct{ ID, Name string }, error) {
	var rows []struct{ ID, Name string }
	err := m.DB(ctx).Model(&ProjectEntity{}).Select("id,name").Order("create_time ASC").Find(&rows).Error
	return rows, err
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

// GetByIDForUpdateTx 在调用方事务内加行锁读取工程记录，防止并发覆盖 settings。
func (m *Model) GetByIDForUpdateTx(ctx context.Context, tx *gorm.DB, id string) (e *ProjectEntity, err error) {
	e = &ProjectEntity{}
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) UpdateTx(ctx context.Context, tx *gorm.DB, id, name string, settings json.RawMessage, updatedAt time.Time) (err error) {
	return tx.WithContext(ctx).Model(&ProjectEntity{}).Where("id = ?", id).Updates(map[string]any{
		"name": name, "settings": settings, "update_time": updatedAt,
	}).Error
}

// UpdateSettingsTx 在调用方事务内只更新工程 settings 与 update_time。
func (m *Model) UpdateSettingsTx(ctx context.Context, tx *gorm.DB, id string, settings json.RawMessage, updatedAt time.Time) error {
	return tx.WithContext(ctx).Model(&ProjectEntity{}).Where("id = ?", id).Updates(map[string]any{
		"settings": settings, "update_time": updatedAt,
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

// ShippingSettings 绕过页面缓存读取交易依据；成交事务内锁住配置直到提交。
func (m *Model) ShippingSettings(ctx context.Context, id string) (json.RawMessage, error) {
	var row ProjectEntity
	query := database.DB(ctx, m.db).Select("id,settings").Where("id=?", id)
	if database.InTx(ctx) {
		query = query.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if err := query.First(&row).Error; err != nil {
		return nil, err
	}
	return row.Settings, nil
}
