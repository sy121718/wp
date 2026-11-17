package aihttp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	"go_wp/pkg/response"
)

const (
	mcpProtocolVersion = "2024-11-05"

	mcpServerName = "go_wp"

	mcpServerVersion = "1.0"

	mcpMaxBodyBytes = 1 << 20
)

const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	rpcInternalError  = -32603
)

// AccountAuthorizer 判断某个账号对某权限点是否被授权。
type AccountAuthorizer func(ctx context.Context, userID int64, perm string) (bool, error)

const mcpEnabledTTL = 5 * time.Second

// McpEndpoint 是外部 MCP 端点：按访问令牌鉴权后执行已登记的工具。
type McpEndpoint struct {
	tokens    *aiservice.AccessTokenService
	registry  *mcp.Registry
	recorder  *aiservice.ToolCallRecorder
	authorize AccountAuthorizer
	config    sysconfigcontract.ConfigReader

	enabledMu    sync.Mutex
	enabledValue bool
	enabledUntil time.Time
}

// NewMcpEndpoint 构造外部 MCP 端点：授权闭包与配置读取都是构造型依赖。
//
// 授权闭包必须与站内工具 Runner 用的是同一个值；传 nil 表示一律拒绝。
func NewMcpEndpoint(tokens *aiservice.AccessTokenService, registry *mcp.Registry,
	recorder *aiservice.ToolCallRecorder, authorize AccountAuthorizer,
	config sysconfigcontract.ConfigReader) *McpEndpoint {
	return &McpEndpoint{
		tokens: tokens, registry: registry, recorder: recorder,
		authorize: authorize, config: config,
	}
}

func (e *McpEndpoint) enabled(ctx context.Context) bool {
	if e.config == nil {
		return false
	}
	e.enabledMu.Lock()
	defer e.enabledMu.Unlock()
	if time.Now().Before(e.enabledUntil) {
		return e.enabledValue
	}
	on := false
	if g, err := e.config.GetGroup(ctx, sysconfigcontract.GroupAI); err == nil && g != nil {
		if v, ok := g.Data[sysconfigcontract.KeyMCPEnabled].(bool); ok {
			on = v
		}
	}
	e.enabledValue, e.enabledUntil = on, time.Now().Add(mcpEnabledTTL)
	return on
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Handle 接收 JSON-RPC 报文并在鉴权通过后分发到登记的工具。
func (e *McpEndpoint) Handle(c *gin.Context) {
	if !e.enabled(c.Request.Context()) {
		c.Status(http.StatusNotFound)
		return
	}
	identity, ok := e.accept(c)
	if !ok {
		return
	}
	e.serveRPC(c, identity)
}

// accept 完成访问令牌鉴权与工具注册表检查；失败时已写出对应出口。
func (e *McpEndpoint) accept(c *gin.Context) (*aiservice.TokenIdentity, bool) {
	identity, err := e.authenticate(c)
	if err != nil {
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, gin.H{"error": response.MsgText(c, facing.Msg{Key: aienums.MsgMcpTokenInvalid, Fallback: "访问令牌无效"})})
		return nil, false
	}
	if e.registry == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": response.MsgText(c, facing.Msg{Key: aienums.MsgMcpToolRunFailed, Fallback: "工具执行失败"})})
		return identity, false
	}
	return identity, true
}

// serveRPC 读取受大小限制的 JSON-RPC 报文并分发到对应方法。
func (e *McpEndpoint) serveRPC(c *gin.Context, identity *aiservice.TokenIdentity) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpMaxBodyBytes)
	req, err := binding.ParseJSON[rpcRequest](c)
	if err != nil {
		writeRPCError(c, nil, rpcParseError, "请求不是合法的 JSON-RPC 报文")
		return
	}
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		writeRPCError(c, req.ID, rpcInvalidRequest, "缺少 jsonrpc=2.0 或 method")
		return
	}

	notification := len(req.ID) == 0

	switch req.Method {
	case "initialize":
		writeRPCResult(c, req.ID, gin.H{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    gin.H{"tools": gin.H{"listChanged": false}},
			"serverInfo":      gin.H{"name": mcpServerName, "version": mcpServerVersion},
		})
	case "notifications/initialized", "notifications/cancelled":
		c.Status(http.StatusAccepted)
	case "ping":
		writeRPCResult(c, req.ID, gin.H{})
	case "tools/list":
		writeRPCResult(c, req.ID, gin.H{"tools": e.toolsFor(c.Request.Context(), identity)})
	case "tools/call":
		e.callTool(c, *req, identity)
	default:
		if notification {
			c.Status(http.StatusAccepted)
			return
		}
		writeRPCError(c, req.ID, rpcMethodNotFound, "不支持的方法："+req.Method)
	}
}

func (e *McpEndpoint) authenticate(c *gin.Context) (*aiservice.TokenIdentity, error) {
	if e.tokens == nil {
		return nil, aienums.Err(aienums.ErrTokenInvalid)
	}
	raw := strings.TrimSpace(c.GetHeader("Authorization"))

	const scheme = "bearer "
	if len(raw) < len(scheme) || !strings.EqualFold(raw[:len(scheme)], scheme) {
		return nil, aienums.Err(aienums.ErrTokenInvalid)
	}
	return e.tokens.Verify(c.Request.Context(), strings.TrimSpace(raw[len(scheme):]))
}

