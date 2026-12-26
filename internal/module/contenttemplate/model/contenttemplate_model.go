package contenttemplatemodel

import (
	"cmp"
	"context"
	"errors"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"slices"
	"strings"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const (
	tableNameContentTemplates        = "content_templates"
	tableNameContentTemplateVersions = "content_template_versions"
)

const (
	TemplateRoleDetail = contenttemplatecontract.TemplateRoleDetail

	TemplateRoleArchive = contenttemplatecontract.TemplateRoleArchive

	TemplateRoleCart = contenttemplatecontract.TemplateRoleCart

	TemplateRoleCheckout = contenttemplatecontract.TemplateRoleCheckout

	TemplateRoleOrders = contenttemplatecontract.TemplateRoleOrders

	TemplateRoleNotFound = contenttemplatecontract.TemplateRoleNotFound

	TemplateRoleSearch = contenttemplatecontract.TemplateRoleSearch

	TemplateRoleAccount = contenttemplatecontract.TemplateRoleAccount
)

func IsValidTemplateRole(role string) bool {
	switch role {
	case TemplateRoleDetail, TemplateRoleArchive,
		TemplateRoleCart, TemplateRoleCheckout, TemplateRoleOrders,
		TemplateRoleNotFound, TemplateRoleSearch, TemplateRoleAccount:
		return true
	default:
		return false
	}
}

const (
	EntityTypeHeader = contenttemplatecontract.EntityTypeHeader

	EntityTypeFooter = contenttemplatecontract.EntityTypeFooter

	EntityTypeAnnouncement = contenttemplatecontract.EntityTypeAnnouncement

	EntityTypePopup = contenttemplatecontract.EntityTypePopup

	EntityTypeCommerce = contenttemplatecontract.EntityTypeCommerce

	EntityTypeSystem = contenttemplatecontract.EntityTypeSystem
)

func IsStructureTemplateType(entityType string) bool {
	return contenttemplatecontract.IsStructureTemplateType(entityType)
}

func (m *Model) SetDefaultTx(tx *gorm.DB, projectID, entityType, templateRole, templateID string, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	if strings.TrimSpace(templateRole) == "" {
		templateRole = TemplateRoleDetail
	}
	if err := tx.Model(&TemplateEntity{}).
		Where("project_id = ? AND entity_type = ? AND template_role = ? AND is_default = true AND id <> ?", projectID, entityType, templateRole, templateID).
		Updates(map[string]any{"is_default": false, "update_time": at}).Error; err != nil {
		return err
	}
	result := tx.Model(&TemplateEntity{}).
		Where("id = ? AND project_id = ? AND entity_type = ? AND template_role = ?", templateID, projectID, entityType, templateRole).
		Updates(map[string]any{"is_default": true, "update_time": at})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

type TemplateEntity struct {
	ID         string `gorm:"column:id;primaryKey"`
	ProjectID  string `gorm:"column:project_id;not null"`
	Name       string `gorm:"column:name;not null"`
	EntityType string `gorm:"column:entity_type;not null"`

	TemplateRole  string          `gorm:"column:template_role;not null;default:detail"`
	DraftDocument json.RawMessage `gorm:"column:draft_document;type:jsonb;not null"`
	DraftVersion  int64           `gorm:"column:draft_version;not null"`

	CurrentVersionID *string `gorm:"column:current_version_id"`

	IsDefault  bool            `gorm:"column:is_default;not null"`
	Conditions json.RawMessage `gorm:"column:conditions;type:jsonb;not null"`
	Priority   int             `gorm:"column:priority;not null"`
	CreatedAt  time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt  time.Time       `gorm:"column:update_time;not null"`
}

func (TemplateEntity) TableName() string { return tableNameContentTemplates }

type VersionEntity struct {
	ID         string          `gorm:"column:id;primaryKey"`
	TemplateID string          `gorm:"column:template_id;not null"`
	Version    int64           `gorm:"column:version;not null"`
	Document   json.RawMessage `gorm:"column:document;type:jsonb;not null"`

	SourceHash string    `gorm:"column:source_hash;not null"`
	CreatedBy  string    `gorm:"column:created_by;not null"`
	CreatedAt  time.Time `gorm:"column:create_time;not null"`
}

func (VersionEntity) TableName() string { return tableNameContentTemplateVersions }

type Model struct {
	db *gorm.DB
}

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

type StructureRefRow struct {
	ID            string          `gorm:"column:id"`
	Name          string          `gorm:"column:name"`
	DraftDocument json.RawMessage `gorm:"column:draft_document"`
}

func (m *Model) ProjectTransaction(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&TemplateEntity{})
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

func (m *Model) Create(ctx context.Context, e *TemplateEntity) error {
	ensureTemplateDefaults(e)
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&TemplateEntity{}).Create(e).Error
	})
}

// ensureTemplateDefaults 让落库值满足列约束：conditions 是 jsonb not null default '{}'，
// 而 Go 侧零值是 nil，GORM 会把它写成 NULL 覆盖掉 DEFAULT（23502）。
func ensureTemplateDefaults(e *TemplateEntity) {
	if e == nil {
		return
	}
	if len(e.Conditions) == 0 {
		e.Conditions = json.RawMessage("{}")
	}
}

