package aiservice

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiprompt "go_wp/internal/module/ai/prompt"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

type toolSessionIDKey struct{}
type toolExecutionModeKey struct{}
type toolModelKey struct{}

type toolModelChoice struct {
	Provider, Model string
}

// WithToolModel 将本轮所选供应商和模型注入工具上下文，供创建定时计划时持久化。
func WithToolModel(ctx context.Context, provider, model string) context.Context {
	return context.WithValue(ctx, toolModelKey{}, toolModelChoice{
		Provider: strings.TrimSpace(provider),
		Model:    strings.TrimSpace(model),
	})
}

func toolModelFromContext(ctx context.Context) toolModelChoice {
	if ctx == nil {
		return toolModelChoice{}
	}
	m, _ := ctx.Value(toolModelKey{}).(toolModelChoice)
	return m
}

// AI 工作台执行权限档位（服务端强制校验，前端不可绕过）。
const (
	ExecModeReadOnly  = "readonly"
	ExecModeConfirm   = "confirm"
	ExecModeDraftOnly = "draft_only"
	ExecModeFull      = "full"
)

// NormalizeExecutionMode 归一执行模式；空值或非法值安全回退为默认「预演后确认」。
func NormalizeExecutionMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ExecModeReadOnly:
		return ExecModeReadOnly
	case ExecModeDraftOnly:
		return ExecModeDraftOnly
	case ExecModeFull:
		return ExecModeFull
	default:
		return ExecModeConfirm
	}
}

// WithToolExecutionMode 将执行权限档位注入工具上下文。
func WithToolExecutionMode(ctx context.Context, mode string) context.Context {
	return context.WithValue(ctx, toolExecutionModeKey{}, NormalizeExecutionMode(mode))
}

func toolExecutionModeFromContext(ctx context.Context) string {
	if ctx == nil {
		return ExecModeConfirm
	}
	mode, _ := ctx.Value(toolExecutionModeKey{}).(string)
	return NormalizeExecutionMode(mode)
}

func isRestrictedInDraftOnly(method, cleanPath string) bool {
	if method == http.MethodPatch {
		parts := strings.Split(cleanPath, "/")
		return len(parts) != 5 || parts[1] != "api" || parts[2] != "v1" || parts[3] != "pages" || parts[4] == ""
	}
	if method != http.MethodPost {
		return true
	}
	switch cleanPath {
	case "/api/v1/pages", "/api/v1/discounts/drafts", "/api/v1/discounts/drafts/rename", "/api/v1/purchase/drafts", "/api/v1/purchase/drafts/remark", "/api/v1/mail/drafts", "/api/v1/mail/drafts/subject":
		return false
	}
	parts := strings.Split(strings.TrimPrefix(cleanPath, "/"), "/")
	if len(parts) != 6 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "pages" || parts[3] == "" || parts[4] != "nodes" {
		return true
	}
	switch parts[5] {
	case "insert", "update", "move", "patch":
		return false
	}
	return true
}

// WithToolSessionID 将当前会话 ID 注入上下文，供三元工具签发会话级代调令牌与落盘待确认记录。
func WithToolSessionID(ctx context.Context, sessionID int64) context.Context {
	return context.WithValue(ctx, toolSessionIDKey{}, sessionID)
}

func toolSessionIDFromContext(ctx context.Context) int64 {
	if ctx == nil {
		return 0
	}
	id, _ := ctx.Value(toolSessionIDKey{}).(int64)
	return id
}

// OpenAPIToolProvider 是 AI 助手的工具运行时（discover_capabilities / call_api / get_domain_guide 及内置助手工具）。
type OpenAPIToolProvider struct {
	tokens    ActingAsIssuer
	pending   *PendingActionService
	assistant *Service

	mu     sync.RWMutex
	router http.Handler
	routes []web.APIRoute
}

// LinkAssistant 注入 AI 服务以启用 personal_memory / daily_schedule / reference_search 内置工具。
func (p *OpenAPIToolProvider) LinkAssistant(svc *Service) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.assistant = svc
	p.mu.Unlock()
}

func (p *OpenAPIToolProvider) getAssistant() *Service {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	svc := p.assistant
	p.mu.RUnlock()
	return svc
}

func NewOpenAPIToolProvider(tokens ActingAsIssuer, pending *PendingActionService) *OpenAPIToolProvider {
	p := &OpenAPIToolProvider{tokens: tokens, pending: pending}
	if pending != nil {
		pending.mu.Lock()
		pending.checkOperation = p.checkOperationConfirmation
		pending.mu.Unlock()
	}
	return p
}

func (p *OpenAPIToolProvider) SetRouter(h http.Handler) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.router = h
	p.mu.Unlock()
	if p.pending != nil {
		p.pending.SetRouter(h)
	}
}

// SetRoutes 注入已注册的 Open API 路由元数据，供写前拦截（R07）在调度业务处理器前校验 SupportsDryRun。
func (p *OpenAPIToolProvider) SetRoutes(routes []web.APIRoute) {
	if p == nil {
		return
	}
	cp := append([]web.APIRoute(nil), routes...)
	p.mu.Lock()
	p.routes = cp
	p.mu.Unlock()
}

func (p *OpenAPIToolProvider) lookupRoute(method, cleanPath string) (web.APIRoute, bool) {
	if p == nil {
		return web.APIRoute{}, false
	}
	p.mu.RLock()
	routes := p.routes
	p.mu.RUnlock()
	for _, rt := range routes {
		if !strings.EqualFold(rt.Method, method) {
			continue
		}
		if matchAPIRoutePattern(rt.Pattern, cleanPath) {
			return rt, true
		}
	}
	return web.APIRoute{}, false
}

func matchAPIRoutePattern(pattern, target string) bool {
	if pattern == target {
		return true
	}
	pSegs := strings.Split(strings.Trim(pattern, "/"), "/")
	tSegs := strings.Split(strings.Trim(target, "/"), "/")
	if len(pSegs) != len(tSegs) {
		return false
	}
	for i := range pSegs {
		ps := pSegs[i]
		if (strings.HasPrefix(ps, "{") && strings.HasSuffix(ps, "}")) || strings.HasPrefix(ps, ":") {
			if tSegs[i] == "" {
				return false
			}
			continue
		}
		if ps != tSegs[i] {
			return false
		}
	}
	return true
}

func (p *OpenAPIToolProvider) getRouter() http.Handler {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	h := p.router
	p.mu.RUnlock()
	return h
}

func mustRawJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return json.RawMessage(b)
}

