package l10nservice

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

// TranslateSources 实现 l10n.SourceTranslator：构建期把主语言原文换成目标语种译文。
// 只读 approved 侧（草稿永不进入构建），按字段分组查询，同一事务一次读盘。
func (s *Service) TranslateSources(ctx context.Context, projectID, lang string, items []l10n.SourceTranslation) (map[l10n.SourceTranslation]string, error) {
	out := map[l10n.SourceTranslation]string{}
	if len(items) == 0 || projectID == "" || lang == "" {
		return out, nil
	}
	// 字段 → 哈希 → 原文，同一字段一次查询。
	type fieldBatch struct {
		hashes map[string]bool
		source map[string]string
	}
	batches := map[string]*fieldBatch{}
	for _, it := range items {
		if !l10n.ShouldTranslate(it.Source) {
			continue
		}
		hash, err := l10n.SourceHash(it.Source, l10n.KindPlain)
		if err != nil {
			continue
		}
		b := batches[it.Field]
		if b == nil {
			b = &fieldBatch{hashes: map[string]bool{}, source: map[string]string{}}
			batches[it.Field] = b
		}
		b.hashes[hash] = true
		b.source[hash] = it.Source
	}
	if len(batches) == 0 {
		return out, nil
	}
	_, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (struct{}, error) {
		for field, b := range batches {
			hashes := make([]string, 0, len(b.hashes))
			for h := range b.hashes {
				hashes = append(hashes, h)
			}
			hits, err := s.model.TranslateByHashTx(ctx, tx, projectID, lang, field, hashes)
			if err != nil {
				return struct{}{}, err
			}
			for h, text := range hits {
				if src, ok := b.source[h]; ok && text != "" {
					out[l10n.SourceTranslation{Field: field, Source: src}] = text
				}
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
