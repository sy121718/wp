package builder

import (
	"go_wp/pkg/builder/core"
)

type assetProbeMemo struct {
	probe func(string) []core.AssetVariant
	cache map[string][]core.AssetVariant
}

func newAssetProbeMemo(probe func(string) []core.AssetVariant) func(string) []core.AssetVariant {
	if probe == nil {
		return nil
	}
	m := &assetProbeMemo{
		probe: probe,
		cache: make(map[string][]core.AssetVariant, 8),
	}
	return m.lookup
}

func (m *assetProbeMemo) lookup(url string) []core.AssetVariant {
	if refs, ok := m.cache[url]; ok {
		return refs
	}
	refs := m.probe(url)
	m.cache[url] = refs
	return refs
}

// 集合只查已有尺寸，单图还允许回读原文件。两种结果分开记忆，避免页面顺序影响输出。
func newAssetBatchMemo(batch func([]string) (map[string][]core.AssetVariant, error)) func([]string) (map[string]core.ImageCandidates, error) {
	if batch == nil {
		return nil
	}
	cache := make(map[string]core.ImageCandidates)
	return func(urls []string) (map[string]core.ImageCandidates, error) {
		out := make(map[string]core.ImageCandidates, len(urls))
		var missing []string
		for _, u := range urls {
			if _, ok := out[u]; ok || u == "" {
				continue
			}
			info, ok := cache[u]
			out[u] = info
			if !ok {
				missing = append(missing, u)
			}
		}
		if len(missing) == 0 {
			return out, nil
		}
		refs, err := batch(missing)
		if err != nil {
			return nil, err
		}
		for _, u := range missing {
			info := core.ImageCandidatesOf(refs[u])
			cache[u], out[u] = info, info
		}
		return out, nil
	}
}
