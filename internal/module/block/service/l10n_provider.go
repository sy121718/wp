package blockservice

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockmodel "go_wp/internal/module/block/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/l10n"
)

// L10nProvider 把块文档暴露为 3 层本地化槽位来源。
type L10nProvider struct {
	model *blockmodel.Model
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return &L10nProvider{model: s.model}
}

func (p *L10nProvider) EntityType() string { return l10n.EntityBlock }

func (p *L10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if _, err := lockBlockTx(ctx, tx, p.model, projectID, entityID); err != nil {
		return err
	}
	return nil
}

func (p *L10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := lockBlockTx(ctx, tx, p.model, projectID, entityID)
	if err != nil {
		return nil, err
	}
	page, err := builder.ParsePage(row.Document)
	if err != nil {
		return nil, err
	}
	return builder.RootsSlots(page.Root), nil
}

func lockBlockTx(ctx context.Context, tx *gorm.DB, model *blockmodel.Model, projectID, entityID string) (*blockmodel.BlockEntity, error) {
	projectID = strings.TrimSpace(projectID)
	entityID = strings.TrimSpace(entityID)
	if _, err := uuid.Parse(projectID); err != nil {
		return nil, l10n.ErrNotFound
	}
	if _, err := uuid.Parse(entityID); err != nil {
		return nil, l10n.ErrNotFound
	}
	rows, err := model.LockByIDsTx(ctx, tx, projectID, []string{entityID})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, l10n.ErrNotFound
	}
	return &rows[0], nil
}
