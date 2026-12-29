package presentationcontract

import (
	"context"

	"gorm.io/gorm"

	presentationdto "go_wp/internal/module/presentation/dto"
)

type TargetWithdrawReceipt = presentationdto.TargetWithdrawReceipt

// PublishTargetReader 仅向编辑页提供已启用投放的站点。
type PublishTargetReader interface {
	ListTargetSiteIDsByEntity(ctx context.Context, projectID, entityType, entityID string) ([]string, error)
}

// PublishTargetWriter 随实体写入更新投放账本，提交后清理撤回的产物。
type PublishTargetWriter interface {
	// CreateTargetsTx 为本事务刚创建的一批实体登记同一站点的投放，不覆盖存量投放。
	CreateTargetsTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType string, entityIDs []string) error
	ReplaceTargetsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, targetSiteIDs []string) ([]TargetWithdrawReceipt, error)
	FinalizeWithdrawReceipts(ctx context.Context, projectID string, receipts []TargetWithdrawReceipt) error
}

// PublishTargetService 由同一实例向编辑页和实体服务分别提供读写契约。
type PublishTargetService interface {
	PublishTargetReader
	PublishTargetWriter
	ListEnabledBySite(ctx context.Context, projectID, siteID, entityType string) ([]string, error)
}
