package pageservice

import (
	"context"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	pagedto "go_wp/internal/module/page/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"strings"
)

type PageScope struct {
	ProjectID, SiteID string
	Sites             []projectcontract.SiteResp
	Filtered          bool
}

// ResolvePageScope 新建与列表共用工程站点校验。旧列表书签无站点时允许回到首个工程，新建不能静默改选写入目标。
func ResolvePageScope(ctx context.Context, projects []projectcontract.ProjectResp, reader projectcontract.SiteReader, q *pagedto.PageListQueryReq, creating bool) (PageScope, error) {
	pid, sid := strings.TrimSpace(q.Project), strings.TrimSpace(q.SiteID)
	if pid == "" {
		pid = strings.TrimSpace(q.ProjectID)
	}
	if sid == "" {
		sid = strings.TrimSpace(q.Site)
	}
	if (q.ProjectID != "" && strings.TrimSpace(q.ProjectID) != pid) || (q.Site != "" && strings.TrimSpace(q.Site) != sid) {
		return PageScope{}, ErrInvalidParam
	}
	var out PageScope
	for _, p := range projects {
		if p.ID == pid && pid != "" {
			out.ProjectID = pid
			out.Filtered = true
			break
		}
	}
	if !out.Filtered {
		if pid != "" && (creating || sid != "") {
			return PageScope{}, ErrInvalidParam
		}
		if len(projects) > 0 {
			out.ProjectID = projects[0].ID
		}
	}
	if reader != nil && out.ProjectID != "" {
		sites, err := reader.ListSites(ctx, out.ProjectID)
		if err != nil {
			return PageScope{}, err
		}
		out.Sites = sites
	}
	for _, site := range out.Sites {
		if site.ID == "" || (site.ProjectID != "" && site.ProjectID != out.ProjectID) {
			return PageScope{}, ErrInvalidParam
		}
		if sid == site.ID || (sid == "" && creating && (out.SiteID == "" || site.IsDefault)) {
			out.SiteID = site.ID
		}
	}
	if sid != "" && out.SiteID == "" {
		return PageScope{}, ErrInvalidParam
	}
	return out, nil
}

// NewPageBlueprints 只在已有建页目标时读取公共及本工程私有蓝图，不把草稿内容交给表单。
func NewPageBlueprints(ctx context.Context, reader blueprintcontract.BlueprintService, scope PageScope) ([]pagedto.BlueprintOption, error) {
	if reader == nil || scope.ProjectID == "" || scope.SiteID == "" {
		return nil, nil
	}
	list, err := reader.ListVisibleForProject(ctx, scope.ProjectID, "")
	if err != nil {
		return nil, err
	}
	out := make([]pagedto.BlueprintOption, 0, len(list))
	for _, b := range list {
		out = append(out, pagedto.BlueprintOption{ID: b.ID, Name: b.Name})
	}
	return out, nil
}
