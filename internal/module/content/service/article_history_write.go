package contentservice

import (
	"context"
	"maps"
	"slices"

	"gorm.io/gorm"

	contentcontract "go_wp/internal/module/content/contract"
	contentmodel "go_wp/internal/module/content/model"
	presentationcontract "go_wp/internal/module/presentation/contract"
)

// articleChangeSnapshot 单独保存数据列和路径，避免局部合并覆盖旧值或把记录字段写回正文。
func articleChangeSnapshot(data map[string]any, slug string) map[string]any {
	fields := make(map[string]any, len(data)+2)
	maps.Copy(fields, data)
	// 路径来自实体列，投放仅由工程内的投放账本提供。
	delete(fields, "targetSiteIds")
	fields["slug"] = slug
	return fields
}

// replaceContentTargetsTx 投放可能去重、停用或恢复，前后值以同一事务实际启用的站点为准。
// 投放读口按站点 ID 排序，未变动时不向文章记录添加字段。
func (s *Service) replaceContentTargetsTx(ctx context.Context, tx *gorm.DB, item *contentmodel.Entity, ids []string, before, after map[string]any) ([]presentationcontract.TargetWithdrawReceipt, error) {
	var old []string
	var err error
	if item.EntityType == contentcontract.EntityTypeArticle && before != nil {
		old, err = s.targets.ListTargetSiteIDsByEntity(ctx, item.ProjectID, item.EntityType, item.ID)
		if err != nil {
			return nil, err
		}
	}
	receipts, err := s.targets.ReplaceTargetsTx(ctx, tx, item.ProjectID, item.EntityType, item.ID, ids)
	if err != nil || item.EntityType != contentcontract.EntityTypeArticle {
		return receipts, err
	}
	current, err := s.targets.ListTargetSiteIDsByEntity(ctx, item.ProjectID, item.EntityType, item.ID)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(old, current) {
		if before != nil {
			before["targetSiteIds"] = old
		}
		after["targetSiteIds"] = current
	}
	return receipts, nil
}
