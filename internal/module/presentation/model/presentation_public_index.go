package presentationmodel

import (
	"context"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strings"
)

type DetailPublicationRow struct {
	SiteID, Lang, InstanceID, ActivePath, ArtifactHash string
	Stale, PathPending                                 bool
	ArtifactID, StoredHash                             *string
}

// DetailPublications 以站点和语言成对查询，避免按主版本指针推断其他语种。
func (m *Model) DetailPublications(ctx context.Context, projectID, entityType, entityID string, targets []presentationcontract.PublicationTarget) ([]DetailPublicationRow, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	pairs := make([][]any, len(targets))
	for i, t := range targets {
		pairs[i] = []any{t.SiteID, t.Lang}
	}
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]DetailPublicationRow, error) {
		var rows []DetailPublicationRow
		err := tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.site_id, i.id AS instance_id, i.stale, pp.lang, pp.active_path, pp.path_pending, pp.artifact_id, pp.artifact_hash, a.artifact_hash AS stored_hash").
			Joins("JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id").
			Joins("LEFT JOIN "+tableNamePresentationArtifacts+" AS a ON a.id = pp.artifact_id AND a.presentation_instance_id = i.id AND a.lang = pp.lang AND a.payload_state = 'available'").
			Where("i.project_id = ? AND i.entity_type = ? AND i.entity_id = ? AND i.instance_role = ? AND i.deleted_at IS NULL", projectID, entityType, entityID, InstanceRoleDetail).
			Where("(i.site_id, pp.lang) IN ?", pairs).
			Find(&rows).Error
		return rows, err
	})
}

func (m *Model) ListPublicEntityPaths(ctx context.Context, projectID, siteID, entityType, lang string) (map[string]string, error) {
	out := map[string]string{}
	if projectID == "" || entityType == "" || lang == "" {
		return out, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var rows []struct {
			EntityID   string
			ActivePath string
		}
		q := tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.entity_id, pp.active_path").
			Joins("JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id").
			Where("i.project_id = ? AND i.entity_type = ? AND i.instance_role = ? AND i.deleted_at IS NULL AND pp.lang = ? AND pp.artifact_id IS NOT NULL AND NOT pp.path_pending AND pp.active_path <> ''", projectID, entityType, InstanceRoleDetail, lang).
			Order("i.site_id ASC, i.entity_id ASC, i.update_time DESC, i.id DESC")
		if siteID != "" {
			q = q.Where("i.site_id = ?", siteID)
		}
		if err := q.Find(&rows).Error; err != nil {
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

type NavigationPathRow struct{ EntityID, ActivePath, ArtifactHash string }

// NavigationPaths 单次查询当前站点实例主版本对应的发布记录，避免取全工程实例及逐项读发布表。
func (m *Model) NavigationPaths(ctx context.Context, projectID, siteID, entityType string) ([]NavigationPathRow, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]NavigationPathRow, error) {
		var rows []NavigationPathRow
		err := tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.entity_id, pp.active_path, pp.artifact_hash").
			Joins("JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id AND pp.artifact_id = i.active_artifact_id").
			Where("i.project_id = ? AND i.site_id = ? AND i.entity_type = ? AND i.deleted_at IS NULL AND NOT pp.path_pending", projectID, siteID, entityType).
			Order("i.update_time DESC, i.id DESC").Find(&rows).Error
		return rows, err
	})
}
