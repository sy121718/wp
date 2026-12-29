package presentationmodel

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const maxLocatorEntityIDs = 50

func (m *Model) ListActiveURLPaths(ctx context.Context, projectID, entityType, lang string, entityIDs []string) (out map[string]string, err error) {
	out = map[string]string{}
	projectID = strings.TrimSpace(projectID)
	entityType = strings.TrimSpace(entityType)
	lang = strings.TrimSpace(lang)
	if projectID == "" || entityType == "" || lang == "" || len(entityIDs) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(entityIDs))
	seen := make(map[string]bool, len(entityIDs))
	for _, id := range entityIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for start := 0; start < len(ids); start += maxLocatorEntityIDs {
			end := start + maxLocatorEntityIDs
			if end > len(ids) {
				end = len(ids)
			}

			var rows []struct {
				EntityID   string `gorm:"column:entity_id"`
				ActivePath string `gorm:"column:active_path"`
			}
			if qerr := tx.Table(tableNamePresentationInstances+" AS i").
				Select(`i.entity_id,
			COALESCE(pp.active_path, i.url_path) AS active_path`).
				Joins(`LEFT JOIN `+tableNamePresentationPublications+` AS pp
			ON pp.presentation_id = i.id AND pp.lang = ?`, lang).
				Where("i.project_id = ? AND i.entity_type = ? AND i.instance_role = ? AND i.deleted_at IS NULL AND pp.path_pending IS NOT TRUE AND i.active_artifact_id IS NOT NULL AND i.entity_id IN ?",
					projectID, entityType, InstanceRoleDetail, ids[start:end]).
				Order("i.site_id ASC, i.entity_id ASC, i.update_time DESC, i.id DESC").
				Find(&rows).Error; qerr != nil {
				return qerr
			}
			for _, row := range rows {
				if strings.TrimSpace(row.EntityID) == "" || strings.TrimSpace(row.ActivePath) == "" {
					continue
				}
				if _, exists := out[row.EntityID]; !exists {
					out[row.EntityID] = row.ActivePath
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListSiteDetailPaths 在限定的候选集内读取实际发布路径。历史直接发布的实例可没有
// 投放账本，与 IsExplicitlyDisabled 一致，明确停投的实例不能被旧发布记录重新带出。
func (m *Model) ListSiteDetailPaths(ctx context.Context, projectID, siteID, entityType, lang string, ids []string) ([]NavigationPathRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]NavigationPathRow, error) {
		var rows []NavigationPathRow
		err := tx.Table(tableNamePresentationInstances+" AS i").
			Select("i.entity_id, pp.active_path, pp.artifact_hash").
			Joins("JOIN "+tableNamePresentationPublications+" AS pp ON pp.presentation_id = i.id AND pp.lang = ?", lang).
			Joins("JOIN "+tableNamePresentationArtifacts+" AS a ON a.id = pp.artifact_id AND a.presentation_instance_id = i.id AND a.lang = pp.lang AND a.artifact_hash = pp.artifact_hash AND a.payload_state = 'available'").
			Joins("LEFT JOIN "+tableNameSitePublishTargets+" AS pt ON pt.project_id = i.project_id AND pt.site_id = i.site_id AND pt.entity_type = i.entity_type AND pt.entity_id = i.entity_id").
			Where("i.project_id = ? AND i.site_id = ? AND i.entity_type = ? AND i.entity_id IN ? AND i.instance_role = ? AND i.deleted_at IS NULL", projectID, siteID, entityType, ids, InstanceRoleDetail).
			Where("NOT pp.path_pending AND pp.active_path <> '' AND pt.enabled IS NOT FALSE").
			Find(&rows).Error
		return rows, err
	})
}
