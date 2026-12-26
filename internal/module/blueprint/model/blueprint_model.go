package blueprintmodel

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"strings"
	"time"

	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
)

const (
	tableNameBlueprints        = "blueprints"
	tableNameBlueprintVersions = "blueprint_versions"
)

func IsValidKind(kind string) bool { return enums.IsValidPageKind(kind) }

func PageKinds() []string { return enums.PageKinds() }

type BlueprintEntity struct {
	ID            string          `gorm:"column:id;primaryKey"`
	Name          string          `gorm:"column:name;not null"`
	Kind          string          `gorm:"column:kind;not null"`
	DraftDocument json.RawMessage `gorm:"column:draft_document;type:jsonb;not null"`
	DraftVersion  int64           `gorm:"column:draft_version;not null"`
	CreatedAt     time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt     time.Time       `gorm:"column:update_time;not null"`
	ProjectID     *string         `gorm:"column:project_id"`
	Visibility    string          `gorm:"column:visibility;not null;default:public"`
	Status        string          `gorm:"column:status;not null;default:active"`
}

func (BlueprintEntity) TableName() string { return tableNameBlueprints }

type VersionEntity struct {
	ID          string          `gorm:"column:id;primaryKey"`
	BlueprintID string          `gorm:"column:blueprint_id;not null"`
	Version     int64           `gorm:"column:version;not null"`
	Document    json.RawMessage `gorm:"column:document;type:jsonb;not null"`
	CreatedAt   time.Time       `gorm:"column:create_time;not null"`
	ProjectID   *string         `gorm:"column:project_id"`
	Visibility  string          `gorm:"column:visibility;not null;default:public"`
}

func (VersionEntity) TableName() string { return tableNameBlueprintVersions }

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&BlueprintEntity{})
}

func (m *Model) DBVersion(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&VersionEntity{})
}

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// TransactionScoped 在工程 RLS 作用域内执行事务；projectID 为空时仅运行普通事务（只可见公共蓝图）。
func (m *Model) TransactionScoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return m.Transaction(ctx, fn)
	}
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, pid); err != nil {
			return err
		}
		return fn(tx)
	})
}

// TransactionPublicScoped 在公共蓝图写作用域内执行事务，满足 blueprints_write_public RLS 策略。
func (m *Model) TransactionPublicScoped(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.blueprint_scope', 'public', true)").Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

// TransactionForScope 按蓝图可见性与归属工程选择事务 RLS 作用域：
// 私有蓝图绑定 app.project_id，公共蓝图显式绑定 app.blueprint_scope='public'。
func (m *Model) TransactionForScope(ctx context.Context, visibility string, projectID *string, fn func(tx *gorm.DB) error) error {
	if visibility == "private" && projectID != nil && strings.TrimSpace(*projectID) != "" {
		return m.TransactionScoped(ctx, *projectID, fn)
	}
	return m.TransactionPublicScoped(ctx, fn)
}

func (m *Model) Create(ctx context.Context, e *BlueprintEntity) error {
	return m.TransactionForScope(ctx, e.Visibility, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Create(e).Error
	})
}

func (m *Model) CreateWithVersion(ctx context.Context, e *BlueprintEntity, v *VersionEntity) error {
	vis := "public"
	var pid *string
	if e != nil {
		if e.Visibility != "" {
			vis = e.Visibility
		}
		pid = e.ProjectID
	}
	return m.TransactionForScope(ctx, vis, pid, func(tx *gorm.DB) error {
		if err := tx.Create(e).Error; err != nil {
			return err
		}
		return tx.Create(v).Error
	})
}

func (m *Model) Get(ctx context.Context, id string) (e *BlueprintEntity, err error) {
	var row BlueprintEntity
	if err = m.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) List(ctx context.Context, kind string) (list []*BlueprintEntity, err error) {
	q := m.db.WithContext(ctx).Where("visibility = 'public'").Order("update_time DESC, id DESC")
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	err = q.Find(&list).Error
	return list, err
}

func (m *Model) Save(ctx context.Context, e *BlueprintEntity) error {
	return m.TransactionForScope(ctx, e.Visibility, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&BlueprintEntity{}).Where("id = ?", e.ID).Updates(map[string]any{
			"draft_document": e.DraftDocument,
			"draft_version":  e.DraftVersion,
			"update_time":    e.UpdatedAt,
		}).Error
	})
}

