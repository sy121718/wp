package presentationmodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// OrphanPresentationArtifact 是超过宽限期、未再被发布账本引用的实例产物行。
type OrphanPresentationArtifact struct {
	ID           string `gorm:"column:id"`
	ArtifactHash string `gorm:"column:artifact_hash"`
}

// PurgePresentationGarbage 清理单个工程内超期的孤立实例产物与快照：
// 产物必须不在 presentation_publications 的 artifact_id/artifact_hash 引用中；
// 快照必须不再被任何 presentation_artifacts 行引用。
func (m *Model) PurgePresentationGarbageTx(ctx context.Context, tx *gorm.DB, projectID string, before time.Time,
	protectedHashes []string, dryRun bool) (artifacts []OrphanPresentationArtifact, snapshots int64, err error) {
	if strings.TrimSpace(projectID) == "" || tx == nil {
		return nil, 0, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, 0, err
	}
	q := tx.WithContext(ctx).Model(&ArtifactEntity{}).
		Select("id, artifact_hash").
		Where("create_time < ? AND payload_state <> ?", before, "deleted").
		Where("presentation_instance_id IN (?)", tx.Model(&InstanceEntity{}).Select("id").Where("project_id = ?", projectID)).
		Where("NOT EXISTS (SELECT 1 FROM " + tableNamePresentationInstances + " i WHERE i.active_artifact_id = " + tableNamePresentationArtifacts + ".id OR i.staged_artifact_id = " + tableNamePresentationArtifacts + ".id)").
		Where("NOT EXISTS (SELECT 1 FROM " + tableNamePresentationPublications + " p WHERE p.artifact_id = " + tableNamePresentationArtifacts + ".id OR (p.artifact_hash <> '' AND p.artifact_hash = " + tableNamePresentationArtifacts + ".artifact_hash))")
	if len(protectedHashes) > 0 {
		q = q.Where("artifact_hash NOT IN ?", protectedHashes)
	}
	if err := q.Find(&artifacts).Error; err != nil {
		return nil, 0, err
	}
	sq := tx.WithContext(ctx).Model(&SnapshotEntity{}).
		Where("create_time < ?", before).
		Where("presentation_instance_id IN (?)", tx.Model(&InstanceEntity{}).Select("id").Where("project_id = ?", projectID)).
		Where("NOT EXISTS (SELECT 1 FROM " + tableNamePresentationInstances + " i WHERE i.current_snapshot_id = " + tableNameDocumentSnapshots + ".id OR i.staged_snapshot_id = " + tableNameDocumentSnapshots + ".id)").
		Where("NOT EXISTS (SELECT 1 FROM " + tableNamePresentationArtifacts + " a WHERE a.snapshot_id = " + tableNameDocumentSnapshots + ".id)")
	if dryRun {
		if err := sq.Count(&snapshots).Error; err != nil {
			return nil, 0, err
		}
		return artifacts, snapshots, nil
	}
	res := sq.Delete(&SnapshotEntity{})
	if res.Error != nil {
		return nil, 0, res.Error
	}
	snapshots = res.RowsAffected
	if len(artifacts) > 0 {
		ids := make([]string, 0, len(artifacts))
		for _, a := range artifacts {
			ids = append(ids, a.ID)
		}
		// 先清理依赖明细外键引用，再删孤立产物行，避免触发 23503 约束错误。
		if derr := tx.WithContext(ctx).Where("artifact_id IN ?", ids).Delete(&DependencyEntity{}).Error; derr != nil {
			return nil, 0, derr
		}
		if derr := tx.WithContext(ctx).Where("id IN ?", ids).Delete(&ArtifactEntity{}).Error; derr != nil {
			return nil, 0, derr
		}
	}
	return artifacts, snapshots, nil
}