// Specs 按路由提供基础工具及高频操作，避免几十条业务工具定义污染上下文窗口。
func (p *OpenAPIToolProvider) Specs() []aidto.ToolSpec {
	specs := []aidto.ToolSpec{
		{
			Name:        "discover_capabilities",
			Description: "Discover available Open API v1 domains (when domain is omitted) or detailed route schemas & parameters for a specific domain.",
			Parameters: mustRawJSON(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": map[string]any{"type": "string", "description": "Optional domain name, e.g. projects, pages, products, orders, content, media, blocks, navigation, analytics, seo, inventory, purchase, discounts, mail"},
				},
			}),
		},
		{
			Name:        "call_api",
			Description: "Call a platform /api/v1/* endpoint on behalf of the current admin user. GET executes immediately. POST/PATCH/PUT/DELETE follow the active execution mode: confirm runs ?dryRun=true and creates a human-confirmation card; full still requires confirmation for inventory, purchase, discounts and mail, otherwise executes immediately; readonly blocks writes; draft_only blocks publish/destructive actions.",
			Parameters: mustRawJSON(map[string]any{
				"type":     "object",
				"required": []string{"method", "path"},
				"properties": map[string]any{
					"method":    map[string]any{"type": "string", "enum": []string{"GET", "POST", "PATCH", "PUT", "DELETE"}},
					"path":      map[string]any{"type": "string", "description": "Relative Open API path starting with /api/v1/"},
					"projectId": map[string]any{"type": "string", "description": "Optional project UUID scope"},
					"query":     map[string]any{"type": "object", "description": "Optional query parameters"},
					"body":      map[string]any{"type": "object", "description": "Optional JSON request body"},
				},
			}),
		},
		{
			Name:        "get_domain_guide",
			Description: "Read concise operational guide for complex domains such as business, builder_nodes, theme_tokens, sales, customers, traffic.",
			Parameters: mustRawJSON(map[string]any{
				"type":     "object",
				"required": []string{"topic"},
				"properties": map[string]any{
					"topic": map[string]any{"type": "string"},
				},
			}),
		},
	}
	if _, ok := p.lookupRoute(http.MethodPost, "/api/v1/pages"); ok {
		specs = append(specs, aidto.ToolSpec{Name: "create_blank_page", Description: "按指定路径创建空白独立页面草稿，不发布。仅在用户明确要求空白页时使用，唯一工程可省略 projectId。", Parameters: json.RawMessage(`{"type":"object","required":["draftPath"],"additionalProperties":false,"properties":{"draftPath":{"type":"string"},"projectId":{"type":"string"}}}`)})
	}
	if _, ok := p.lookupRoute(http.MethodPost, draftRoute); ok {
		specs = append(specs, draftTool())
	}
	if _, ok := p.lookupRoute(http.MethodPost, priceRoute); ok {
		specs = append(specs, priceTool())
	}
	if _, ok := p.lookupRoute(http.MethodGet, "/api/v1/orders/metrics/daily"); ok {
		specs = append(specs, aidto.ToolSpec{Name: "business_analysis", Description: "按当前工程或站点比较订单、成交数、净销售额与流量。days 为 1–31 个 UTC 自然日（默认近 7 个完整日），endDate 可指定末日。只解释返回指标，访客人日不能当作独立访客。趋势请用 Markdown 表格，首列日期，后续列数字，金额按分转元并在表头标币种。", Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"days":{"type":"integer","minimum":1,"maximum":31},"endDate":{"type":"string","format":"date"}}}`)})
	}
	if _, ok := p.lookupRoute(http.MethodGet, "/api/v1/overview"); ok {
		specs = append(specs, aidto.ToolSpec{Name: "business_overview", Description: "First choice for sales, orders, fulfillment, traffic and customer KPIs. One call returns all permitted metrics in the current project scope. Use only fields whose corresponding Ready flag is true. Money in cents. Dates UTC.", Parameters: mustRawJSON(map[string]any{"type": "object", "properties": map[string]any{"period": map[string]any{"type": "string", "enum": []string{"today", "yesterday", "week", "month", "year"}}}})})
	}
	if p.getAssistant() != nil {
		specs = append(specs,
			referencePageSpec(),
			aidto.ToolSpec{
				Name: "knowledge_search", Description: "按关键词只读检索当前工程共享及本站知识库，引用资料标题、版本和片段编号。未选工程且目标不唯一时请用户先选择工程。",
				Parameters: json.RawMessage(`{"type":"object","required":["query"],"additionalProperties":false,"properties":{"query":{"type":"string","maxLength":160}}}`),
			},
			aidto.ToolSpec{
				Name: "find_admin_pages", Description: "查找当前账号可用的后台页面。可传菜单关键词或路径，不传列出入口。只提供操作指引，不执行任何业务操作。",
				Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"query":{"type":"string","maxLength":80}}}`),
			},
			aidto.ToolSpec{
				Name:        "personal_memory",
				Description: "管理当前用户在当前作用域下的个人记忆（仅自己可见，不可用于授权）。当用户提到个人偏好/习惯、要求记住/更新、查看或删除记忆时自动调用。readonly 模式下禁止 save/delete。",
				Parameters: mustRawJSON(map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"action"},
					"properties": map[string]any{
						"action":   map[string]any{"type": "string", "enum": []string{"list", "save", "delete"}},
						"key":      map[string]any{"type": "string", "description": "记忆名称（save/delete 必填，最多 80 字，禁止包含凭据）"},
						"content":  map[string]any{"type": "string", "description": "记忆内容（save 必填，最多 800 字，禁止包含凭据）"},
						"category": map[string]any{"type": "string", "enum": []string{"preference", "experience", "fact"}},
					},
				}),
			},
			aidto.ToolSpec{
				Name:        "daily_schedule",
				Description: "列出或停止本人当前范围内启用的只读巡检，或创建每日定时汇报（UTC+8 HH:MM）。每周及周一至周五的计划请在工作台自动化巡检中创建。readonly 模式下禁止 create/stop。",
				Parameters: mustRawJSON(map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"action"},
					"properties": map[string]any{
						"action": map[string]any{"type": "string", "enum": []string{"list", "create", "stop"}},
						"time":   map[string]any{"type": "string", "description": "北京时间 HH:MM（create 必填，如 09:00）"},
						"goal":   map[string]any{"type": "string", "description": "只读任务内容（create 必填）"},
						"id":     map[string]any{"type": "string", "description": "计划 UUID（stop 必填）"},
					},
				}),
			},
			aidto.ToolSpec{
				Name:        "reference_search",
				Description: "用户明确要求联网检索时，搜索用户本轮提供的公开关键词（须为原文连续片段）；只能引用实际返回的来源，区分结果、降级与失败。",
				Parameters: mustRawJSON(map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"query"},
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "公开检索词（最多 128 字，禁止敏感信息）"},
					},
				}),
			},
		)
	}
	return specs
}

type overviewKey struct{}
type overviewScope struct {
	Owner         int64
	Project, Site string
}

