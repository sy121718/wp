package navigationservice

import (
	"context"
	"errors"

	"gorm.io/gorm"

	navigationmodel "go_wp/internal/module/navigation/model"
	"go_wp/pkg/l10n"
)

// L10nProvider 把导航标题暴露为 3 层本地化槽位。
type L10nProvider struct {
	model *navigationmodel.Model
}

// NewL10nProvider 显式构造，注册进 pkg/l10n.Registry（AGENTS.md 不变量 9）。
func NewL10nProvider(model *navigationmodel.Model) *L10nProvider {
	return &L10nProvider{model: model}
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return NewL10nProvider(s.m)
}

func (p *L10nProvider) EntityType() string { return l10n.EntityNavigation }

func (p *L10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	_, err := p.model.GetForUpdateTx(ctx, tx, projectID, entityID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return l10n.ErrNotFound
	}
	return err
}

func (p *L10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := p.model.GetForUpdateTx(ctx, tx, projectID, entityID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, l10n.ErrNotFound
		}
		return nil, err
	}
	if row.Title == "" {
		return nil, nil
	}
	return []l10n.SourceSlot{{Path: "title", Text: row.Title, Kind: l10n.KindPlain}}, nil
}
