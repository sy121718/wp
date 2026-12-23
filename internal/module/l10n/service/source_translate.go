package l10nservice

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

// TranslateSources 实现 l10n.SourceTranslator：构建期把主语言原文换成目标语种译文。
// 只读 approved 侧（草稿永不进入构建），按字段分组查询，同一事务一次读盘。
//
// 进程内缓存（键 l10n:{projectID}:{lang}:{field}:{hash}）先于查库命中：
// 命中译文直接返回，命中「已查无译文」标记直接跳过查库；未命中的项才进事务，
// 事务提交成功后回填缓存。写路径在提交后精确失效对应键。
func (s *Service) TranslateSources(ctx context.Context, projectID, lang string, items []l10n.SourceTranslation) (map[l10n.SourceTranslation]string, error) {
	out := map[l10n.SourceTranslation]string{}
	if len(items) == 0 || projectID == "" || lang == "" {
		return out, nil
	}
	// 字段 → 哈希 → 原文列表（不同空白/换行形态可能同哈希，必须全部保留避免覆盖丢译文）。
	type fieldBatch struct {
		hashes  map[string]bool
		sources map[string][]string
		seenSrc map[string]bool
	}
	batches := map[string]*fieldBatch{}
	cached := s.sourceCache != nil
	for _, it := range items {
		if !l10n.ShouldTranslate(it.Source) {
			continue
		}
		hash, err := l10n.SourceHash(it.Source, l10n.KindPlain)
		if err != nil {
			continue
		}
		if cached {
			// 空串是「已查过、库里没有生效译文」的标记，命中后同样不回查库。
			if text, ok := s.sourceCache.Get(sourceCacheKey(projectID, lang, it.Field, hash)); ok {
				if text != "" {
					out[it] = text
				}
				continue
			}
		}
		b := batches[it.Field]
		if b == nil {
			b = &fieldBatch{
				hashes:  map[string]bool{},
				sources: map[string][]string{},
				seenSrc: map[string]bool{},
			}
			batches[it.Field] = b
		}
		b.hashes[hash] = true
		if !b.seenSrc[it.Source] {
			b.seenSrc[it.Source] = true
			b.sources[hash] = append(b.sources[hash], it.Source)
		}
	}
	if len(batches) == 0 {
		return out, nil
	}

	// 事务内只收集命中结果，提交成功后再回填缓存，避免失败事务留下脏条目。
	type filled struct {
		field string
		hash  string
		text  string // 空串表示库里没有生效译文
	}
	var fill []filled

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
			for h, srcs := range b.sources {
				text := hits[h]
				if text != "" {
					for _, src := range srcs {
						out[l10n.SourceTranslation{Field: field, Source: src}] = text
					}
				}
				fill = append(fill, filled{field: field, hash: h, text: text})
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, err
	}

	if cached {
		for _, f := range fill {
			key := sourceCacheKey(projectID, lang, f.field, f.hash)
			if f.text == "" {
				// 负缓存：本进程内确认「该字段该原文暂无生效译文」，存活期比正文短。
				s.sourceCache.SetWithTTL(key, "", sourceCacheMissingTTL)
				continue
			}
			s.sourceCache.Set(key, f.text)
		}
	}
	return out, nil
}