func WithOverview(ctx context.Context, owner int64, project, site string) context.Context {
	return context.WithValue(ctx, overviewKey{}, overviewScope{owner, strings.TrimSpace(project), strings.TrimSpace(site)})
}

func (p *OpenAPIToolProvider) overview(ctx context.Context, uid int64, args string) (ToolRunResult, error) {
	scope, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || uid <= 0 || scope.Owner != uid {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "No dashboard access"}, nil
	}
	if scope.Site != "" {
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "Site-specific data unavailable in project overview. Do not widen scope."}, nil
	}
	var q struct {
		Period string `json:"period"`
	}
	if json.Unmarshal([]byte(args), &q) != nil {
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError}, nil
	}
	switch q.Period {
	case "":
		q.Period = "today"
	case "today", "yesterday", "week", "month", "year":
	default:
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError}, nil
	}
	raw, e := json.Marshal(callAPIArgs{Method: http.MethodGet, Path: "/api/v1/overview", ProjectID: scope.Project, Query: map[string]any{"period": q.Period}})
	if e != nil {
		return ToolRunResult{}, e
	}
	return p.runCallAPI(ctx, uid, string(raw))
}

func (p *OpenAPIToolProvider) Run(ctx context.Context, userID int64, name, arguments string) (ToolRunResult, error) {
	if op, ok := ctx.Value(operationKey{}).(*operationBinding); ok {
		if op.Scope.OwnerID != userID || toolExecutionModeFromContext(ctx) != ExecModeConfirm || !op.validCall(name, arguments) {
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
		}
		// 预演请求来自用户表单和已核实的目标，不转发模型构造的写入参数。
		raw, err := json.Marshal(callAPIArgs{Method: http.MethodPost, Path: operationPath(op.Kind), ProjectID: op.Scope.ProjectID, Body: op.Body})
		if err != nil {
			return ToolRunResult{}, err
		}
		arguments = string(raw)
	}
	if ctx.Value(browserSessionKey{}) != nil && strings.TrimSpace(name) != "browser_tab" {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden}, nil
	}
	if personalTool(name) {
		return p.runPersonalRead(ctx, userID, name, arguments)
	}
	switch strings.TrimSpace(name) {
	case "browser_tab":
		return p.runBrowserTab(ctx, userID, arguments)
	case "create_blank_page":
		var page struct {
			Project string `json:"projectId"`
			Path    string `json:"draftPath"`
		}
		if json.Unmarshal([]byte(arguments), &page, json.RejectUnknownMembers(true)) != nil || strings.TrimSpace(page.Path) == "" {
			return ToolRunResult{Text: "Missing draftPath", Status: aienums.ToolCallStatusArgsError}, nil
		}
		return p.submitProjectDraft(ctx, userID, page.Project, "/api/v1/pages", map[string]any{
			"draftPath": page.Path, "kind": "home", "contentTargetType": "none",
			"draftDocument": map[string]any{"root": []any{}, "settings": map[string]any{"layout": map[string]any{"mode": "full"}}},
		})
	case "import_product_drafts":
		return p.runDraftTool(ctx, userID, arguments)
	case "batch_product_prices":
		return p.runPriceTool(ctx, userID, arguments)
	case "business_analysis":
		return p.businessAnalysis(ctx, userID, arguments)
	case "business_overview":
		return p.overview(ctx, userID, arguments)
	case "discover_capabilities":
		return p.runDiscover(ctx, userID, arguments)
	case "call_api":
		return p.runCallAPI(ctx, userID, arguments)
	case "get_domain_guide":
		return p.runGuide(arguments)
	case "personal_memory":
		return p.runPersonalMemoryTool(ctx, userID, arguments)
	case "daily_schedule":
		return p.runDailyScheduleTool(ctx, userID, arguments)
	case "reference_page":
		return runReferencePage(ctx, arguments)
	case "knowledge_search":
		return p.runKnowledgeSearch(ctx, userID, arguments)
	case "find_admin_pages":
		return p.runAdminPages(ctx, userID, arguments)
	case "reference_search":
		return p.runReferenceSearchTool(ctx, arguments)
	default:
		return ToolRunResult{
			Text:   fmt.Sprintf("unknown tool: %s", name),
			Status: aienums.ToolCallStatusFailed,
		}, nil
	}
}

func (p *OpenAPIToolProvider) runPersonalMemoryTool(ctx context.Context, uid int64, arguments string) (ToolRunResult, error) {
	svc := p.getAssistant()
	if svc == nil {
		return ToolRunResult{Text: "personal memory unavailable", Status: aienums.ToolCallStatusFailed}, nil
	}
	scope, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || uid <= 0 || scope.Owner != uid {
		return ToolRunResult{Text: "No personal memory access", Status: aienums.ToolCallStatusForbidden}, nil
	}
	k, err := normalizeMemoryScope(uid, scope.Project, scope.Site)
	if err != nil {
		return ToolRunResult{}, err
	}
	if paused, err := svc.m.MemoryPaused(ctx, k); err != nil {
		return ToolRunResult{}, err
	} else if paused {
		return ToolRunResult{Text: "当前范围已暂停自动记忆。", Status: aienums.ToolCallStatusForbidden}, nil
	}
	var args struct {
		Action   string `json:"action"`
		Key      string `json:"key"`
		Content  string `json:"content"`
		Category string `json:"category"`
	}
	if json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)) != nil {
		return ToolRunResult{Text: "invalid personal_memory arguments", Status: aienums.ToolCallStatusArgsError}, nil
	}
	switch strings.ToLower(strings.TrimSpace(args.Action)) {
	case "list":
		rows, err := svc.ListPersonalMemories(ctx, uid, scope.Project, scope.Site, 100)
		if err != nil {
			return ToolRunResult{Text: "读取个人记忆失败", Status: aienums.ToolCallStatusArgsError}, nil
		}
		if len(rows) == 0 {
			return ToolRunResult{Text: "当前范围还没有个人记忆。", Status: aienums.ToolCallStatusOK}, nil
		}
		lines := make([]string, 0, len(rows))
		for _, r := range rows {
			lines = append(lines, fmt.Sprintf("[%s] %s = %s (v%d)", r.Category, r.MemoryKey, r.Content, r.Version))
		}
		return ToolRunResult{Text: WrapUntrustedData("personal_memory", strings.Join(lines, "\n")), Status: aienums.ToolCallStatusOK}, nil
	case "save":
		return p.saveMemoryTool(ctx, svc, uid, scope, args.Category, args.Key, args.Content), nil
	case "delete":
		return p.deleteMemoryTool(ctx, svc, uid, scope, args.Category, args.Key), nil
	default:
		return ToolRunResult{Text: "action must be list, save, or delete", Status: aienums.ToolCallStatusArgsError}, nil
	}
}