func (m *Model) Get(ctx context.Context, projectID, id string) (e *TemplateEntity, err error) {
	var row TemplateEntity
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&TemplateEntity{}).
			Where("id = ? AND project_id = ?", id, projectID).First(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) List(ctx context.Context, projectID, entityType string, ids []string) (list []*TemplateEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&TemplateEntity{}).Where("project_id = ?", projectID).
			Order("is_default DESC, update_time DESC, id DESC")
		if entityType != "" {
			q = q.Where("entity_type = ?", entityType)
		}
		if ids != nil {
			if len(ids) == 0 {
				return nil
			}
			q = q.Where("id IN ?", ids)
		}
		return q.Find(&list).Error
	})
	return list, err
}

func (m *Model) ListByRole(ctx context.Context, projectID, entityType, role string) (list []*TemplateEntity, err error) {
	if role == "" {
		role = TemplateRoleDetail
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&TemplateEntity{}).Where("project_id = ? AND template_role = ?", projectID, role).
			Order("is_default DESC, priority DESC, update_time DESC, id DESC")
		if entityType != "" {
			q = q.Where("entity_type = ?", entityType)
		}
		return q.Find(&list).Error
	})
	return list, err
}

func (m *Model) UpdateConditions(ctx context.Context, projectID, id string, conditions json.RawMessage, priority int, at time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&TemplateEntity{}).
			Where("id = ? AND project_id = ?", id, projectID).
			Updates(map[string]any{
				"conditions":  conditions,
				"priority":    priority,
				"update_time": at,
			}).Error
	})
}

func (m *Model) Save(ctx context.Context, projectID string, e *TemplateEntity) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&TemplateEntity{}).Where("id = ? AND project_id = ?", e.ID, projectID).Updates(map[string]any{
			"draft_document":     e.DraftDocument,
			"draft_version":      e.DraftVersion,
			"current_version_id": e.CurrentVersionID,
			"update_time":        e.UpdatedAt,
		}).Error
	})
}

func (m *Model) CreateVersion(ctx context.Context, v *VersionEntity) error {
	return m.DBVersion(ctx).Create(v).Error
}

func (m *Model) CreateWithVersion(ctx context.Context, e *TemplateEntity, v *VersionEntity) error {
	ensureTemplateDefaults(e)
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		if err := tx.Create(e).Error; err != nil {
			return err
		}
		if err := tx.Create(v).Error; err != nil {
			return err
		}
		return tx.Model(&TemplateEntity{}).Where("id = ?", e.ID).
			Updates(map[string]any{
				"current_version_id": v.ID,
				"update_time":        e.UpdatedAt,
			}).Error
	})
}

func (m *Model) SaveWithVersion(ctx context.Context, projectID string, expectedVersion int64, v *VersionEntity, e *TemplateEntity) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.SaveWithVersionTx(ctx, tx, projectID, expectedVersion, v, e)
	})
}

type DetailVersion struct {
	ID       string
	Name     string
	Version  int64
	Document json.RawMessage
}

// ListDetailVersions 按模板列表顺序，每个详情模板只读取一个最新版本，无版本的模板不参与选择。
func (m *Model) ListDetailVersions(ctx context.Context, projectID, entityType string) (rows []DetailVersion, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		latest := tx.Model(&VersionEntity{}).Select("version, document").Where("template_id = t.id").Order("version DESC").Limit(1)
		return tx.Table(tableNameContentTemplates+" AS t").
			Select("t.id, t.name, latest.version, latest.document").
			Joins("JOIN LATERAL (?) AS latest ON TRUE", latest).
			Where("t.project_id = ? AND t.entity_type = ? AND t.template_role = ?", projectID, entityType, TemplateRoleDetail).
			Order("t.is_default DESC, t.update_time DESC, t.id DESC").Scan(&rows).Error
	})
	return rows, err
}

func (m *Model) LatestVersion(ctx context.Context, templateID string) (v *VersionEntity, err error) {
	var row VersionEntity
	if err = m.db.WithContext(ctx).
		Where("template_id = ?", templateID).
		Order("version DESC").
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) GetVersion(ctx context.Context, templateID string, version int64) (v *VersionEntity, err error) {
	var row VersionEntity
	if err = m.db.WithContext(ctx).
		Where("template_id = ? AND version = ?", templateID, version).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

var ErrProjectRequired = errors.New("contenttemplate: 需要显式工程作用域")

type BlockDocRefRow struct {
	ID          string `gorm:"column:id"`
	Name        string `gorm:"column:name"`
	Version     int64  `gorm:"column:version"`
	FromVersion bool   `gorm:"column:from_version"`
}

func (m *Model) ListBlockDocumentRefs(ctx context.Context, projectID, blockID string) (rows []BlockDocRefRow, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {

		var draft []BlockDocRefRow
		if err = tx.Table("content_templates AS t").
			Select("t.id::text AS id, t.name, 0::bigint AS version, false AS from_version").
			Where("t.project_id = ?", projectID).
			Where("jsonb_path_query_array(t.draft_document, '$.**.blockId') @> jsonb_build_array(?::text)", blockID).
			Scan(&draft).Error; err != nil {
			return err
		}
		var hist []BlockDocRefRow
		if err = tx.Table("content_template_versions AS v").
			Select("t.id::text AS id, t.name, v.version AS version, true AS from_version").
			Joins("JOIN content_templates AS t ON t.id = v.template_id").
			Where("t.project_id = ?", projectID).
			Where("jsonb_path_query_array(v.document, '$.**.blockId') @> jsonb_build_array(?::text)", blockID).
			Scan(&hist).Error; err != nil {
			return err
		}
		rows = append(draft, hist...)

		slices.SortStableFunc(rows, func(a, b BlockDocRefRow) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Version, b.Version))
		})
		return nil
	})
	return rows, err
}
