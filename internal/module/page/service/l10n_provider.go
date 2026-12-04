package pageservice

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/l10n"
)

// L10nProvider 把页面文档暴露为 3 层本地化槽位来源。
// 只读草稿文档：槽位与节点 ID 来自编辑态文档，与发布产物无关。
type L10nProvider struct {
	model *pagemodel.Model
}

// NewL10nProvider 显式构造，注册进 pkg/l10n.Registry（AGENTS.md 不变量 9）。
func NewL10nProvider(model *pagemodel.Model) *L10nProvider {
	return &L10nProvider{model: model}
}

// L10nProvider 返回本模块的槽位 Provider，供组合根注册。
func (s *Service) L10nProvider() *L10nProvider {
	return NewL10nProvider(s.model)
}

func (p *L10nProvider) EntityType() string { return l10n.EntityPage }

func (p *L10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if _, err := p.model.LockDraftTx(ctx, tx, projectID, entityID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return l10n.ErrNotFound
		}
		return err
	}
	return nil
}

func (p *L10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	row, err := p.model.LockDraftTx(ctx, tx, projectID, entityID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, l10n.ErrNotFound
		}
		return nil, err
	}
	page, err := builder.ParsePage(row.DraftDocument)
	if err != nil {
		return nil, err
	}
	slots := builder.PageSlots(page)
	// 本地化 slug 是虚拟槽位：源语言值取 draft_path 末段，首页（路径 "/"）没有可改的段。
	if slug := pageSlugSource(row.DraftPath); slug != "" {
		slots = append(slots, l10n.SourceSlot{
			Path: builder.PageSlugSlot, Text: slug, Kind: l10n.KindSlug,
			Spec: l10n.FieldSpec{Kind: l10n.KindSlug, MaxRunes: 80},
		})
	}
	return slots, nil
}

// SlugSlotPath 声明页面 slug 槽位路径，供 URLResolver 组装本地化路径。
func (p *L10nProvider) SlugSlotPath() string { return builder.PageSlugSlot }

// pageSlugSource 把草稿逻辑路径转成 slug 源值（局部片段，如 "about"）。
// 首页（"/"）没有可覆写的片段，返回空串不生成槽位。
func pageSlugSource(path string) string {
	trimmed := strings.Trim(strings.TrimSpace(path), "/")
	if trimmed == "" {
		return ""
	}
	return trimmed
}