func (p *OpenAPIToolProvider) saveMemoryTool(ctx context.Context, svc *Service, uid int64, scope overviewScope, category, key, content string) ToolRunResult {
	if toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return ToolRunResult{Text: "当前为仅查询模式，禁止保存个人记忆。", Status: aienums.ToolCallStatusForbidden}
	}
	if err := svc.SavePersonalMemory(ctx, uid, scope.Project, scope.Site, category, key, content); err != nil {
		return ToolRunResult{Text: "保存记忆失败：请提供合法名称、内容且不要包含敏感凭据。", Status: aienums.ToolCallStatusArgsError}
	}
	return ToolRunResult{Text: "已保存个人记忆：" + strings.TrimSpace(key), Status: aienums.ToolCallStatusOK}
}

func (p *OpenAPIToolProvider) deleteMemoryTool(ctx context.Context, svc *Service, uid int64, scope overviewScope, category, key string) ToolRunResult {
	if toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return ToolRunResult{Text: "当前为仅查询模式，禁止删除个人记忆。", Status: aienums.ToolCallStatusForbidden}
	}
	if err := svc.DeletePersonalMemory(ctx, uid, scope.Project, scope.Site, category, key); err != nil {
		return ToolRunResult{Text: "未找到或无法删除该个人记忆。", Status: aienums.ToolCallStatusArgsError}
	}
	return ToolRunResult{Text: "已删除个人记忆：" + strings.TrimSpace(key), Status: aienums.ToolCallStatusOK}
}

func (p *OpenAPIToolProvider) runDailyScheduleTool(ctx context.Context, uid int64, arguments string) (ToolRunResult, error) {
	svc := p.getAssistant()
	if svc == nil {
		return ToolRunResult{Text: "daily schedule unavailable", Status: aienums.ToolCallStatusFailed}, nil
	}
	scope, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || uid <= 0 || scope.Owner != uid {
		return ToolRunResult{Text: "No schedule access", Status: aienums.ToolCallStatusForbidden}, nil
	}
	var args struct {
		Action string `json:"action"`
		Time   string `json:"time"`
		Goal   string `json:"goal"`
		ID     string `json:"id"`
	}
	if json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)) != nil {
		return ToolRunResult{Text: "invalid daily_schedule arguments", Status: aienums.ToolCallStatusArgsError}, nil
	}
	switch strings.ToLower(strings.TrimSpace(args.Action)) {
	case "list":
		rows, err := svc.ListDailySchedules(ctx, uid, scope.Project, scope.Site)
		if err != nil {
			return ToolRunResult{Text: "读取巡检计划失败", Status: aienums.ToolCallStatusArgsError}, nil
		}
		if len(rows) == 0 {
			return ToolRunResult{Text: "当前范围还没有启用的巡检计划。", Status: aienums.ToolCallStatusOK}, nil
		}
		lines := make([]string, 0, len(rows))
		for _, r := range rows {
			lines = append(lines, fmt.Sprintf("%s UTC+8 · %s · %s · %s (id=%s)", r.NextRun.In(scheduleZone).Format("01-02 15:04"), r.Frequency, r.LastState, r.Goal, r.ID))
		}
		return ToolRunResult{Text: WrapUntrustedData("daily_schedule", strings.Join(lines, "\n")), Status: aienums.ToolCallStatusOK}, nil
	case "create":
		return p.createScheduleTool(ctx, svc, uid, scope, args.Time, args.Goal), nil
	case "stop":
		return p.stopScheduleTool(ctx, svc, uid, scope, args.ID), nil
	default:
		return ToolRunResult{Text: "action must be list, create, or stop", Status: aienums.ToolCallStatusArgsError}, nil
	}
}

func (p *OpenAPIToolProvider) createScheduleTool(ctx context.Context, svc *Service, uid int64, scope overviewScope, clock, goal string) ToolRunResult {
	if toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return ToolRunResult{Text: "当前为仅查询模式，禁止创建每日计划。", Status: aienums.ToolCallStatusForbidden}
	}
	mc := toolModelFromContext(ctx)
	id, err := svc.CreateDailySchedule(ctx, uid, scope.Project, scope.Site, clock, goal, mc.Provider, mc.Model)
	if err != nil {
		return ToolRunResult{Text: "创建每日计划失败：请检查 HH:MM 时间格式和任务内容（不含敏感凭据）。", Status: aienums.ToolCallStatusArgsError}
	}
	return ToolRunResult{Text: "已创建每日只读计划，编号：" + id, Status: aienums.ToolCallStatusOK}
}

func (p *OpenAPIToolProvider) stopScheduleTool(ctx context.Context, svc *Service, uid int64, scope overviewScope, id string) ToolRunResult {
	if toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return ToolRunResult{Text: "当前为仅查询模式，禁止停止每日计划。", Status: aienums.ToolCallStatusForbidden}
	}
	if err := svc.StopDailySchedule(ctx, uid, scope.Project, scope.Site, id); err != nil {
		return ToolRunResult{Text: "未找到或无法停止该计划。", Status: aienums.ToolCallStatusArgsError}
	}
	return ToolRunResult{Text: "已停止每日计划。", Status: aienums.ToolCallStatusOK}
}

func (p *OpenAPIToolProvider) runReferenceSearchTool(ctx context.Context, arguments string) (ToolRunResult, error) {
	svc := p.getAssistant()
	if svc == nil {
		return ToolRunResult{Text: "reference search unavailable", Status: aienums.ToolCallStatusFailed}, nil
	}
	var args struct {
		Query string `json:"query"`
	}
	if json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)) != nil {
		return ToolRunResult{Text: "invalid reference_search arguments", Status: aienums.ToolCallStatusArgsError}, nil
	}
	out, err := svc.SearchPublicReference(ctx, args.Query)
	if err == ErrInvalidParam {
		return ToolRunResult{Text: "检索词需来自本轮原文，最多 128 字，不可包含敏感信息。", Status: aienums.ToolCallStatusArgsError}, nil
	}
	if err != nil {
		return ToolRunResult{Text: "公开检索不可用或没有有效结果，请说明未成功检索并请用户提供资料。", Status: aienums.ToolCallStatusFailed}, nil
	}
	return ToolRunResult{Text: out, Status: aienums.ToolCallStatusOK}, nil
}

