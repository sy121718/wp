package navigationservice

import (
	"context"
	"strings"

	navigationcontract "go_wp/internal/module/navigation/contract"
)

// SourceKindProvider 是单一导航来源类型（如 page、article、product、block）的批量解析与候选枚举口。
// 引擎层通过该中性端口聚合各业务/兄弟来源，不反向 import 具体模块。
type SourceKindProvider interface {
	ResolveBatch(ctx context.Context, projectID string, ids []string) (map[string]navigationcontract.ResolvedSource, error)
	Candidates(ctx context.Context, projectID string) (navigationcontract.SourceGroup, error)
}

// SourceRegistry 实现 navigationcontract.SourceResolver，按来源类型分组后一次性批量解析。
type SourceRegistry struct {
	order     []string
	providers map[string]SourceKindProvider
}

var _ navigationcontract.SourceResolver = (*SourceRegistry)(nil)

// NewSourceRegistry 构造空的导航来源注册表。
func NewSourceRegistry() *SourceRegistry {
	return &SourceRegistry{providers: map[string]SourceKindProvider{}}
}

// Register 登记一个来源类型及其实体读取器；重复登记按首次顺序覆盖。
func (r *SourceRegistry) Register(kind string, p SourceKindProvider) {
	if r == nil || p == nil {
		return
	}
	k := strings.TrimSpace(kind)
	if k == "" {
		return
	}
	if _, exists := r.providers[k]; !exists {
		r.order = append(r.order, k)
	}
	r.providers[k] = p
}

func (r *SourceRegistry) ResolveSource(ctx context.Context, projectID, sourceType, sourceID string) (title, url string, err error) {
	ref := navigationcontract.SourceRef{
		Type: strings.TrimSpace(sourceType),
		ID:   strings.TrimSpace(sourceID),
	}
	res, err := r.ResolveSources(ctx, projectID, []navigationcontract.SourceRef{ref})
	if err != nil {
		return "", "", err
	}
	hit := res[ref]
	return hit.Title, hit.URL, nil
}

// ResolveSources 按来源类型分组一次性批量查齐所有菜单来源的标题与路径。
func (r *SourceRegistry) ResolveSources(ctx context.Context, projectID string, refs []navigationcontract.SourceRef) (map[navigationcontract.SourceRef]navigationcontract.ResolvedSource, error) {
	out := make(map[navigationcontract.SourceRef]navigationcontract.ResolvedSource, len(refs))
	if r == nil || len(refs) == 0 {
		return out, nil
	}
	byType := make(map[string][]string)
	seen := make(map[navigationcontract.SourceRef]struct{}, len(refs))
	for _, ref := range refs {
		st := strings.TrimSpace(ref.Type)
		id := strings.TrimSpace(ref.ID)
		if st == "" || id == "" {
			continue
		}
		key := navigationcontract.SourceRef{Type: st, ID: id}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		byType[st] = append(byType[st], id)
	}
	for st, ids := range byType {
		p := r.providers[st]
		if p == nil || len(ids) == 0 {
			continue
		}
		resolved, err := p.ResolveBatch(ctx, projectID, ids)
		if err != nil {
			continue
		}
		for id, item := range resolved {
			out[navigationcontract.SourceRef{Type: st, ID: id}] = item
		}
	}
	return out, nil
}

func (r *SourceRegistry) Candidates(ctx context.Context, projectID string) ([]navigationcontract.SourceGroup, error) {
	projectID = strings.TrimSpace(projectID)
	if r == nil || projectID == "" {
		return nil, nil
	}
	out := make([]navigationcontract.SourceGroup, 0, len(r.order))
	for _, kind := range r.order {
		p := r.providers[kind]
		if p == nil {
			continue
		}
		g, err := p.Candidates(ctx, projectID)
		if err != nil || len(g.Items) == 0 {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}
