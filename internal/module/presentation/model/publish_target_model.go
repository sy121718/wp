package presentationmodel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSitePublishTargets = "site_publish_targets"

// SitePublishTargetEntity 记录实体向某站点的投放意愿与版本（不是已上线证明）。
type SitePublishTargetEntity struct {
	ProjectID   string          `gorm:"column:project_id;not null"`
	SiteID      string          `gorm:"column:site_id;primaryKey"`
	EntityType  string          `gorm:"column:entity_type;primaryKey"`
	EntityID    string          `gorm:"column:entity_id;primaryKey"`
	Enabled     bool            `gorm:"column:enabled;not null"`
	Revision    int64           `gorm:"column:revision;not null"`
	SEOOverride json.RawMessage `gorm:"column:seo_override;not null"`
	CreatedAt   time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt   time.Time       `gorm:"column:update_time;not null"`
}

func (SitePublishTargetEntity) TableName() string { return tableNameSitePublishTargets }

type PublishTargetModel struct {
	db *gorm.DB
}

func NewPublishTargetModel(db *gorm.DB) *PublishTargetModel {
	return &PublishTargetModel{db: db}
}

func (m *PublishTargetModel) Get(ctx context.Context, projectID, siteID, entityType, entityID string) (*SitePublishTargetEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (*SitePublishTargetEntity, error) {
		return m.GetTx(ctx, tx, projectID, siteID, entityType, entityID)
	})
}

func (m *PublishTargetModel) GetTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string) (*SitePublishTargetEntity, error) {
	var e SitePublishTargetEntity
	err := tx.WithContext(ctx).
		Where("project_id = ? AND site_id = ? AND entity_type = ? AND entity_id = ?", projectID, siteID, entityType, entityID).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *PublishTargetModel) ListByEntity(ctx context.Context, projectID, entityType, entityID string) ([]SitePublishTargetEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]SitePublishTargetEntity, error) {
		var list []SitePublishTargetEntity
		err := tx.WithContext(ctx).
			Where("project_id = ? AND entity_type = ? AND entity_id = ?", projectID, entityType, entityID).
			Order("site_id ASC").
			Find(&list).Error
		return list, err
	})
}

// ListTargetSiteIDsByEntity 返回该实体当前已启用投放的站点 ID 列表（按 site_id 升序）。
func (m *PublishTargetModel) ListTargetSiteIDsByEntity(ctx context.Context, projectID, entityType, entityID string) ([]string, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]string, error) {
		var ids []string
		err := tx.WithContext(ctx).
			Table(tableNameSitePublishTargets).
			Where("project_id = ? AND entity_type = ? AND entity_id = ? AND enabled = true", projectID, entityType, entityID).
			Order("site_id ASC").
			Pluck("site_id", &ids).Error
		return ids, err
	})
}

func (m *PublishTargetModel) ListEnabledBySite(ctx context.Context, projectID, siteID, entityType string) ([]string, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]string, error) {
		var ids []string
		err := tx.WithContext(ctx).
			Table(tableNameSitePublishTargets).
			Where("project_id = ? AND site_id = ? AND entity_type = ? AND enabled = true", projectID, siteID, entityType).
			Pluck("entity_id", &ids).Error
		return ids, err
	})
}

// IsExplicitlyDisabled 判断某实体在指定站点是否存在已显式停用（enabled = false）的投放记录。
// 若不存在投放记录返回 (false, nil)，不阻断未接入投放表的历史流程。
func (m *PublishTargetModel) IsExplicitlyDisabled(ctx context.Context, projectID, siteID, entityType, entityID string) (bool, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (bool, error) {
		return m.isExplicitlyDisabledQuery(ctx, tx, projectID, siteID, entityType, entityID, false)
	})
}

