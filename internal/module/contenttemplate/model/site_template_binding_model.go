package contenttemplatemodel

import (
	"context"
	"errors"
	"go_wp/pkg/rls"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSiteTemplateBindings = "site_template_bindings"

// SiteTemplateBindingEntity 记录某站点在指定实体类型与角色下的默认内容模板。
type SiteTemplateBindingEntity struct {
	ProjectID    string    `gorm:"column:project_id;not null"`
	SiteID       string    `gorm:"column:site_id;primaryKey"`
	EntityType   string    `gorm:"column:entity_type;primaryKey"`
	TemplateRole string    `gorm:"column:template_role;primaryKey"`
	TemplateID   string    `gorm:"column:template_id;not null"`
	CreatedAt    time.Time `gorm:"column:create_time;not null"`
	UpdatedAt    time.Time `gorm:"column:update_time;not null"`
}

func (SiteTemplateBindingEntity) TableName() string { return tableNameSiteTemplateBindings }

type SiteTemplateBindingModel struct {
	db *gorm.DB
}

func NewSiteTemplateBindingModel(db *gorm.DB) *SiteTemplateBindingModel {
	return &SiteTemplateBindingModel{db: db}
}

func (m *SiteTemplateBindingModel) UpsertTx(ctx context.Context, tx *gorm.DB, e *SiteTemplateBindingEntity) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site_id"}, {Name: "entity_type"}, {Name: "template_role"}},
		DoUpdates: clause.AssignmentColumns([]string{"template_id", "update_time"}),
	}).Create(e).Error
}

func (m *SiteTemplateBindingModel) Get(ctx context.Context, projectID, siteID, entityType, role string) (*SiteTemplateBindingEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (*SiteTemplateBindingEntity, error) {
		var e SiteTemplateBindingEntity
		err := tx.WithContext(tx.Statement.Context).
			Where("project_id = ? AND site_id = ? AND entity_type = ? AND template_role = ?", projectID, siteID, entityType, role).
			First(&e).Error
		if err != nil {
			return nil, err
		}
		return &e, nil
	})
}

func (m *SiteTemplateBindingModel) ListBySite(ctx context.Context, projectID, siteID string) ([]SiteTemplateBindingEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]SiteTemplateBindingEntity, error) {
		var list []SiteTemplateBindingEntity
		err := tx.WithContext(tx.Statement.Context).
			Where("project_id = ? AND site_id = ?", projectID, siteID).
			Order("entity_type ASC, template_role ASC").
			Find(&list).Error
		return list, err
	})
}

func (m *SiteTemplateBindingModel) DeleteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, role string) error {
	return tx.WithContext(ctx).
		Where("project_id = ? AND site_id = ? AND entity_type = ? AND template_role = ?", projectID, siteID, entityType, role).
		Delete(&SiteTemplateBindingEntity{}).Error
}

// ResolveTemplateID 按「实例显式指定 → 本站默认模板 → 工程默认模板」顺序解析。
// 三者全部缺失时返回空字符串与 nil，由上层阻止构建并指出缺少的角色（不回退到其他站点）。
// FindTemplateMetaTx 在当前事务内按工程校验内容模板归属并返回实体类型与角色元数据。
func (m *SiteTemplateBindingModel) FindTemplateMetaTx(ctx context.Context, tx *gorm.DB, projectID, templateID string) (*TemplateEntity, error) {
	var tpl TemplateEntity
	if err := tx.WithContext(ctx).
		Select("id", "project_id", "entity_type", "template_role").
		Where("id = ? AND project_id = ?", templateID, projectID).
		First(&tpl).Error; err != nil {
		return nil, err
	}
	return &tpl, nil
}

func (m *SiteTemplateBindingModel) ResolveTemplateID(
	ctx context.Context,
	projectID, siteID, entityType, role string,
	explicitTemplateID string,
	projectDefaultID string,
) (string, error) {
	if explicitTemplateID != "" {
		return explicitTemplateID, nil
	}
	if siteID != "" {
		b, err := m.Get(ctx, projectID, siteID, entityType, role)
		if err == nil && b != nil && b.TemplateID != "" {
			return b.TemplateID, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	return projectDefaultID, nil
}
