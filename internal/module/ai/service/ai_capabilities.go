package aiservice

import (
	"context"
	"net/http"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
)

type WorkbenchCapabilities struct {
	Query                 aidto.CapabilityQuery
	ProjectName, SiteName string
	Domains               []mw.OpenAPIDomain
	Actions               []WorkbenchCapability
	Pages                 []AuthorizedAdminPage
}

type WorkbenchCapability struct {
	Summary                                string
	ReadOnly, SupportsDryRun, ScopeAllowed bool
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
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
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
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	if err = json.Unmarshal([]byte(result.Text), &data); err != nil {
		return nil, ErrSessionChatUnavailable
	}
	if result.Status != aienums.ToolCallStatusOK {
		if data.Code == http.StatusNotFound {
			return nil, facing.WithStatus(facing.New(enums.ErrNotFound), http.StatusNotFound)
		}
		return nil, ErrSessionChatUnavailable
	}
	if domain == "" {
		if data.Code != http.StatusOK || data.Data.Domains == nil {
			return nil, ErrSessionChatUnavailable
		}
		out.Domains = data.Data.Domains
		return out, nil
	}
	if data.Domain != domain || data.Endpoints == nil {
		return nil, ErrSessionChatUnavailable
	}
	current := overviewScope{Owner: uid, Project: scope.project, Site: scope.site}
	for _, ep := range data.Endpoints {
		clean, err := sanitizeOpenAPIPath(ep.Path)
		if err != nil || strings.TrimSpace(ep.Summary) == "" {
			continue
		}
		if clean == "/api/v1/projects/{id}" && scope.project != "" {
			clean = "/api/v1/projects/" + scope.project
		}
		fits := p.bindWorkspaceScope(current, ep.Method, clean, &callAPIArgs{}, map[string]any{})
		out.Actions = append(out.Actions, WorkbenchCapability{Summary: ep.Summary, ReadOnly: ep.Method == http.MethodGet, SupportsDryRun: ep.SupportsDryRun, ScopeAllowed: fits})
	}
	return out, nil
}
