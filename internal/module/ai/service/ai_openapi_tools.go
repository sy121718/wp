package aiservice

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiprompt "go_wp/internal/module/ai/prompt"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	"github.com/google/uuid"
)

type toolSessionIDKey struct{}
type toolExecutionModeKey struct{}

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
	if method == http.MethodDelete {
		return true
	}
	lower := strings.ToLower(cleanPath)
	for _, seg := range []string{"/publish", "/unpublish", "/delete", "/cancel", "/refund", "/ship", "/revoke", "/purge"} {
		if strings.Contains(lower, seg) {
			return true
		}
	}
	return false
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

// OpenAPIToolProvider 是 AI 助手的三元工具运行时（discover_capabilities / call_api / get_domain_guide）。
type OpenAPIToolProvider struct {
	tokens  ActingAsIssuer
	pending *PendingActionService

	mu     sync.RWMutex
	router http.Handler
	routes []web.APIRoute
}

func NewOpenAPIToolProvider(tokens ActingAsIssuer, pending *PendingActionService) *OpenAPIToolProvider {
	return &OpenAPIToolProvider{tokens: tokens, pending: pending}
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

// Specs 只向模型暴露 3 个精简元工具，避免几十条业务工具定义污染上下文窗口。
func (p *OpenAPIToolProvider) Specs() []aidto.ToolSpec {
	return []aidto.ToolSpec{
		{
			Name:        "discover_capabilities",
			Description: "Discover available Open API v1 domains (when domain is omitted) or detailed route schemas & parameters for a specific domain.",
			Parameters: mustRawJSON(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": map[string]any{"type": "string", "description": "Optional domain name, e.g. projects, pages, products, orders, content, media, blocks, navigation, analytics, seo"},
				},
			}),
		},
		{
			Name:        "call_api",
			Description: "Call a platform /api/v1/* endpoint on behalf of the current admin user. GET executes immediately. POST/PATCH/PUT/DELETE follow the active execution mode: confirm runs ?dryRun=true and creates a human-confirmation card; full executes the write immediately without approval; readonly blocks writes; draft_only blocks publish/destructive actions.",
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
			Description: "Read concise operational guide for complex domains such as builder_nodes, theme_tokens, sales, customers, traffic.",
			Parameters: mustRawJSON(map[string]any{
				"type":     "object",
				"required": []string{"topic"},
				"properties": map[string]any{
					"topic": map[string]any{"type": "string"},
				},
			}),
		},
	}
}

func (p *OpenAPIToolProvider) Run(ctx context.Context, userID int64, name, arguments string) (ToolRunResult, error) {
	switch strings.TrimSpace(name) {
	case "discover_capabilities":
		return p.runDiscover(ctx, userID, arguments)
	case "call_api":
		return p.runCallAPI(ctx, userID, arguments)
	case "get_domain_guide":
		return p.runGuide(arguments)
	default:
		return ToolRunResult{
			Text:   fmt.Sprintf("unknown tool: %s", name),
			Status: aienums.ToolCallStatusFailed,
		}, nil
	}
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

	if method == http.MethodGet {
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
	queryBytes, _ := json.Marshal(queryMap)
	dryRaw, _ := json.Marshal(dryInfo)
	saved, serr := p.pending.CreatePending(ctx, PendingCreateInput{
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

	expiresAt := ""
	if saved.ExpiresAt != nil {
		expiresAt = saved.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	card := &aidto.ActionConfirmCardResp{
		ActionID:         saved.ActionUID,
		Method:           saved.Method,
		Path:             saved.Path,
		Summary:          dryInfo.Summary,
		WouldAffectCount: dryInfo.WouldAffectCount,
		Warnings:         dryInfo.Warnings,
		DiffPreview:      dryInfo.DiffPreview,
		PreviewURL:       dryInfo.PreviewURL,
		ExpiresAt:        expiresAt,
	}
	var preview *aidto.PreviewCardResp
	if strings.HasPrefix(dryInfo.PreviewURL, "/") && !strings.HasPrefix(dryInfo.PreviewURL, "//") {
		preview = &aidto.PreviewCardResp{Title: "Preview", PreviewURL: dryInfo.PreviewURL, Summary: dryInfo.Summary}
	}
	summaryText, _ := json.Marshal(card)
	return ToolRunResult{
		Text:          "ACTION_PENDING_CONFIRM (do not re-call this write tool; tell the user to click Confirm or Cancel on the card): " + string(summaryText),
		Status:        aienums.ToolCallStatusOK,
		ActionConfirm: card,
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
