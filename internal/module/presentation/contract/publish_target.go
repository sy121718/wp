package presentationcontract

import (
	"context"

	"gorm.io/gorm"

	presentationdto "go_wp/internal/module/presentation/dto"
	json "go_wp/pkg/jsonx"
)

type SitePublishTarget = presentationdto.PublishTargetResp
type TargetWithdrawReceipt = presentationdto.TargetWithdrawReceipt

// PublishTargetService 管理实体向站点的投放意愿、批量替换与真实撤回。
type PublishTargetService interface {
	SetTarget(ctx context.Context, projectID, siteID, entityType, entityID string, enabled bool, seoOverride json.RawMessage) (*SitePublishTarget, error)
	DisableTarget(ctx context.Context, projectID, siteID, entityType, entityID string) error
	ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, targetSiteIDs []string) (disabledSiteIDs []string, err error)
	// ReplaceTargetsTx 在调用方工程事务内同步投放账本、下线实例与路由并登记待清理回执；提交后必须调用 FinalizeWithdrawReceipts 执行物理清理。
	ReplaceTargetsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, targetSiteIDs []string) ([]TargetWithdrawReceipt, error)
	FinalizeWithdrawReceipts(ctx context.Context, projectID string, receipts []TargetWithdrawReceipt) error
	ConvergePendingWithdrawals(ctx context.Context) (int, error)
	ListTargetSiteIDsByEntity(ctx context.Context, projectID, entityType, entityID string) ([]string, error)
	ListByEntity(ctx context.Context, projectID, entityType, entityID string) ([]SitePublishTarget, error)
	ListEnabledBySite(ctx context.Context, projectID, siteID, entityType string) ([]string, error)
	IsExplicitlyDisabled(ctx context.Context, projectID, siteID, entityType, entityID string) (bool, error)
}
