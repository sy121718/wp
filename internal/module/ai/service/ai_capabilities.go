package aiservice

import (
	"context"
	"net/http"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
)

type WorkbenchCapabilities struct {
	Query                 aidto.CapabilityQuery
	ProjectName, SiteName string
	Domains               []mw.OpenAPIDomain
	Actions               []WorkbenchCapability
	Pages                 []AuthorizedAdminPage
	Counts                CapabilityCounts
}

type CapabilityCounts struct {
	Total, Read, Confirm, Scope, Unsupported, Report int
}

type WorkbenchCapability struct {
	Summary, Availability, RequiredScope string
	NeedsCSV                             bool
}

// 每次只读取当前标签需要的数据，发现端点与真正执行共用本人短期令牌和权限检查。
func (s *Service) WorkbenchCapabilities(ctx context.Context, uid int64, q *aidto.CapabilityQuery, p *OpenAPIToolProvider) (*WorkbenchCapabilities, error) {
	scope, err := s.workbenchScope(ctx, uid, q.ProjectID, q.SiteID, true)
	if err != nil {
		return nil, err
	}
	out := &WorkbenchCapabilities{Query: *q, ProjectName: scope.name, SiteName: scope.siteName()}
	out.Query.ProjectID, out.Query.SiteID = scope.project, scope.site
	out.Query.Search = strings.TrimSpace(q.Search)

	if q.Panel == "pages" {
		out.Pages, err = s.authorizedAdminPages(ctx, uid, out.Query.Search)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	if p == nil {
		return nil, ErrSessionChatUnavailable
	}
	domain := strings.TrimSpace(q.Domain)
	out.Query.Domain = domain
	if strings.Trim(domain, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
		return nil, ErrInvalidParam
	}
	args, err := json.Marshal(map[string]string{"domain": domain})
	if err != nil {
		return nil, err
	}
	result, err := p.runDiscover(ctx, uid, string(args))
	if err != nil {
		return nil, err
	}
	var data struct {
		Code int `json:"code"`
		Data struct {
			Domains []mw.OpenAPIDomain `json:"domains"`
		} `json:"data"`
		Domain    string               `json:"domain"`
		Endpoints []mw.OpenAPIEndpoint `json:"endpoints"`
	}
	if result.Status == aienums.ToolCallStatusForbidden {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	if err = json.Unmarshal([]byte(result.Text), &data); err != nil {
		return nil, ErrSessionChatUnavailable
	}
	if result.Status != aienums.ToolCallStatusOK {
		if data.Code == http.StatusNotFound {
			return nil, enums.Err(enums.ErrNotFound)
		}
		return nil, ErrSessionChatUnavailable
	}
	if domain == "" {
		if data.Code != http.StatusOK || data.Data.Domains == nil {
			return nil, ErrSessionChatUnavailable
		}
		out.Domains = data.Data.Domains
		for _, d := range out.Domains {
			out.Counts.Total += d.Count
		}
		return out, nil
	}
	if data.Domain != domain || data.Endpoints == nil {
		return nil, ErrSessionChatUnavailable
	}
	current := overviewScope{Owner: uid, Project: scope.project, Site: scope.site}
	search := strings.ToLower(out.Query.Search)
	for _, ep := range data.Endpoints {
		clean, err := sanitizeOpenAPIPath(ep.Path)
		if err != nil || strings.TrimSpace(ep.Summary) == "" {
			continue
		}
		if clean == "/api/v1/projects/{id}" && scope.project != "" {
			clean = "/api/v1/projects/" + scope.project
		}
		entry := p.classifyCapability(current, ep, clean)
		// 统计完整授权分类，搜索和状态筛选只缩小明细，不改变盘点基数。
		out.Counts.Total++
		switch entry.Availability {
		case "read":
			out.Counts.Read++
		case "confirm":
			out.Counts.Confirm++
		case "scope":
			out.Counts.Scope++
		case "report":
			out.Counts.Report++
		case "unsupported":
			out.Counts.Unsupported++
		}
		if q.Availability != "" && q.Availability != entry.Availability || !strings.Contains(strings.ToLower(ep.Summary), search) {
			continue
		}
		out.Actions = append(out.Actions, entry)
	}
	return out, nil
}

// 盘点以预演确认模式为准，权限来自发现端点，范围和预演能力按 call_api 实际接线判定。
// 这里只校验静态条件，不代填业务参数、分派调用或替用户切换操作范围。
func (p *OpenAPIToolProvider) classifyCapability(current overviewScope, ep mw.OpenAPIEndpoint, route string) WorkbenchCapability {
	entry := WorkbenchCapability{Summary: ep.Summary, Availability: "unsupported"}
	rt, ok := p.lookupRoute(ep.Method, route)
	if !ok {
		return entry
	}
	if !p.bindWorkspaceScope(current, ep.Method, route, &callAPIArgs{}, map[string]any{}) {
		entry.Availability = "scope"
		switch {
		case rt.Meta.ActingAsOnly && rt.Meta.Domain == "mail":
			entry.RequiredScope = "global"
		case current.Project == "" && rt.Meta.ActingAsOnly:
			entry.RequiredScope = "project"
		case current.Site != "" && p.bindWorkspaceScope(overviewScope{Owner: current.Owner, Project: current.Project}, ep.Method, route, &callAPIArgs{}, map[string]any{}):
			entry.RequiredScope = "project"
		}
		return entry
	}
	switch ep.Method {
	case http.MethodGet:
		entry.Availability = "read"
		if route == researchRoute {
			entry.Availability = "report"
		}
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		if rt.Meta.SupportsDryRun && ep.SupportsDryRun {
			entry.Availability = "confirm"
			entry.NeedsCSV = route == draftRoute
		}
	}
	return entry
}
