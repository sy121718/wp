package presentationmodel

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// TemplateRefRow 是展示实例或文档快照引用某个内容模板/版本的查询行。
type TemplateRefRow struct {
	TemplateID string
	EntityID   string
	Label      string
	Detail     string
}

// ListTemplateRefsTx 在调用方事务内反查 presentation_instances 与 document_snapshots 对模板/版本的引用。
// 硬外键未设 ON DELETE，即使展示实例已软删仍会阻塞模板删除，因此实例查询不按 deleted_at 过滤（BUG-063）。
func (m *Model) ListTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs, versionIDs []string) ([]TemplateRefRow, error) {
	if len(templateIDs) == 0 && len(versionIDs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var out []TemplateRefRow
	if len(templateIDs) > 0 {
		var instances []struct {
			ID         string
			TemplateID string
			URLPath    string
			EntityType string
		}
		if err := tx.WithContext(ctx).Table(tableNamePresentationInstances).
			Select("id, template_id, url_path, entity_type").
			Where("project_id = ? AND template_id IN ?", projectID, templateIDs).
			Order("id ASC").Scan(&instances).Error; err != nil {
			return nil, err
		}
		for _, inst := range instances {
			out = append(out, TemplateRefRow{
				TemplateID: inst.TemplateID,
				EntityID:   inst.ID,
				Label:      inst.URLPath,
				Detail:     inst.EntityType,
			})
		}
	}
	if len(versionIDs) > 0 {
		var snaps []struct {
			ID                     string
			PresentationInstanceID string
			TemplateID             string
		}
		if err := tx.WithContext(ctx).Table(tableNameDocumentSnapshots+" AS s").
			Select("s.id, s.presentation_instance_id, v.template_id").
			Joins("JOIN content_template_versions AS v ON v.id = s.source_template_version_id").
			Where("s.source_template_version_id IN ?", versionIDs).
			Where("EXISTS (SELECT 1 FROM "+tableNamePresentationInstances+" AS p WHERE p.id = s.presentation_instance_id AND p.project_id = ?)", projectID).
			Order("s.id ASC").Scan(&snaps).Error; err != nil {
			return nil, err
		}
		for _, s := range snaps {
			out = append(out, TemplateRefRow{
				TemplateID: s.TemplateID,
				EntityID:   s.PresentationInstanceID,
				Label:      "document_snapshot",
				Detail:     s.ID,
			})
		}
	}
	return out, nil
}

// ListReferencedArtifactHashesTx 查询尚未标记删除的 presentation_artifacts 仍在
// manifest->'files' 中引用的内容对象哈希，防止内容对象 GC 误删展示产物正在使用的共享文件（BUG-267）。
func (m *Model) ListReferencedArtifactHashesTx(ctx context.Context, tx *gorm.DB, hashes []string) ([]string, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	handle := tx
	if handle == nil {
		handle = m.db
	}
	var referenced []string
	err := handle.WithContext(ctx).Raw(`
		SELECT DISTINCT kv.value
		FROM public.presentation_artifacts pa
		CROSS JOIN LATERAL jsonb_each_text(pa.manifest -> 'files') AS kv(k, value)
		WHERE pa.payload_state <> 'deleted'
		  AND jsonb_typeof(pa.manifest -> 'files') = 'object'
		  AND kv.value IN ?
	`, hashes).Scan(&referenced).Error
	if err != nil {
		return nil, err
	}
	return referenced, nil
}

// ListReferencedArtifactHashes 使用模块默认数据库连接查询仍在被展示产物引用的内容对象哈希。
func (m *Model) ListReferencedArtifactHashes(ctx context.Context, hashes []string) ([]string, error) {
	return m.ListReferencedArtifactHashesTx(ctx, m.db, hashes)
}
