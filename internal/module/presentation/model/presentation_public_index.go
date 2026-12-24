package presentationmodel

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strings"
)

func (m *Model) ListPublicEntityPaths(ctx context.Context, projectID, entityType, lang string) (map[string]string, error) {
	out := map[string]string{}
	if projectID == "" || entityType == "" || lang == "" {
		return out, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var rows []struct {
			EntityID   string
			ActivePath string
		}
		if err := tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.entity_id, pp.active_path").
			Joins("JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id").
			Where("i.project_id = ? AND i.entity_type = ? AND i.instance_role = ? AND i.deleted_at IS NULL AND pp.lang = ? AND pp.artifact_id IS NOT NULL AND NOT pp.path_pending AND pp.active_path <> ''", projectID, entityType, InstanceRoleDetail, lang).
			Order("i.site_id ASC, i.entity_id ASC, i.update_time DESC, i.id DESC").
			Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if row.EntityID != "" && strings.TrimSpace(row.ActivePath) != "" {
				if _, exists := out[row.EntityID]; !exists {
					out[row.EntityID] = row.ActivePath
				}
			}
		}
		return nil
	})
	return out, err
}

// ArchiveStateRow 同一归档实例可对应多种语言的发布记录。
type ArchiveStateRow struct{ InstanceID, EntityID, RenderMode, URLPath, TemplateID, ActivePath, ArtifactHash string }

func (m *Model) ListArchiveStates(ctx context.Context, projectID, siteID, entityType string, entityIDs []string) ([]ArchiveStateRow, error) {
	var rows []ArchiveStateRow
	if len(entityIDs) == 0 {
		return rows, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.id AS instance_id, i.entity_id, i.render_mode, i.url_path, i.template_id, pp.active_path, pp.artifact_hash").
			Joins("LEFT JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id AND pp.artifact_id IS NOT NULL AND NOT pp.path_pending").
			Where("i.project_id = ? AND i.site_id = ? AND i.entity_type = ? AND i.instance_role = ? AND i.entity_id IN ? AND i.deleted_at IS NULL", projectID, siteID, entityType, InstanceRoleArchive, entityIDs).Order("i.entity_id, pp.lang").Find(&rows).Error
	})
	return rows, err
}