// IsExplicitlyDisabledTx 在调用方事务内检查站点投放是否已被显式停用，并加 SHARE 行锁与并发撤回协调。
// 若不存在投放记录返回 (false, nil)，不阻断未接入投放表的历史流程。
func (m *PublishTargetModel) IsExplicitlyDisabledTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string) (bool, error) {
	if tx == nil {
		return false, errors.New("presentation: IsExplicitlyDisabledTx 需要调用方事务")
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return false, err
	}
	return m.isExplicitlyDisabledQuery(ctx, tx, projectID, siteID, entityType, entityID, true)
}

func (m *PublishTargetModel) isExplicitlyDisabledQuery(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string, lockShare bool) (bool, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(siteID) == "" ||
		strings.TrimSpace(entityType) == "" || strings.TrimSpace(entityID) == "" {
		return false, nil
	}
	var row struct {
		Enabled bool `gorm:"column:enabled"`
	}
	q := tx.WithContext(ctx).
		Table(tableNameSitePublishTargets).
		Select("enabled").
		Where("project_id = ? AND site_id = ? AND entity_type = ? AND entity_id = ?", projectID, siteID, entityType, entityID)
	if lockShare {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !row.Enabled, nil
}

// IsPublishTargetDisabledTx 供发布事务内校验站点投放资格（与并发撤回行锁协调）。
func (m *Model) IsPublishTargetDisabledTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string) (bool, error) {
	return NewPublishTargetModel(m.db).IsExplicitlyDisabledTx(ctx, tx, projectID, siteID, entityType, entityID)
}

// IsPublishTargetDisabled 供发布激活前校验站点投放资格。
func (m *Model) IsPublishTargetDisabled(ctx context.Context, projectID, siteID, entityType, entityID string) (bool, error) {
	return NewPublishTargetModel(m.db).IsExplicitlyDisabled(ctx, projectID, siteID, entityType, entityID)
}

// UpsertTx 写入或更新投放关系，并在冲突时递增 revision，使旧发布/撤回任务可被识别并拒绝。
func (m *PublishTargetModel) UpsertTx(ctx context.Context, tx *gorm.DB, e *SitePublishTargetEntity) error {
	if tx == nil {
		return errors.New("presentation: UpsertTx 需要调用方事务")
	}
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if len(e.SEOOverride) == 0 {
		e.SEOOverride = json.RawMessage("{}")
	}
	if e.Revision <= 0 {
		e.Revision = 1
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "site_id"}, {Name: "entity_type"}, {Name: "entity_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"enabled":      e.Enabled,
			"seo_override": e.SEOOverride,
			"revision":     gorm.Expr(tableNameSitePublishTargets + ".revision + 1"),
			"update_time":  e.UpdatedAt,
		}),
	}).Create(e).Error
}

// DisableTx 取消投放并推进 revision，立即阻止新交易与迟到发布激活。
func (m *PublishTargetModel) DisableTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string, now time.Time) (int64, error) {
	if tx == nil {
		return 0, errors.New("presentation: DisableTx 需要调用方事务")
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return 0, err
	}
	res := tx.WithContext(ctx).Model(&SitePublishTargetEntity{}).
		Where("project_id = ? AND site_id = ? AND entity_type = ? AND entity_id = ?", projectID, siteID, entityType, entityID).
		Updates(map[string]any{
			"enabled":     false,
			"revision":    gorm.Expr("revision + 1"),
			"update_time": now,
		})
	return res.RowsAffected, res.Error
}

// CreateTargetsTx 新建投放，遇到既有记录或站点归属不匹配时由约束拒绝整批。
func (m *PublishTargetModel) CreateTargetsTx(ctx context.Context, tx *gorm.DB, projectID string, rows []SitePublishTargetEntity) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).CreateInBatches(rows, 100).Error
}

