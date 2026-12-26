package navigationservice

import (
	"context"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationenums "go_wp/internal/module/navigation/enums"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
)

// PageSourceReader 是导航来源解析所需的最小页面读口。
type PageSourceReader interface {
	ListPageTitles(ctx context.Context, projectID string) (res []pagecontract.PageTitleResp, err error)
}

// NewSourceResolver 在导航装配入口直接向中性 SourceRegistry 注册页面、业务实体及区块来源。
func NewSourceResolver(pages PageSourceReader, entities []navigationcontract.EntitySource,
	instances presentationcontract.PresentationService, blocks blockcontract.BlockService) *SourceRegistry {
	reg := NewSourceRegistry()
	if pages != nil {
		reg.Register("page", pageSourceProvider{pages: pages})
	}
	for _, source := range entities {
		if source.Reader != nil {
			reg.Register(source.Type, entitySourceProvider{EntitySource: source, instances: instances})
		}
	}
	if blocks != nil {
		reg.Register("block", blockSourceProvider{blocks: blocks})
	}
	return reg
}

type pageSourceProvider struct {
	pages PageSourceReader
}

func (p pageSourceProvider) ResolveBatch(ctx context.Context, projectID string, ids []string) (map[string]navigationcontract.ResolvedSource, error) {
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	titles, err := p.pages.ListPageTitles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]navigationcontract.ResolvedSource, len(ids))
	for _, row := range titles {
		if _, ok := want[row.ID]; !ok {
			continue
		}
		u := row.DraftPath
		if row.ActivePath != nil && *row.ActivePath != "" {
			u = *row.ActivePath
		}
		out[row.ID] = navigationcontract.ResolvedSource{Title: strings.TrimSpace(row.SEOTitle), URL: u}
	}
	return out, nil
}

func (p pageSourceProvider) Candidates(ctx context.Context, projectID string) (navigationcontract.SourceGroup, error) {
	group := navigationcontract.SourceGroup{Type: "page", Title: navigationenums.SourcePage}
	titles, err := p.pages.ListPageTitles(ctx, projectID)
	if err != nil {
		return group, err
	}
	for _, row := range titles {
		u := row.DraftPath
		if row.ActivePath != nil && *row.ActivePath != "" {
			u = *row.ActivePath
		}
		title := strings.TrimSpace(row.SEOTitle)
		if title == "" {
			title = row.DraftPath
		}
		group.Items = append(group.Items, navigationcontract.SourceCandidate{
			ID: row.ID, Label: row.DraftPath, Title: title, URL: u,
		})
	}
	return group, nil
}

type entitySourceProvider struct {
	navigationcontract.EntitySource
	instances presentationcontract.PresentationService
}

func (p entitySourceProvider) ResolveBatch(ctx context.Context, projectID string, ids []string) (map[string]navigationcontract.ResolvedSource, error) {
	out := make(map[string]navigationcontract.ResolvedSource, len(ids))
	if len(ids) == 0 || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	list, err := p.Reader.NavigationOptions(ctx, strings.TrimSpace(projectID), p.EntityType, ids)
	if err != nil || len(list) == 0 {
		return out, err
	}
	urls := contentURLMap(ctx, p.instances, projectID, p.EntityType)
	for _, item := range list {
		out[item.ID] = navigationcontract.ResolvedSource{Title: item.Title, URL: urls[item.ID]}
	}
	return out, nil
}

func (p entitySourceProvider) Candidates(ctx context.Context, projectID string) (navigationcontract.SourceGroup, error) {
	group := navigationcontract.SourceGroup{Type: p.Type, Title: p.Title}
	list, err := p.Reader.NavigationOptions(ctx, projectID, p.EntityType, nil)
	if err != nil || len(list) == 0 {
		return group, err
	}
	urls := contentURLMap(ctx, p.instances, projectID, p.EntityType)
	for _, item := range list {
		if item.Label == "" {
			item.Label = item.ID
		}
		if item.Title == "" {
			item.Title = item.Label
		}
		item.URL = urls[item.ID]
		group.Items = append(group.Items, item)
	}
	return group, nil
}

type blockSourceProvider struct {
	blocks blockcontract.BlockService
}

func (p blockSourceProvider) ResolveBatch(ctx context.Context, projectID string, ids []string) (map[string]navigationcontract.ResolvedSource, error) {
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	list, err := p.blocks.List(ctx, &blockcontract.ListReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	out := make(map[string]navigationcontract.ResolvedSource, len(ids))
	for _, b := range list {
		if _, ok := want[b.ID]; !ok {
			continue
		}
		out[b.ID] = navigationcontract.ResolvedSource{Title: strings.TrimSpace(b.Name)}
	}
	return out, nil
}

func (blockSourceProvider) Candidates(context.Context, string) (navigationcontract.SourceGroup, error) {
	return navigationcontract.SourceGroup{}, nil
}

func contentURLMap(ctx context.Context, instances presentationcontract.PresentationService, projectID, entityType string) map[string]string {
	out := make(map[string]string)
	if instances == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(entityType) == "" {
		return out
	}
	list, err := instances.List(ctx, &presentationcontract.ListReq{ProjectID: strings.TrimSpace(projectID), EntityType: entityType})
	if err != nil {
		return out
	}
	for _, ins := range list {
		if ins != nil && ins.EntityID != "" && ins.URLPath != "" {
			if _, ok := out[ins.EntityID]; !ok {
				out[ins.EntityID] = ins.URLPath
			}
		}
	}
	return out
}