func (p *OpenAPIToolProvider) runGuide(arguments string) (ToolRunResult, error) {
	var args struct {
		Topic  string `json:"topic"`
		Domain string `json:"domain"`
	}
	if strings.TrimSpace(arguments) != "" {
		if err := json.Unmarshal([]byte(arguments), &args); err != nil {
			return ToolRunResult{Text: "invalid get_domain_guide JSON arguments: " + err.Error(), Status: aienums.ToolCallStatusArgsError}, nil
		}
	}
	topic := strings.TrimSpace(args.Topic)
	if topic == "" {
		topic = strings.TrimSpace(args.Domain)
	}
	if text, ok := aiprompt.Manual(topic); ok {
		return ToolRunResult{Text: text, Status: aienums.ToolCallStatusOK}, nil
	}
	return ToolRunResult{
		Text:   "Guide topic not found. Available topics:\n" + aiprompt.ManualCatalog(),
		Status: aienums.ToolCallStatusOK,
	}, nil
}

func (p *OpenAPIToolProvider) runDiscover(ctx context.Context, userID int64, arguments string) (ToolRunResult, error) {
	var args struct {
		Domain string `json:"domain"`
	}
	if strings.TrimSpace(arguments) != "" {
		if err := json.Unmarshal([]byte(arguments), &args); err != nil {
			return ToolRunResult{Text: "invalid discover_capabilities JSON arguments: " + err.Error(), Status: aienums.ToolCallStatusArgsError}, nil
		}
	}
	domain := strings.TrimSpace(args.Domain)
	path := "/api/v1/capabilities.json"
	if domain != "" {
		if strings.ContainsAny(domain, "/\\.") {
			return ToolRunResult{Text: "invalid domain name", Status: aienums.ToolCallStatusArgsError}, nil
		}
		path = "/api/v1/openapi/" + url.PathEscape(domain) + ".json"
	}
	code, body, err := p.dispatchInProcess(ctx, userID, "", http.MethodGet, path, nil)
	if err != nil {
		return ToolRunResult{Text: err.Error(), Status: aienums.ToolCallStatusFailed}, nil
	}
	status := aienums.ToolCallStatusOK
	if code == http.StatusForbidden {
		status = aienums.ToolCallStatusForbidden
	} else if code >= 400 {
		status = aienums.ToolCallStatusFailed
	}
	return ToolRunResult{Text: string(body), Status: status}, nil
}

type callAPIArgs struct {
	Method         string         `json:"method"`
	Path           string         `json:"path"`
	ProjectID      string         `json:"projectId"`
	IdempotencyKey string         `json:"idempotencyKey"`
	Query          map[string]any `json:"query"`
	Body           map[string]any `json:"body"`
}

// bindWorkspaceScope 仅承认已注册且实际接收工程范围的路由。站点级读写还需逐条核实
// 业务语义，包括聚合和预演。订单以来源站点过滤，其余站点路由按站点归属过滤。
func (p *OpenAPIToolProvider) bindWorkspaceScope(scope overviewScope, method, route string, args *callAPIArgs, query map[string]any) bool {
	rt, ok := p.lookupRoute(method, route)
	if ok && rt.Meta.ActingAsOnly {
		if rt.Pattern == "/api/v1/orders/metrics/daily" {
			if site, exists := query["sourceSiteId"]; exists && site != scope.Site {
				return false
			}
		}
		if rt.Meta.Domain == "mail" {
			return scope.Project == "" && scope.Site == "" && args.ProjectID == ""
		}
		if scope.Project == "" {
			return false
		}
	}
	if scope.Project == "" {
		return scope.Site == ""
	}
	if args.ProjectID != "" && args.ProjectID != scope.Project {
		return false
	}
	for _, params := range []map[string]any{query, args.Body} {
		for key, val := range params {
			// 与 jsonx 的大小写不敏感绑定保持一致，防止同一字段的其他拼法覆盖已核验的范围。
			key = strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", "")
			if strings.EqualFold(key, "projectId") && val != scope.Project {
				return false
			}
			if scope.Site != "" {
				switch {
				case strings.EqualFold(key, "siteId"), strings.EqualFold(key, "sourceSiteId"):
					if val != scope.Site {
						return false
					}
				case strings.EqualFold(key, "siteIds"), strings.EqualFold(key, "targetSiteIds"), strings.EqualFold(key, "targetSitesPresent"):
					return false
				}
			}
		}
	}
	if !ok {
		return false
	}
	// 详情的工程 ID 来自路径，不能注入 query 代替。主题按 ID 查找并由路由核验工程令牌。
	switch {
	case rt.Pattern == "/api/v1/projects/{id}":
		if route != "/api/v1/projects/"+scope.Project {
			return false
		}
	case rt.Meta.Domain == "projects" && strings.HasPrefix(route, "/api/v1/themes/"):
	case !hasScopeField(rt.Meta.Query, "ProjectID", "form", "projectId") && !hasScopeField(rt.Meta.Req, "ProjectID", "json", "projectId"):
		return false
	}
	args.ProjectID = scope.Project
	query["projectId"] = scope.Project
	if scope.Site == "" {
		return true
	}
	switch method + " " + route {
	case "GET /api/v1/orders", "GET /api/v1/orders/metrics/daily":
		if !hasScopeField(rt.Meta.Query, "SourceSiteID", "form", "sourceSiteId") {
			return false
		}
		query["sourceSiteId"] = scope.Site
	case "GET /api/v1/pages", "GET /api/v1/analytics/summary", "GET /api/v1/navigations":
		if !hasScopeField(rt.Meta.Query, "SiteID", "form", "siteId") {
			return false
		}
		query["siteId"] = scope.Site
	case "POST /api/v1/pages", "POST /api/v1/pages/validate-candidate", "POST /api/v1/navigations", "POST /api/v1/seo/sitemap/sync":
		if !hasScopeField(rt.Meta.Req, "SiteID", "json", "siteId") {
			return false
		}
		if args.Body == nil {
			args.Body = map[string]any{}
		}
		args.Body["projectId"], args.Body["siteId"] = scope.Project, scope.Site
	default:
		return false
	}
	return true
}