// ReplaceTargetsTx 批量替换实体的目标站点集合，返回本次被新停用的站点 ID（按升序排列）。
func (m *PublishTargetModel) ReplaceTargetsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, siteIDs []string, now time.Time) ([]string, error) {
	if tx == nil {
		return nil, errors.New("presentation: ReplaceTargetsTx 需要调用方事务")
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}

	wantSet := make(map[string]bool, len(siteIDs))
	wantList := make([]string, 0, len(siteIDs))
	for _, raw := range siteIDs {
		sid := strings.TrimSpace(raw)
		if sid == "" || wantSet[sid] {
			continue
		}
		wantSet[sid] = true
		wantList = append(wantList, sid)
	}

	var existing []SitePublishTargetEntity
	if err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND entity_type = ? AND entity_id = ?", projectID, entityType, entityID).
		Find(&existing).Error; err != nil {
		return nil, err
	}

	existingBySite := make(map[string]SitePublishTargetEntity, len(existing))
	var disabledSiteIDs []string
	for _, row := range existing {
		existingBySite[row.SiteID] = row
		if row.Enabled && !wantSet[row.SiteID] {
			if _, err := m.DisableTx(ctx, tx, projectID, row.SiteID, entityType, entityID, now); err != nil {
				return nil, err
			}
			disabledSiteIDs = append(disabledSiteIDs, row.SiteID)
		}
	}

	for _, sid := range wantList {
		if prev, ok := existingBySite[sid]; ok && prev.Enabled {
			continue
		}
		e := &SitePublishTargetEntity{
			ProjectID:   projectID,
			SiteID:      sid,
			EntityType:  entityType,
			EntityID:    entityID,
			Enabled:     true,
			SEOOverride: json.RawMessage("{}"),
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if prev, ok := existingBySite[sid]; ok && len(prev.SEOOverride) > 0 {
			e.SEOOverride = prev.SEOOverride
		}
		if err := m.UpsertTx(ctx, tx, e); err != nil {
			return nil, err
		}
	}

	slices.Sort(disabledSiteIDs)
	return disabledSiteIDs, nil
}

// WithdrawInstancesForTargetTx 在保留展示实例行及编辑配置的前提下，
// 清空该目标站点的已发布指向、推进 input_version 阻止在途旧发布任务提交，并标记 stale = true。
// 返回每个受影响实例对应的原 active_path 集合，供后续下线公开路由与物理符号链接。
func (m *PublishTargetModel) WithdrawInstancesForTargetTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string, now time.Time) (map[string][]string, error) {
	if tx == nil {
		return nil, errors.New("presentation: WithdrawInstancesForTargetTx 需要调用方事务")
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}

	var instances []InstanceEntity
	if err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND site_id = ? AND entity_type = ? AND entity_id = ? AND deleted_at IS NULL",
			projectID, siteID, entityType, entityID).
		Find(&instances).Error; err != nil {
		return nil, err
	}

	pathsByInstance := make(map[string][]string, len(instances))
	if len(instances) == 0 {
		return pathsByInstance, nil
	}

	instIDs := make([]string, 0, len(instances))
	for _, inst := range instances {
		instIDs = append(instIDs, inst.ID)
		pathsByInstance[inst.ID] = nil
	}

	var pubs []PublicationEntity
	if err := tx.WithContext(ctx).
		Where("presentation_id IN ?", instIDs).
		Find(&pubs).Error; err != nil {
		return nil, err
	}
	for _, pub := range pubs {
		if p := strings.TrimSpace(pub.ActivePath); p != "" {
			pathsByInstance[pub.PresentationID] = append(pathsByInstance[pub.PresentationID], p)
		}
	}

	if err := tx.WithContext(ctx).
		Model(&PublicationEntity{}).
		Where("presentation_id IN ?", instIDs).
		Updates(map[string]any{
			"artifact_id":   nil,
			"artifact_hash": "",
			"path_pending":  false,
			"receipt_id":    nil,
			"update_time":   now,
		}).Error; err != nil {
		return nil, err
	}

	if err := tx.WithContext(ctx).
		Model(&InstanceEntity{}).
		Where("id IN ? AND project_id = ?", instIDs, projectID).
		Updates(map[string]any{
			"active_artifact_id": nil,
			"staged_artifact_id": nil,
			"staged_snapshot_id": nil,
			"stale":              true,
			"input_version":      gorm.Expr("input_version + 1"),
			"update_time":        now,
		}).Error; err != nil {
		return nil, err
	}

	return pathsByInstance, nil
}
