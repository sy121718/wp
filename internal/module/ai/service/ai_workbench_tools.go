package aiservice

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	admincontract "go_wp/internal/module/admin/contract"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/safepath"
)

// 检索请求只接收关键词。工程、站点及操作人只能来自当前轮经校验的服务端上下文。
func (p *OpenAPIToolProvider) runKnowledgeSearch(ctx context.Context, uid int64, arguments string) (ToolRunResult, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)); err != nil || strings.TrimSpace(args.Query) == "" || utf8.RuneCountInString(args.Query) > 160 {
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "请提供不超过 160 字的检索关键词。"}, nil
	}
	s := p.getAssistant()
	current, ok := ctx.Value(overviewKey{}).(overviewScope)
	if s == nil || !ok || uid <= 0 || uid != current.Owner {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
	}
	scope, err := s.workbenchScope(ctx, uid, current.Project, current.Site, false)
	if err != nil {
		if status, ok := facing.StatusOf(err); ok && (status == http.StatusForbidden || status == http.StatusNotFound) {
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
		}
		return ToolRunResult{}, err
	}
	if !scope.Chat || !scope.ReadKnowledge || !scope.ListProjects {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
	}
	if scope.project == "" {
		if len(scope.projects) != 1 {
			return ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "请用户先选择要检索的工程。"}, nil
		}
		scope.project = scope.projects[0].ID
	}
	text, sources, err := s.searchKnowledge(ctx, scope, args.Query)
	if err != nil {
		return ToolRunResult{}, err
	}
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: text, noData: len(sources) == 0, skillSources: sources}, nil
}

func (s *Service) searchKnowledge(ctx context.Context, scope workbenchScope, query string) (string, []skillSource, error) {
	if s.pages.Context == nil || scope.project == "" || !scope.ReadKnowledge {
		return "", nil, ErrSessionChatUnavailable
	}
	const maxHits = 5
	hits, err := s.pages.Context.SearchKnowledge(ctx, scope.project, scope.site, strings.TrimSpace(query), maxHits)
	if err != nil {
		return "", nil, err
	}
	var result strings.Builder
	var sources []skillSource
	for _, h := range hits[:min(len(hits), maxHits)] {
		if h.SiteID != "" && h.SiteID != scope.site {
			return "", nil, fmt.Errorf("知识检索返回了作用域外的记录")
		}
		if strings.TrimSpace(h.Title) != "" && strings.TrimSpace(h.Snippet) != "" {
			sources = append(sources, skillSource{Title: RedactSensitiveText(fmt.Sprintf("%.120s · v%d · #%d", h.Title, h.VersionNo, h.ChunkNo)), Excerpt: RedactSensitiveText(fmt.Sprintf("%.600s", h.Snippet))})
		}
		fmt.Fprintf(&result, "《%.120s》 来源 %.80s / %.100s 版本 %d 片段 %d\n%.600s\n", h.Title, h.SourceType, h.DocKey, h.VersionNo, h.ChunkNo, h.Snippet)
	}
	if result.Len() == 0 {
		return "当前范围内没有命中的知识片段。", nil, nil
	}
	return WrapUntrustedData("knowledge_search", result.String()), sources, nil
}

// 仅从当前账号可见的导航树发现后台页面。外链、占位元素和按钮没有可供助手代调的地址。
func (p *OpenAPIToolProvider) runAdminPages(ctx context.Context, uid int64, arguments string) (ToolRunResult, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)); err != nil || utf8.RuneCountInString(args.Query) > 80 {
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError}, nil
	}
	s := p.getAssistant()
	current, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || uid <= 0 || uid != current.Owner || s == nil || s.pages.Navigation == nil || s.pages.CanAccess == nil || s.pages.Access == nil {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
	}
	if err := s.ValidateWorkbenchScope(ctx, uid, current.Project, current.Site); err != nil {
		if code, ok := facing.StatusOf(err); ok && (code == http.StatusForbidden || code == http.StatusNotFound) {
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
		}
		return ToolRunResult{}, err
	}
	pages, err := s.authorizedAdminPages(ctx, uid, args.Query)
	if err != nil {
		return ToolRunResult{}, err
	}
	var out strings.Builder
	for _, page := range pages {
		fmt.Fprintf(&out, "%s %s\n", page.Title, page.Path)
	}
	if out.Len() == 0 {
		return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: "当前账号没有匹配的可见入口。"}, nil
	}
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: "仅提供页面导航，未执行任何操作。\n" + WrapUntrustedData("admin_navigation", out.String())}, nil
}

type AuthorizedAdminPage struct {
	Title, Path string
}

// 与后台导航共用当前账号的权限树，只接受能直接访问的本地静态页面路径。
func (s *Service) authorizedAdminPages(ctx context.Context, uid int64, query string) ([]AuthorizedAdminPage, error) {
	if s.pages.Navigation == nil || s.pages.CanAccess == nil {
		return nil, ErrSessionChatUnavailable
	}
	var deniedErr error
	tree, err := s.pages.Navigation.BuildAuthorizedTree(ctx, func(path, method string) bool {
		if deniedErr != nil {
			return false
		}
		var allowed bool
		allowed, deniedErr = s.pages.CanAccess(ctx, uid, path, method)
		return allowed && deniedErr == nil
	})
	if err != nil {
		return nil, err
	}
	if deniedErr != nil {
		return nil, deniedErr
	}

	query = strings.ToLower(strings.TrimSpace(query))
	var pages []AuthorizedAdminPage
	var walk func([]admincontract.MenuTreeNode, string)
	walk = func(nodes []admincontract.MenuTreeNode, parent string) {
		for _, item := range nodes {
			if item.IsHidden != 0 || item.ExternalURL != "" {
				continue
			}
			title := strings.TrimSpace(parent + " " + item.Title)
			route := item.Path
			if item.Method == http.MethodGet && !item.Placeholder && (route == "/admin" || strings.HasPrefix(route, "/admin/")) &&
				safepath.IsSameOriginPath(route) && path.Clean(route) == route && !strings.ContainsAny(route, "%?#{}: *") &&
				strings.Contains(strings.ToLower(title+" "+route), query) {
				pages = append(pages, AuthorizedAdminPage{Title: title, Path: route})
			}
			walk(item.Children, title)
		}
	}
	walk(tree, "")
	return pages, nil
}