func (e *McpEndpoint) toolsFor(ctx context.Context, id *aiservice.TokenIdentity) []gin.H {
	out := make([]gin.H, 0, 8)
	for _, t := range e.registry.List() {
		if !e.allowed(ctx, id, t.Permission()) {
			continue
		}
		schema, err := t.SchemaJSON()
		if err != nil {
			logger.Scene("ai").With("tool", t.Name()).Error(err, "工具 schema 序列化失败，已跳过")
			continue
		}
		out = append(out, gin.H{
			"name":        t.Name(),
			"description": t.Description(),
			"inputSchema": json.RawMessage(schema),
		})
	}
	return out
}

func (e *McpEndpoint) allowed(ctx context.Context, id *aiservice.TokenIdentity, perm string) bool {
	if id == nil || perm == "" {
		return false
	}
	if !id.HasScope(string(perm)) {
		return false
	}
	if e.authorize == nil {
		return false
	}
	ok, err := e.authorize(ctx, id.UserID, perm)
	if err != nil {
		logger.Scene("ai").With("user", id.UserID).With("perm", string(perm)).Error(err, "MCP 工具权限判定失败")
		return false
	}
	return ok
}

func (e *McpEndpoint) callTool(c *gin.Context, req rpcRequest, id *aiservice.TokenIdentity) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		writeRPCError(c, req.ID, rpcInvalidParams, "params 不是合法对象")
		return
	}
	tool, ok := e.registry.Lookup(strings.TrimSpace(params.Name))
	if !ok || !e.allowed(c.Request.Context(), id, tool.Permission()) {
		writeRPCError(c, req.ID, rpcInvalidParams, "工具不存在或当前凭证无权调用")
		return
	}

	start := time.Now()
	res, err := e.registry.Invoke(c.Request.Context(), tool.Name(), params.Arguments)
	e.record(c.Request.Context(), id, tool, params.Arguments, res.Text, err, time.Since(start))

	if err != nil {
		var argsErr *mcp.ArgsError
		text := response.MsgText(c, facing.Msg{Key: aienums.MsgMcpToolRunFailed, Fallback: "工具执行失败"})
		if errors.As(err, &argsErr) {
			text = argsErr.Msg
		}
		writeRPCResult(c, req.ID, gin.H{
			"content": []gin.H{{"type": "text", "text": text}},
			"isError": true,
		})
		return
	}
	writeRPCResult(c, req.ID, gin.H{
		"content": []gin.H{{"type": "text", "text": res.Text}},
		"isError": false,
	})
}

func (e *McpEndpoint) record(ctx context.Context, id *aiservice.TokenIdentity, tool mcp.Tool, args json.RawMessage, text string, err error, latency time.Duration) {
	if e.recorder == nil {
		return
	}
	status := aienums.ToolCallStatusOK
	if err != nil {
		var argsErr *mcp.ArgsError
		switch {
		case errors.As(err, &argsErr):
			status = aienums.ToolCallStatusArgsError
		default:
			status = aienums.ToolCallStatusFailed
		}
	}

	e.recorder.Record(ctx, &aimodel.AIToolCallLogEntity{
		SessionID:        0,
		UserID:           id.UserID,
		ToolName:         tool.Name(),
		ArgumentsSummary: aiservice.SummarizeForLog(string(args)),
		ResultSummary:    aiservice.SummarizeForLog(text),
		ResultLen:        int64(len([]rune(text))),
		Status:           string(status),
		ErrorKey:         aiservice.ToolErrorKeyOf(status),
		LatencyMs:        latency.Milliseconds(),
	})
}

func writeRPCResult(c *gin.Context, id json.RawMessage, result any) {
	c.JSON(http.StatusOK, gin.H{"jsonrpc": "2.0", "id": rawID(id), "result": result})
}

func writeRPCError(c *gin.Context, id json.RawMessage, code int, message string) {
	c.JSON(http.StatusOK, gin.H{"jsonrpc": "2.0", "id": rawID(id), "error": rpcError{Code: code, Message: message}})
}

func rawID(id json.RawMessage) any {
	if len(id) == 0 {
		return nil
	}
	return json.RawMessage(id)
}

type toolProvider struct {
	runner *mcp.Runner
}

func (p *toolProvider) Specs() []aidto.ToolSpec {
	tools := p.runner.Tools()
	if len(tools) == 0 {
		return nil
	}
	out := make([]aidto.ToolSpec, 0, len(tools))
	for _, t := range tools {
		raw, err := t.SchemaJSON()
		if err != nil {
			logger.Scene("ai").With("tool", t.Name()).Error(err, "工具 schema 序列化失败，本轮不暴露该工具")
			continue
		}
		out = append(out, aidto.ToolSpec{Name: t.Name(), Description: t.Description(), Parameters: raw})
	}
	return out
}

func (p *toolProvider) Run(ctx context.Context, userID int64, name, arguments string) (aiservice.ToolRunResult, error) {
	res, err := p.runner.Run(ctx, userID, name, arguments)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return aiservice.ToolRunResult{}, ctxErr
		}
		text, status := failureText(name, err)
		return aiservice.ToolRunResult{Text: text, Status: status}, nil
	}
	return aiservice.ToolRunResult{Text: res.Text, Status: aienums.ToolCallStatusOK, Data: res.Data}, nil
}

func failureText(tool string, err error) (string, aienums.ToolCallStatus) {
	var argsErr *mcp.ArgsError
	if errors.As(err, &argsErr) {
		return argsErr.Msg, aienums.ToolCallStatusArgsError
	}
	var permErr *mcp.PermissionError
	if errors.As(err, &permErr) {
		return aienums.ErrToolForbidden, aienums.ToolCallStatusForbidden
	}
	logger.Scene("ai").With("tool", tool).Error(err, "工具执行失败")
	return aienums.ErrToolRunFailed, aienums.ToolCallStatusFailed
}