func hasScopeField(dto any, name, tag, key string) bool {
	t := reflect.TypeOf(dto)
	if t == nil {
		return false
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	field, ok := t.FieldByName(name)
	if !ok || !field.IsExported() || field.Type.Kind() != reflect.String {
		return false
	}
	value, _, _ := strings.Cut(field.Tag.Get(tag), ",")
	return value == key
}

// 代办只允许路由声明的字段。工程 ID 同时受 bindWorkspaceScope 和令牌校验。
func validBusinessFields(rt web.APIRoute, args callAPIArgs, query map[string]any) bool {
	for key := range query {
		if key == "projectId" && rt.Meta.Domain != "mail" {
			continue
		}
		if !hasBusinessField(rt.Meta.Query, "form", key) {
			return false
		}
	}
	for key := range args.Body {
		if !hasBusinessField(rt.Meta.Req, "json", key) {
			return false
		}
	}
	return true
}

func hasBusinessField(dto any, tag, key string) bool {
	if dto == nil || key == "" || key == "-" {
		return false
	}
	for _, field := range reflect.VisibleFields(reflect.TypeOf(dto)) {
		name, _, _ := strings.Cut(field.Tag.Get(tag), ",")
		if field.IsExported() && name == key {
			return true
		}
	}
	return false
}

func (p *OpenAPIToolProvider) runCallAPI(ctx context.Context, userID int64, arguments string) (ToolRunResult, error) {
	var args callAPIArgs
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return ToolRunResult{Text: "invalid call_api JSON arguments: " + err.Error(), Status: aienums.ToolCallStatusArgsError}, nil
	}
	method := strings.ToUpper(strings.TrimSpace(args.Method))
	rawPath, err := sanitizeOpenAPIPath(args.Path)
	if err != nil {
		return ToolRunResult{Text: err.Error(), Status: aienums.ToolCallStatusArgsError}, nil
	}
	queryMap := mergeQueryMap(rawPath, args.Query, args.ProjectID)
	cleanPath, _, _ := strings.Cut(rawPath, "?")
	// 研究报告必须经过明确选择、字段投影和持久取证记录，才能在历史重放时按原范围重新鉴权。
	if cleanPath == researchRoute {
		selection, _ := ctx.Value(researchSelectionKey{}).(string)
		id, _ := queryMap["id"].(string)
		if method != http.MethodGet || selection == "" || selection != "latest" && selection != id || selection == "latest" && id != "" {
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "请在团队模式中选择历史研究报告。"}, nil
		}
	}
	if cleanPath == draftRoute {
		rows, _ := ctx.Value(draftFileKey{}).([]map[string]string)
		if len(rows) == 0 || method != "POST" {
			return ToolRunResult{Text: "Missing valid CSV", Status: aienums.ToolCallStatusArgsError}, nil
		}
		args.Body = map[string]any{"projectId": args.ProjectID, "rows": rows}
	}
	if method == "POST" && cleanPath == "/api/v1/products" && !productFileMatches(ctx, args.Body) {
		return ToolRunResult{Text: "CSV_MISMATCH: 核对 CSV 格式、重复 SKU、slug 和 defaultPrice，金额按元原样传入。未创建。", Status: aienums.ToolCallStatusArgsError}, nil
	}

	rt, _ := p.lookupRoute(method, cleanPath)
	if rt.Meta.ActingAsOnly {
		if _, ok := ctx.Value(overviewKey{}).(overviewScope); !ok {
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "需要已授权的工作台范围。"}, nil
		}
		if !validBusinessFields(rt, args, queryMap) {
			return ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "参数超出操作允许的字段，请先查看该操作的参数说明。"}, nil
		}
	}
	var selectedSite string
	if scope, ok := ctx.Value(overviewKey{}).(overviewScope); ok {
		if scope.Owner != userID || userID <= 0 || !p.bindWorkspaceScope(scope, method, cleanPath, &args, queryMap) {
			reason := "操作不在当前工程范围内，请检查所选工程。"
			if scope.Site != "" {
				reason = "当前站点范围不支持此操作，请核对目标站点。如需工程级操作，请先切回工程。"
			}
			return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: reason}, nil
		}
		if err := p.getAssistant().ValidateWorkbenchScope(ctx, userID, scope.Project, scope.Site); err != nil {
			if code, ok := facing.StatusOf(err); ok && (code == http.StatusForbidden || code == http.StatusNotFound) {
				return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "当前账号已无法访问所选范围，请重新选择工程或站点。"}, nil
			}
			return ToolRunResult{}, err
		}
		selectedSite = scope.Site
		if rt.Meta.ActingAsOnly && method != http.MethodGet && scope.Project != "" {
			if args.Body == nil {
				args.Body = map[string]any{}
			}
			args.Body["projectId"] = scope.Project
		}
	}

	if method == http.MethodGet {
		if cleanPath == "/api/v1/products" {
			if pid, _ := queryMap["projectId"].(string); strings.TrimSpace(pid) == "" {
				return ToolRunResult{Text: "Project ID required for product list. Use the authorized project ID.", Status: aienums.ToolCallStatusArgsError}, nil
			}
		}
		reqURL := buildURLWithQuery(cleanPath, queryMap, false)
		code, body, derr := p.dispatchInProcess(ctx, userID, args.ProjectID, http.MethodGet, reqURL, nil)
		if derr != nil {
			return ToolRunResult{Text: derr.Error(), Status: aienums.ToolCallStatusFailed}, nil
		}
		if code == http.StatusForbidden {
			return ToolRunResult{Text: fmt.Sprintf("HTTP %d: %s", code, string(body)), Status: aienums.ToolCallStatusForbidden}, nil
		}
		if code >= 400 {
			return ToolRunResult{Text: fmt.Sprintf("HTTP %d: %s", code, string(body)), Status: aienums.ToolCallStatusFailed}, nil
		}
		if code == http.StatusOK {
			if err := p.observeRead(ctx, userID, cleanPath, queryMap, body); err != nil {
				return ToolRunResult{}, err
			}
		}
		if projected, ok := projectList(cleanPath, body); ok {
			return ToolRunResult{Text: projected, Status: aienums.ToolCallStatusOK, projectedList: true}, nil
		}
		return ToolRunResult{Text: string(body), Status: aienums.ToolCallStatusOK}, nil
	}

	switch method {
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
	default:
		return ToolRunResult{Text: "unsupported HTTP method: " + method, Status: aienums.ToolCallStatusArgsError}, nil
	}

	// 执行权限档位拦截（服务端强制生效）。
	execMode := toolExecutionModeFromContext(ctx)
	switch execMode {
	case ExecModeReadOnly:
		return ToolRunResult{
			Text:   fmt.Sprintf("READONLY_MODE: write route %s %s blocked in read-only mode", method, cleanPath),
			Status: aienums.ToolCallStatusForbidden,
		}, nil
	case ExecModeDraftOnly:
		if isRestrictedInDraftOnly(method, cleanPath) {
			return ToolRunResult{
				Text:   fmt.Sprintf("DRAFT_ONLY_MODE: publish/destructive route %s %s blocked in draft-only mode; only draft/preview edits are allowed", method, cleanPath),
				Status: aienums.ToolCallStatusForbidden,
			}, nil
		}
	case ExecModeFull:
		// 内部业务代办及商品草稿文案仅允许预演后确认，完全权限也不自动落地。
		if rt.Meta.ActingAsOnly || rt.Pattern == operationCopy {
			break
		}
		// 完全权限模式：保留路径黑名单（sanitizeOpenAPIPath）与登录管理员自身 RBAC 鉴权，
		// 自动补齐 Idempotency-Key HTTP 请求头，跳过预演与人工确认卡片，直接执行真实写入并把回执交还模型。
		reqURL := buildURLWithQuery(cleanPath, queryMap, false)
		bodyBytes, _ := json.Marshal(nonNilMap(args.Body))
		idemKey := strings.TrimSpace(args.IdempotencyKey)
		if idemKey == "" {
			idemKey = "ai-full-" + uuid.NewString()
		}
		code, respBody, derr := p.dispatchInProcessWithIdem(ctx, userID, args.ProjectID, method, reqURL, bodyBytes, idemKey)
		if derr != nil {
			return ToolRunResult{Text: derr.Error(), Status: aienums.ToolCallStatusFailed}, nil
		}
		if code == http.StatusForbidden {
			return ToolRunResult{Text: fmt.Sprintf("HTTP %d: %s", code, string(bodyOrEmpty(respBody))), Status: aienums.ToolCallStatusForbidden}, nil
		}
		if code >= 400 {
			return ToolRunResult{Text: fmt.Sprintf("HTTP %d: %s", code, string(bodyOrEmpty(respBody))), Status: aienums.ToolCallStatusFailed}, nil
		}
		return ToolRunResult{Text: string(bodyOrEmpty(respBody)), Status: aienums.ToolCallStatusOK}, nil
	}

	// R07 写前拦截红线：调度任何非 GET 请求前，必须匹配已注册 Open API 路由且声明 SupportsDryRun=true。
	// 未注册或未声明安全预演能力的写接口在发往业务处理器前即阻断（业务写处理器调用数为 0）。
	p.mu.RLock()
	hasRoutes := len(p.routes) > 0
	p.mu.RUnlock()
	if hasRoutes {
		rt, found := p.lookupRoute(method, cleanPath)
		if !found {
			return ToolRunResult{
				Text:   fmt.Sprintf("DRYRUN_UNSUPPORTED: unregistered write route %s %s blocked before dispatch", method, cleanPath),
				Status: aienums.ToolCallStatusFailed,
			}, nil
		}
		if !rt.Meta.SupportsDryRun {
			return ToolRunResult{
				Text:   fmt.Sprintf("DRYRUN_UNSUPPORTED: route %s %s does not declare SupportsDryRun=true; blocked before dispatch", method, rt.Pattern),
				Status: aienums.ToolCallStatusFailed,
			}, nil
		}
	}

	// Write interception: NEVER commit without confirmation — always run dryRun=true first.
	dryURL := buildURLWithQuery(cleanPath, queryMap, true)
	bodyBytes, _ := json.Marshal(nonNilMap(args.Body))
	code, respBody, derr := p.dispatchInProcess(ctx, userID, args.ProjectID, method, dryURL, bodyBytes)
	if derr != nil {
		return ToolRunResult{Text: derr.Error(), Status: aienums.ToolCallStatusFailed}, nil
	}
	if code == http.StatusForbidden {
		return ToolRunResult{Text: fmt.Sprintf("dryRun forbidden (HTTP %d): %s", code, string(respBody)), Status: aienums.ToolCallStatusForbidden}, nil
	}
	if code < 200 || code >= 300 {
		return ToolRunResult{Text: fmt.Sprintf("dryRun validation failed (HTTP %d): %s", code, string(respBody)), Status: aienums.ToolCallStatusFailed}, nil
	}
	if p.pending == nil {
		return ToolRunResult{Text: "pending action service unavailable", Status: aienums.ToolCallStatusFailed}, nil
	}

	dryInfo, isDryRunResp := extractDryRunInfo(respBody, method, cleanPath)
	if !isDryRunResp {
		return ToolRunResult{
			Text:   "dryRun rejected: endpoint did not return a valid dryRun=true preview payload",
			Status: aienums.ToolCallStatusFailed,
		}, nil
	}
	// 页面校验失败也可能返回 HTTP 200，不能将其转为待执行的确认卡。
	if diff, ok := dryInfo.DiffPreview.(map[string]any); ok {
		if valid, exists := diff["valid"]; exists && valid != true {
			issues, _ := json.Marshal(diff["issues"])
			return ToolRunResult{Text: "Preview invalid. No action created. Fix these issues before retrying: " + string(issues), Status: aienums.ToolCallStatusArgsError}, nil
		}
	}
	queryBytes, _ := json.Marshal(queryMap)
	dryRaw, _ := json.Marshal(dryInfo)
	saved, serr := p.pending.CreatePending(ctx, PendingCreateInput{
		ProjectID:     args.ProjectID,
		SiteID:        selectedSite,
		SessionID:     toolSessionIDFromContext(ctx),
		UserID:        userID,
		Method:        method,
		Path:          cleanPath,
		QueryJSON:     queryBytes,
		BodyJSON:      bodyBytes,
		DryRunSummary: dryRaw,
	})
	if serr != nil {
		return ToolRunResult{Text: "failed to store pending confirmation: " + serr.Error(), Status: aienums.ToolCallStatusFailed}, nil
	}

	card := actionConfirmCard(saved, dryInfo)
	var preview *aidto.PreviewCardResp
	if strings.HasPrefix(dryInfo.PreviewURL, "/") && !strings.HasPrefix(dryInfo.PreviewURL, "//") {
		preview = &aidto.PreviewCardResp{Title: "Preview", PreviewURL: dryInfo.PreviewURL, Summary: dryInfo.Summary}
	}
	// 明细完整保留在界面卡片与待执行记录，模型仅需状态和数量。
	modelCard := card
	if cleanPath == priceRoute || cleanPath == draftRoute {
		modelCard.DiffPreview = nil
	}
	summaryText, _ := json.Marshal(modelCard)
	return ToolRunResult{
		Text:          "ACTION_PENDING_CONFIRM (do not re-call this write tool; tell the user to click Confirm or Cancel on the card): " + string(summaryText),
		Status:        aienums.ToolCallStatusOK,
		ActionConfirm: &card,
		Preview:       preview,
	}, nil
}

