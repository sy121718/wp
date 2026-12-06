package navigationhttp

import (
	"context"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationenums "go_wp/internal/module/navigation/enums"
	navigationservice "go_wp/internal/module/navigation/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// PageSourceReader 是导航来源解析所需的最小页面读口。
type PageSourceReader interface {
	ListPageTitles(ctx context.Context, projectID string) (res []pagecontract.PageTitleResp, err error)
	Detail(ctx context.Context, req *pagecontract.DetailReq) (res *pagecontract.PageResp, err error)
}

// NewSourceResolver 在导航装配入口直接向中性 SourceRegistry 注册页/内容/区块四类来源提供方。
func NewSourceResolver(pages PageSourceReader, contents contentcontract.ContentService,
	instances presentationcontract.PresentationService, blocks blockcontract.BlockService) *navigationservice.SourceRegistry {
	reg := navigationservice.NewSourceRegistry()
	if pages != nil {
		reg.Register("page", pageSourceProvider{pages: pages})
	}
	if contents != nil {
		for _, kind := range []string{"article", "product", "category"} {
			reg.Register(kind, contentSourceProvider{entityType: kind, contents: contents, instances: instances})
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
		return group, nil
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

type contentSourceProvider struct {
	entityType string
	contents   contentcontract.ContentService
	instances  presentationcontract.PresentationService
}

func (p contentSourceProvider) ResolveBatch(ctx context.Context, _ string, ids []string) (map[string]navigationcontract.ResolvedSource, error) {
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	list, err := p.contents.List(ctx, &contentdto.ListReq{EntityType: p.entityType, Limit: 1000})
	if err != nil {
		return nil, err
	}
	urlByID := contentURLMap(ctx, p.instances, p.entityType)
	out := make(map[string]navigationcontract.ResolvedSource, len(ids))
	for _, c := range list {
		if c == nil {
			continue
		}
		if _, ok := want[c.ID]; !ok {
			continue
		}
		out[c.ID] = navigationcontract.ResolvedSource{Title: contentTitle(c), URL: urlByID[c.ID]}
	}
	return out, nil
}

func (p contentSourceProvider) Candidates(ctx context.Context, _ string) (navigationcontract.SourceGroup, error) {
	group := navigationcontract.SourceGroup{Type: p.entityType, Title: sourceGroupTitleKey(p.entityType)}
	list, err := p.contents.List(ctx, &contentdto.ListReq{EntityType: p.entityType, Limit: 1000})
	if err != nil {
		return group, nil
	}
	urlByID := contentURLMap(ctx, p.instances, p.entityType)
	for _, c := range list {
		if c == nil {
			continue
		}
		label := strings.TrimSpace(c.Slug)
		if label == "" {
			label = c.ID
		}
		title := contentTitle(c)
		if title == "" {
			title = label
		}
		group.Items = append(group.Items, navigationcontract.SourceCandidate{
			ID: c.ID, Label: label, Title: title, URL: urlByID[c.ID],
		})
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

func sourceGroupTitleKey(entityType string) string {
	switch strings.TrimSpace(entityType) {
	case "page":
		return navigationenums.SourcePage
	case "article":
		return navigationenums.SourceArticle
	case "product":
		return navigationenums.SourceProduct
	case "category":
		return navigationenums.SourceCategory
	default:
		return strings.TrimSpace(entityType)
	}
}

func contentTitle(c *contentdto.ContentResp) string {
	for _, key := range []string{"title", "name"} {
		if v, ok := c.Data[key]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func contentURLMap(ctx context.Context, instances presentationcontract.PresentationService, entityType string) map[string]string {
	out := make(map[string]string)
	if instances == nil {
		return out
	}
	list, err := instances.List(ctx, &presentationdto.ListReq{EntityType: entityType})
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
