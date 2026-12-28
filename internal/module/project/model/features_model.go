package projectmodel

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FeatureProject struct {
	ID              string
	Name            string
	FeatureMask     uint64
	FeatureRevision int64
}

type FeatureSite struct {
	IsDefault     bool
	ID            string
	Name          string
	Status        string
	ConfigVersion int64
	FeatureMask   uint64
}

func (m *Model) FeatureProjects(ctx context.Context, configuredOnly bool) ([]FeatureProject, error) {
	var rows []FeatureProject
	db := m.DB(ctx).Select("id,name,feature_mask,feature_revision")
	if configuredOnly {
		db = db.Where("feature_mask <> 0")
	}
	err := db.Order("create_time,id").Find(&rows).Error
	return rows, err
}

func (m *Model) FeatureSites(ctx context.Context, project string) ([]FeatureSite, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) ([]FeatureSite, error) {
		return m.FeatureSitesTx(tx, project, false)
	})
}

func (m *Model) FeatureSitesTx(tx *gorm.DB, project string, lock bool) ([]FeatureSite, error) {
	var rows []FeatureSite
	db := tx.Model(&SiteEntity{}).Select("id,name,status,is_default,config_version,feature_mask").Where("project_id=?", project)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.Order("is_default DESC,create_time,id").Find(&rows).Error
	return rows, err
}

func (m *Model) LockFeaturesTx(tx *gorm.DB, project string) (FeatureProject, error) {
	var row FeatureProject
	err := tx.Model(&ProjectEntity{}).Select("id,name,feature_mask,feature_revision").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", project).Take(&row).Error
	return row, err
}

func (m *Model) UpdateFeaturesTx(tx *gorm.DB, project string, mask uint64, now time.Time) error {
	return tx.Model(&ProjectEntity{}).Where("id=?", project).Updates(map[string]any{"feature_mask": mask, "feature_revision": gorm.Expr("feature_revision + 1"), "update_time": now}).Error
}

// UpdateSiteFeaturesTx 一次更新受影响站点的构建输入版本，仅改选中站点的选择。
func (m *Model) UpdateSiteFeaturesTx(tx *gorm.DB, project, site string, mask uint64, affected []string, now time.Time) error {
	if len(affected) == 0 {
		return nil
	}
	return tx.Model(&SiteEntity{}).Where("project_id=? AND id IN ?", project, affected).Updates(map[string]any{
		"feature_mask":   gorm.Expr("CASE WHEN id=? THEN ?::bigint ELSE feature_mask END", site, int64(mask)),
		"config_version": gorm.Expr("config_version + 1"), "update_time": now,
	}).Error
}