func (p *OpenAPIToolProvider) dispatchInProcess(ctx context.Context, userID int64, projectID, method, reqURL string, body []byte) (int, []byte, error) {
	return p.dispatchInProcessWithIdem(ctx, userID, projectID, method, reqURL, body, "")
}

func (p *OpenAPIToolProvider) dispatchInProcessWithIdem(ctx context.Context, userID int64, projectID, method, reqURL string, body []byte, idempotencyKey string) (int, []byte, error) {
	router := p.getRouter()
	if router == nil || p.tokens == nil {
		return 0, nil, fmt.Errorf("openapi runtime not linked")
	}
	plain, ident, err := p.tokens.IssueActingAs(ctx, userID, strings.TrimSpace(projectID), toolSessionIDFromContext(ctx))
	if err != nil {
		return 0, nil, err
	}
	defer revokeActingAs(ctx, p.tokens, ident, userID)
	var reader *bytes.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+plain)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		idem := strings.TrimSpace(idempotencyKey)
		if idem == "" {
			idem = "ai-idem-" + uuid.NewString()
		}
		req.Header.Set("Idempotency-Key", idem)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}

// aiForbiddenOpenAPIPrefixes 定义 AI 助手不可调用的敏感域路径前缀（黑名单）。
// 仅做纯路径前缀校验，不引入业务模块依赖，保持 AI 助手零业务耦合边界。
var aiForbiddenOpenAPIPrefixes = []string{
	"/api/v1/permissions",
	"/api/v1/roles",
	"/api/v1/tokens",
	"/api/v1/access-tokens",
	"/api/v1/sysconfig",
	"/api/v1/system",
	"/api/v1/settings",
	"/api/v1/auth",
	"/api/v1/admin",
	"/api/v1/payments/settings",
	"/api/v1/payments/channels",
	"/api/v1/payments/keys",
	"/api/v1/payments/secrets",
	"/api/v1/secrets",
}

func sanitizeOpenAPIPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", fmt.Errorf("path is required")
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return "", fmt.Errorf("invalid path")
		}
	}
	if strings.ContainsAny(p, "\\#") || strings.Contains(p, "://") || strings.HasPrefix(p, "//") {
		return "", fmt.Errorf("invalid path")
	}
	rawPathPart, rawQuery, hasQuery := strings.Cut(p, "?")
	lowerRaw := strings.ToLower(rawPathPart)
	if strings.Contains(lowerRaw, "%2e") || strings.Contains(lowerRaw, "%2f") ||
		strings.Contains(lowerRaw, "%5c") || strings.Contains(lowerRaw, "%00") ||
		strings.Contains(rawPathPart, "//") {
		return "", fmt.Errorf("invalid encoded path sequence")
	}

	// 二次解编码检查，防止双重编码（如 %252e%252e / %252f）绕过路径校验。
	cur := rawPathPart
	for pass := 0; pass < 2; pass++ {
		unescaped, err := url.PathUnescape(cur)
		if err != nil {
			return "", fmt.Errorf("invalid path encoding")
		}
		lowerDec := strings.ToLower(unescaped)
		if strings.Contains(lowerDec, "%2e") || strings.Contains(lowerDec, "%2f") ||
			strings.Contains(lowerDec, "%5c") || strings.ContainsAny(unescaped, "\\\x00") {
			return "", fmt.Errorf("invalid path traversal")
		}
		for _, seg := range strings.Split(unescaped, "/") {
			if seg == "." || seg == ".." {
				return "", fmt.Errorf("path traversal is not allowed")
			}
		}
		cur = unescaped
	}

	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid path")
	}
	cleanPath := path.Clean(u.Path)
	if !strings.HasPrefix(cleanPath, "/api/v1/") || cleanPath == "/api/v1/" {
		return "", fmt.Errorf("only /api/v1/ paths are allowed")
	}

	lowerClean := strings.ToLower(cleanPath)
	for _, prefix := range aiForbiddenOpenAPIPrefixes {
		if lowerClean == prefix || strings.HasPrefix(lowerClean, prefix+"/") {
			return "", fmt.Errorf("restricted domain %s is forbidden for AI", prefix)
		}
	}
	if hasQuery && rawQuery != "" {
		return cleanPath + "?" + rawQuery, nil
	}
	return cleanPath, nil
}

func mergeQueryMap(rawPath string, q map[string]any, projectID string) map[string]any {
	out := map[string]any{}
	if _, rawQ, ok := strings.Cut(rawPath, "?"); ok {
		if parsed, err := url.ParseQuery(rawQ); err == nil {
			for k, vals := range parsed {
				if len(vals) > 0 && !strings.EqualFold(k, "dryRun") {
					out[k] = vals[0]
				}
			}
		}
	}
	for k, v := range q {
		if !strings.EqualFold(k, "dryRun") {
			out[k] = v
		}
	}
	if pid := strings.TrimSpace(projectID); pid != "" {
		if _, exists := out["projectId"]; !exists {
			out["projectId"] = pid
		}
	}
	return out
}

func buildURLWithQuery(path string, q map[string]any, forceDryRun bool) string {
	vals := url.Values{}
	for k, v := range q {
		vals.Set(k, stringifyScalar(v))
	}
	if forceDryRun {
		vals.Set("dryRun", "true")
	}
	if enc := vals.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

type parsedDryRunInfo struct {
	DryRun           bool     `json:"dryRun"`
	Summary          string   `json:"summary"`
	WouldAffectCount int      `json:"wouldAffectCount"`
	Warnings         []string `json:"warnings,omitempty"`
	DiffPreview      any      `json:"diffPreview,omitempty"`
	PreviewURL       string   `json:"previewUrl,omitempty"`
}

func extractDryRunInfo(raw []byte, method, path string) (parsedDryRunInfo, bool) {
	var envelope struct {
		Data parsedDryRunInfo `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return parsedDryRunInfo{}, false
	}
	info := envelope.Data
	if !info.DryRun {
		return parsedDryRunInfo{}, false
	}
	if strings.TrimSpace(info.Summary) == "" {
		info.Summary = fmt.Sprintf("%s %s", method, path)
	}
	if info.WouldAffectCount <= 0 {
		info.WouldAffectCount = 1
	}
	return info, true
}

func nonNilMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func bodyOrEmpty(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

func stringifyScalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// 工作台只有一个可访问工程时，草稿工具内部完成目标解析，避免把工程列表传回模型。
func (p *OpenAPIToolProvider) submitProjectDraft(ctx context.Context, uid int64, project, route string, body map[string]any) (ToolRunResult, error) {
	scope, ok := ctx.Value(overviewKey{}).(overviewScope)
	if !ok || scope.Owner != uid || (scope.Site != "" && route != "/api/v1/pages") || uid <= 0 || toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return ToolRunResult{Text: "Draft creation outside writable project scope.", Status: aienums.ToolCallStatusForbidden}, nil
	}
	if project == "" {
		project = scope.Project
	}
	if project == "" {
		code, raw, err := p.dispatchInProcess(ctx, uid, "", http.MethodGet, "/api/v1/projects", nil)
		var projects struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err != nil || code != http.StatusOK || json.Unmarshal(raw, &projects) != nil || len(projects.Data) != 1 || projects.Data[0].ID == "" {
			return ToolRunResult{Text: "无法唯一确定目标，请选择工程后再创建。", Status: aienums.ToolCallStatusArgsError}, nil
		}
		project = projects.Data[0].ID
	}
	body["projectId"] = project
	raw, err := json.Marshal(callAPIArgs{Method: http.MethodPost, Path: route, ProjectID: project, Body: body})
	if err != nil {
		return ToolRunResult{}, err
	}
	return p.runCallAPI(ctx, uid, string(raw))
}
