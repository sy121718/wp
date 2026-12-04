package presentationservice

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/l10n"
)

// L10nProvider 把展示实例的覆盖文档暴露为 3 层本地化槽位。
type L10nProvider struct {
	model *presentationmodel.Model
}

// NewL10nProvider 显式构造，注册进 pkg/l10n.Registry（AGENTS.md 不变量 9）。
func NewL10nProvider(model *presentationmodel.Model) *L10nProvider {
	return &L10nProvider{model: model}
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return NewL10nProvider(s.m)
}

func (p *L10nProvider) EntityType() string { return l10n.EntityPresentation }

func (p *L10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if _, err := p.lock(ctx, tx, projectID, entityID); err != nil {
		return err
	}
	return nil
}

func (p *L10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := p.lock(ctx, tx, projectID, entityID)
	if err != nil {
		return nil, err
	}
	if len(row.OverrideDocument) == 0 {
		return nil, nil
	}
	doc, err := builder.ParsePage(row.OverrideDocument)
	if err != nil {
		return nil, err
	}
	slots := builder.RootsSlots(doc.Root)
	// 本地化 slug 与页面同构：源文取实例当前访问路径的局部片段，空路径（根）不生成槽位。
	if slug := strings.Trim(strings.TrimSpace(row.URLPath), "/"); slug != "" {
		slots = append(slots, l10n.SourceSlot{Path: PresentationSlugSlot, Text: slug, Kind: l10n.KindSlug})
	}
	return slots, nil
}

// PresentationSlugSlot 是展示实例的本地化 slug 槽位路径（与商品/分类同一命名）。
const PresentationSlugSlot = "slug"

// SlugSlotPath 让实例参与统一的 slug 覆写：未覆写回退主语言 url_path。
func (p *L10nProvider) SlugSlotPath() string { return PresentationSlugSlot }

func (p *L10nProvider) lock(ctx context.Context, tx *gorm.DB, projectID, entityID string) (*presentationmodel.InstanceEntity, error) {
	row, err := p.model.LockInstanceForActivationTx(ctx, tx, projectID, entityID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, l10n.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return row, nil
}
