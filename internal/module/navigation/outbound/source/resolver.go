package source

import (
	"context"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationenums "go_wp/internal/module/navigation/enums"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// PageSourceReader 是导航来源解析所需的最小页面读口。
type PageSourceReader interface {
	ListPageTitles(ctx context.Context, projectID string) (res []pagecontract.PageTitleResp, err error)
	Detail(ctx context.Context, req *pagecontract.DetailReq) (res *pagecontract.PageResp, err error)
}

type Resolver struct {
	pages     PageSourceReader
	contents  contentcontract.ContentService
	instances presentationcontract.PresentationService
	blocks    blockcontract.BlockService
}

func New(pages PageSourceReader, contents contentcontract.ContentService,
	instances presentationcontract.PresentationService, blocks blockcontract.BlockService) *Resolver {
	return &Resolver{pages: pages, contents: contents, instances: instances, blocks: blocks}
}

var _ navigationcontract.SourceResolver = (*Resolver)(nil)

func (r *Resolver) ResolveSource(ctx context.Context, projectID, sourceType, sourceID string) (title, url string, err error) {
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
func (r *Resolver) ResolveSources(ctx context.Context, projectID string, refs []navigationcontract.SourceRef) (map[navigationcontract.SourceRef]navigationcontract.ResolvedSource, error) {
	out := make(map[navigationcontract.SourceRef]navigationcontract.ResolvedSource, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	needPages := false
	needBlocks := false
	contentTypes := make(map[string]map[string]struct{})
	blockIDs := make(map[string]struct{})
	pageIDs := make(map[string]struct{})

	for _, ref := range refs {
		st := strings.TrimSpace(ref.Type)
		id := strings.TrimSpace(ref.ID)
		if st == "" || id == "" {
			continue
		}
		switch st {
		case "page":
			needPages = true
			pageIDs[id] = struct{}{}
		case "article", "product", "category":
			if contentTypes[st] == nil {
				contentTypes[st] = make(map[string]struct{})
			}
			contentTypes[st][id] = struct{}{}
		case "block":
			needBlocks = true
			blockIDs[id] = struct{}{}
		}
	}

	if needPages && r.pages != nil {
		if titles, err := r.pages.ListPageTitles(ctx, projectID); err == nil {
			for _, p := range titles {
				if _, ok := pageIDs[p.ID]; !ok {
					continue
				}
				u := p.DraftPath
				if p.ActivePath != nil && *p.ActivePath != "" {
					u = *p.ActivePath
				}
				out[navigationcontract.SourceRef{Type: "page", ID: p.ID}] = navigationcontract.ResolvedSource{
					Title: strings.TrimSpace(p.SEOTitle),
					URL:   u,
				}
			}
		}
	}

	for entityType, wantIDs := range contentTypes {
		if r.contents == nil {
			continue
		}
		urlByID := r.contentURLMap(ctx, entityType)
		list, err := r.contents.List(ctx, &contentdto.ListReq{EntityType: entityType, Limit: 1000})
		if err != nil {
			continue
		}
		for _, c := range list {
			if c == nil {
				continue
			}
			if _, ok := wantIDs[c.ID]; !ok {
				continue
			}
			out[navigationcontract.SourceRef{Type: entityType, ID: c.ID}] = navigationcontract.ResolvedSource{
				Title: contentTitle(c),
				URL:   urlByID[c.ID],
			}
		}
	}

	if needBlocks && r.blocks != nil {
		if list, err := r.blocks.List(ctx, &blockcontract.ListReq{ProjectID: projectID}); err == nil {
			for _, b := range list {
				if _, ok := blockIDs[b.ID]; !ok {
					continue
				}
				out[navigationcontract.SourceRef{Type: "block", ID: b.ID}] = navigationcontract.ResolvedSource{
					Title: strings.TrimSpace(b.Name),
				}
			}
		}
	}

	return out, nil
}

func (r *Resolver) Candidates(ctx context.Context, projectID string) (groups []navigationcontract.SourceGroup, err error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, nil
	}
	out := make([]navigationcontract.SourceGroup, 0, 5)
	if g := r.pageCandidates(ctx, projectID); len(g.Items) > 0 {
		out = append(out, g)
	}
	for _, entityType := range []string{"article", "product", "category"} {
		if g := r.contentCandidates(ctx, entityType); len(g.Items) > 0 {
			out = append(out, g)
		}
	}

	return out, nil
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

func (r *Resolver) pageCandidates(ctx context.Context, projectID string) navigationcontract.SourceGroup {
	group := navigationcontract.SourceGroup{Type: "page", Title: sourceGroupTitleKey("page")}
	if r.pages == nil {
		return group
	}
	titles, err := r.pages.ListPageTitles(ctx, projectID)
	if err != nil {
		return group
	}
	for _, p := range titles {
		url := p.DraftPath
		if p.ActivePath != nil && *p.ActivePath != "" {
			url = *p.ActivePath
		}
		title := strings.TrimSpace(p.SEOTitle)
		if title == "" {
			title = p.DraftPath
		}
		group.Items = append(group.Items, navigationcontract.SourceCandidate{
			ID: p.ID, Label: p.DraftPath, Title: title, URL: url,
		})
	}
	return group
}

func (r *Resolver) contentCandidates(ctx context.Context, entityType string) navigationcontract.SourceGroup {
	group := navigationcontract.SourceGroup{Type: entityType, Title: sourceGroupTitleKey(entityType)}
	if r.contents == nil {
		return group
	}
	list, err := r.contents.List(ctx, &contentdto.ListReq{EntityType: entityType, Limit: 1000})
	if err != nil {
		return group
	}
	urlByID := r.contentURLMap(ctx, entityType)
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
	return group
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

func (r *Resolver) contentURLMap(ctx context.Context, entityType string) map[string]string {
	out := make(map[string]string)
	if r.instances == nil {
		return out
	}
	list, err := r.instances.List(ctx, &presentationdto.ListReq{EntityType: entityType})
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