func (m *Model) CreateVersion(ctx context.Context, v *VersionEntity) error {
	return m.TransactionForScope(ctx, v.Visibility, v.ProjectID, func(tx *gorm.DB) error {
		return tx.Create(v).Error
	})
}

var ErrDraftVersionConflict = errors.New("blueprint draft version conflict")

func (m *Model) SaveWithVersion(ctx context.Context, expectedVersion int64, e *BlueprintEntity, v *VersionEntity) error {
	return m.TransactionForScope(ctx, e.Visibility, e.ProjectID, func(tx *gorm.DB) error {
		res := tx.Model(&BlueprintEntity{}).Where("id = ? AND draft_version = ?", e.ID, expectedVersion).Updates(map[string]any{
			"draft_document": e.DraftDocument,
			"draft_version":  e.DraftVersion,
			"update_time":    e.UpdatedAt,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrDraftVersionConflict
		}
		return tx.Create(v).Error
	})
}

func (m *Model) LatestVersion(ctx context.Context, blueprintID string) (v *VersionEntity, err error) {
	var row VersionEntity
	if err = m.db.WithContext(ctx).
		Where("blueprint_id = ?", blueprintID).
		Order("version DESC").
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) GetVersion(ctx context.Context, blueprintID string, version int64) (v *VersionEntity, err error) {
	var row VersionEntity
	if err = m.db.WithContext(ctx).
		Where("blueprint_id = ? AND version = ?", blueprintID, version).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) Delete(ctx context.Context, id string) error {
	return m.DeleteScoped(ctx, id, "public", nil)
}

func (m *Model) DeleteScoped(ctx context.Context, id, visibility string, projectID *string) error {
	return m.TransactionForScope(ctx, visibility, projectID, func(tx *gorm.DB) error {
		return tx.Where("id = ?", id).Delete(&BlueprintEntity{}).Error
	})
}

// ListVisible 按工程作用域列出可见蓝图（公共蓝图 + 当前工程私有蓝图），禁止越工程读取。
func (m *Model) ListVisible(ctx context.Context, projectID, kind string) (list []*BlueprintEntity, err error) {
	pid := strings.TrimSpace(projectID)
	err = m.TransactionScoped(ctx, pid, func(tx *gorm.DB) error {
		q := tx.Where("status = 'active'").Order("update_time DESC, id DESC")
		if pid == "" {
			q = q.Where("visibility = 'public'")
		} else {
			q = q.Where("visibility = 'public' OR (visibility = 'private' AND project_id = ?)", pid)
		}
		if kind != "" {
			q = q.Where("kind = ?", kind)
		}
		return q.Find(&list).Error
	})
	return list, err
}

// GetVisibleVersion 按工程作用域读取指定蓝图版本，防止知道版本 ID 跨工程读取私有蓝图。
func (m *Model) GetVisibleVersion(ctx context.Context, projectID, versionID string) (*VersionEntity, error) {
	pid := strings.TrimSpace(projectID)
	var row VersionEntity
	err := m.TransactionScoped(ctx, pid, func(tx *gorm.DB) error {
		q := tx.Where("id = ?", versionID)
		if pid == "" {
			q = q.Where("visibility = 'public'")
		} else {
			q = q.Where("visibility = 'public' OR (visibility = 'private' AND project_id = ?)", pid)
		}
		return q.First(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// LatestVisibleVersion 按工程作用域读取指定蓝图的最新版本，同时设置 RLS 会话与显式过滤条件。
func (m *Model) LatestVisibleVersion(ctx context.Context, projectID, blueprintID string) (*VersionEntity, error) {
	pid := strings.TrimSpace(projectID)
	var row VersionEntity
	err := m.TransactionScoped(ctx, pid, func(tx *gorm.DB) error {
		q := tx.Where("blueprint_id = ?", blueprintID)
		if pid == "" {
			q = q.Where("visibility = 'public'")
		} else {
			q = q.Where("visibility = 'public' OR (visibility = 'private' AND project_id = ?)", pid)
		}
		return q.Order("version DESC").First(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}
