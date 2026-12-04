package l10nservice

import (
	"context"
	"strings"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// normalizeSlugValue 把库内 slug 值收敛成局部片段（不含首尾斜杠）。
func normalizeSlugValue(raw string) string {
	return strings.Trim(strings.TrimSpace(raw), "/")
}

// Slugs 返回实体在指定语种下已审生效的 slug（逻辑路径，如 "/about-us"）。
//
// 只读 approved 侧：草稿 slug 永不参与构建与路径解析。
func (s *Service) Slugs(ctx context.Context, projectID string, ref l10n.EntityRef, langs []string) (map[string]string, error) {
	if ref.Empty() {
		return nil, nil
	}
	slot, ok := s.registry.SlugSlotOf(ref.Type)
	if !ok {
		return nil, nil
	}
	rows, err := s.model.ApprovedRows(ctx, projectID, ref.Type, []string{ref.ID})
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(langs))
	for _, lang := range langs {
		if trimmed := strings.TrimSpace(lang); trimmed != "" {
			want[trimmed] = true
		}
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.SlotPath != slot || row.ApprovedText == nil {
			continue
		}
		lang := strings.TrimSpace(row.Lang)
		if len(want) > 0 && !want[lang] {
			continue
		}
		if slug := normalizeSlugValue(*row.ApprovedText); slug != "" {
			out[lang] = slug
		}
	}
	return out, nil
}

// SlugOf 返回实体单语种已审 slug；未覆写时 ok=false。
func (s *Service) SlugOf(ctx context.Context, projectID string, ref l10n.EntityRef, lang string) (string, bool, error) {
	slugs, err := s.Slugs(ctx, projectID, ref, []string{lang})
	if err != nil {
		return "", false, err
	}
	value, ok := slugs[strings.TrimSpace(lang)]
	return value, ok, nil
}

// RoutesFor 返回实体各语种的规范完整路径，供构建期冻结 RouteMapSnapshot。
//
// defaultPath 是该实体的主语言逻辑路径（页面取 draft_path，商品/文章/分类取
// 自身 slug）；未覆写语种回退它。站点语言 URL 方案与语言短码由组合根注入的
// SlugPolicy 提供，l10n 服务不直接读 project 配置。
func (s *Service) RoutesFor(ctx context.Context, projectID string, ref l10n.EntityRef, defaultPath string, langs []string) ([]publish.RouteEntry, error) {
	if ref.Empty() || s.slugPolicy == nil {
		return nil, nil
	}
	policy, err := s.slugPolicy(ctx, projectID)
	if err != nil {
		return nil, err
	}
	slugs, err := s.Slugs(ctx, projectID, ref, langs)
	if err != nil {
		return nil, err
	}
	resolver := publish.NewURLResolver(policy.Rule, policy.Rule.DefaultLang, slugs)
	rows, err := resolver.Alternatives(langs, defaultPath)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].EntityType = ref.Type
		rows[i].EntityID = ref.ID
	}
	return rows, nil
}
