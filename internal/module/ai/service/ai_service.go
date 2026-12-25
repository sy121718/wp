package aiservice

import (
	"bytes"
	"context"
	"crypto/tls"
	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/crypto"
	"go_wp/pkg/utils"
)

type Service struct {
	m            *aimodel.Model
	cipherSecret string
	client       *http.Client
	streamClient *http.Client

	calls CallLogWriter
	pages PageSources
}

type PageSources struct {
	Skills    aicontract.WorkbenchContextPort
	Directory admincontract.AuthzContextService
}

// NewService 构造 AI 供应商 / 对话服务：密钥与调用流水都是构造型依赖。
//
// cipherSecret 是供应商密钥的加解密口令；calls 是调用流水写入器（可为 nil，
// 此时不写流水）。HTTP 客户端在构造时就位，测试用 SetHTTPClient 改指向。
func NewService(db *gorm.DB, cipherSecret string, calls CallLogWriter) *Service {
	return &Service{
		m:            aimodel.NewAIModel(db),
		cipherSecret: strings.TrimSpace(cipherSecret),
		client:       newAIClient(ClientTimeout),
		streamClient: newAIClient(0),
		calls:        calls,
	}
}

// AILinkDeps 是 AI 的晚接依赖。
type AILinkDeps struct {
	Pages PageSources
	// HTTPClient 覆盖上游客户端（测试注入用；生产在构造时固定）。
	HTTPClient *http.Client
}

// Link 接齐 AI 的晚接端口。
func (s *Service) Link(d AILinkDeps) {
	if s == nil {
		return
	}
	if d.Pages.Skills != nil {
		s.pages = d.Pages
	}
	if d.HTTPClient == nil {
		return
	}
	s.client = d.HTTPClient
	s.streamClient = d.HTTPClient
}

var _ aicontract.AIService = (*Service)(nil)

var (
	ErrProviderNotFound  = aienums.Err(aienums.ErrProviderNotFound)
	ErrVersionConflict   = aienums.Err(aienums.ErrVersionConflict)
	ErrCipherUnavailable = aienums.Err(aienums.ErrCipherUnavailable)
	ErrNoBuiltinModels   = aienums.Err(aienums.ErrNoBuiltinModels)
	ErrBaseURLRequired   = aienums.Err(aienums.ErrBaseURLRequired)
	ErrModelsFetchFailed = aienums.Err(aienums.ErrModelsFetchFailed)

	ErrProviderKeyExists = aienums.Err(aienums.ErrProviderKeyExists)

	ErrAPIKeyRequiredOnBaseURLChange = aienums.Err(aienums.ErrAPIKeyRequiredOnBaseURLChange)
)

func (s *Service) encryptSecret(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	if s.cipherSecret == "" {
		return "", ErrCipherUnavailable
	}
	return crypto.Encrypt(plain, s.cipherSecret)
}

func (s *Service) decryptSecret(cipherText string) (string, error) {
	if strings.TrimSpace(cipherText) == "" {
		return "", nil
	}
	if s.cipherSecret == "" {
		return "", ErrCipherUnavailable
	}
	return crypto.Decrypt(cipherText, s.cipherSecret)
}

func (s *Service) providerOf(e *aimodel.AIProviderEntity) aidto.Provider {
	return aidto.Provider{
		ID:          e.ID,
		ProviderKey: e.ProviderKey,
		DisplayName: e.DisplayName,
		BaseURL:     e.BaseURL,
		Protocol:    e.Protocol,
		Status:      e.Status,
		Sort:        e.Sort,
		Models:      parseModels(e.ConfigData),
		HasAPIKey:   strings.TrimSpace(e.APIKeyCipher) != "",
		Version:     e.Version,
		UpdateTime:  utils.NewJSONTime(e.UpdateTime),
	}
}

func (s *Service) updateWithVersion(ctx context.Context, id, version int64, fields map[string]any, updateBy int64) error {
	if version <= 0 {
		return aienums.Err(aienums.ErrVersionRequired)
	}
	rows, err := s.m.UpdateFields(ctx, id, version, fields, updateBy)
	if err != nil {
		return err
	}
	if rows > 0 {
		return nil
	}
	_, found, verr := s.m.VersionOf(ctx, id)
	if verr != nil {
		return verr
	}
	if !found {
		return ErrProviderNotFound
	}
	return ErrVersionConflict
}

var lookupIP = (*net.Resolver).LookupIPAddr

var validateURL = validateAIURL

var (
	ErrURLMalformed         = aienums.Err(aienums.ErrURLMalformed)
	ErrURLSchemeUnsupported = aienums.Err(aienums.ErrURLSchemeUnsupported)
	ErrURLHostMissing       = aienums.Err(aienums.ErrURLHostMissing)
	ErrURLUnresolvable      = aienums.Err(aienums.ErrURLUnresolvable)
	ErrURLDenied            = aienums.Err(aienums.ErrURLDenied)
)

// isForbiddenIP 判定已直调 ssrf.IsForbiddenIP（与 webhook / mail 回调节点同一判据）。

func dialAIContext(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, DialTimeout)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := lookupIP(net.DefaultResolver, ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, ErrURLUnresolvable
	}

	for _, addr := range ips {
		if ssrf.IsForbiddenIP(addr.IP) || addr.Zone != "" {
			return nil, ErrURLDenied
		}
	}
	dialer := net.Dialer{Timeout: DialTimeout}
	for _, addr := range ips {
		var conn net.Conn
		conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, err
}

// isLoopbackHost 判断主机名是否为显式本地回环（仅用于在 HTTPS 校验中放行到下游 SSRF 判定）。
func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// validateBaseURLScheme 校验自定义供应商端点协议：公网端点强制 HTTPS 防止密钥明文传输（BUG-437），
// 显式 loopback 保留给 SSRF 检查层统一拒绝 ErrURLDenied，避免破坏既有安全拦截测试。
func validateBaseURLScheme(raw string) error {
	u, perr := url.Parse(raw)
	if perr != nil {
		return ErrURLMalformed
	}
	host := u.Hostname()
	if strings.TrimSpace(host) == "" {
		return ErrURLHostMissing
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(host)) {
		return ErrURLSchemeUnsupported
	}
	return nil
}

// validateAIURL 执行请求前的 URL 预检。
// 注：dialAIContext 独立完成「先解析校验（含 Zone != ""）再直拨已校验 IP」防 DNS 重绑定，
// 因需保持包内 ErrURLDenied/ErrURLUnresolvable 错误契约与 lookupIP 测试桩，未直接替换为 httpclient.SafeDialContext（BUG-490）。
func validateAIURL(ctx context.Context, raw string) (err error) {
	if err = validateBaseURLScheme(raw); err != nil {
		return err
	}
	u, _ := url.Parse(raw)
	host := u.Hostname()

	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, DialTimeout)
	defer cancel()
	ips, lerr := lookupIP(net.DefaultResolver, lookupCtx, host)
	if lerr != nil || len(ips) == 0 {
		return ErrURLUnresolvable
	}
	for _, addr := range ips {
		if ssrf.IsForbiddenIP(addr.IP) || addr.Zone != "" {
			return ErrURLDenied
		}
	}
	return nil
}

var (
	ErrProtocolUnsupported = aienums.Err(aienums.ErrProtocolUnsupported)

	ErrInvalidParam = aienums.Err(aienums.ErrInvalidParam)

	ErrInternal = aienums.Err(aienums.ErrInternal)
)

const (
	DialTimeout = 5 * time.Second

	TLSHandTimeout = 5 * time.Second

	ClientTimeout = 15 * time.Second

	StreamTimeout = 5 * time.Minute

	MaxModelsRead = 1 << 20
)

// newAIClient 构造带 SSRF 拨号校验与禁重定向的安全 HTTP 客户端；
// timeout == 0 供流式 SSE 对话使用（仅通过 ResponseHeaderTimeout 限制首包等待，总时长由请求 ctx 控制）。
func newAIClient(timeout time.Duration) *http.Client {
	tr := &http.Transport{
		DialContext:         dialAIContext,
		TLSHandshakeTimeout: TLSHandTimeout,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if timeout == 0 {
		tr.ResponseHeaderTimeout = ClientTimeout
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: tr,
	}
}

func protocolPath(protocol string) (string, error) {
	switch protocol {
	case aienums.ProtocolOpenAIChatCompletions:
		return "/chat/completions", nil
	case aienums.ProtocolOpenAIResponses:
		return "/responses", nil
	default:
		return "", ErrProtocolUnsupported
	}
}

func buildProtocolBody(protocol, model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool) ([]byte, error) {
	return buildProtocolBodyWithEffort(protocol, model, msgs, tools, maxOutputTokens, stream, "")
}

func buildProtocolBodyWithEffort(protocol, model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool, reasoningEffort string) ([]byte, error) {
	switch protocol {
	case aienums.ProtocolOpenAIChatCompletions:
		return buildChatCompletionsBodyWithEffort(model, msgs, tools, maxOutputTokens, stream, reasoningEffort)
	case aienums.ProtocolOpenAIResponses:
		return buildResponsesBodyWithEffort(model, msgs, tools, maxOutputTokens, stream, reasoningEffort)
	default:
		return nil, ErrProtocolUnsupported
	}
}

func parseProtocolReply(protocol string, body []byte) (ProtocolReply, error) {
	switch protocol {
	case aienums.ProtocolOpenAIChatCompletions:
		return parseChatCompletionsReply(body)
	case aienums.ProtocolOpenAIResponses:
		return parseResponsesReply(body)
	default:
		return ProtocolReply{}, ErrProtocolUnsupported
	}
}

type ReplyUsage struct {
	InputTokens  int64
	OutputTokens int64
	TotalTokens  int64

	CachedTokens int64

	CachedReported bool
	Reported       bool
}

func usageFromJSON(raw any) ReplyUsage {
	obj, ok := raw.(map[string]any)
	if !ok {
		return ReplyUsage{}
	}
	in := firstPositiveInt(obj, "prompt_tokens", "input_tokens")
	out := firstPositiveInt(obj, "completion_tokens", "output_tokens")
	total := firstPositiveInt(obj, "total_tokens")
	if total <= 0 && (in > 0 || out > 0) {
		total = in + out
	}
	if in == 0 && out == 0 && total == 0 {
		return ReplyUsage{}
	}
	cached, cachedOK := firstPositiveIntOK(obj,
		[]string{"prompt_tokens_details", "input_tokens_details"}, "cached_tokens")
	return ReplyUsage{
		InputTokens:  in,
		OutputTokens: out,
		TotalTokens:  total,
		CachedTokens: cached,

		CachedReported: cachedOK,
		Reported:       true,
	}
}

func firstPositiveIntOK(obj map[string]any, detailsKeys []string, field string) (int64, bool) {
	for _, dk := range detailsKeys {
		details, ok := obj[dk].(map[string]any)
		if !ok {
			continue
		}
		switch v := details[field].(type) {
		case float64:
			return int64(v), true
		case int64:
			return v, true
		case json.Number:
			if n, err := v.Int64(); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

func firstPositiveInt(obj map[string]any, keys ...string) int64 {
	for _, key := range keys {
		switch v := obj[key].(type) {
		case float64:
			if v > 0 {
				return int64(v)
			}
		case int64:
			if v > 0 {
				return v
			}
		case json.Number:
			if n, err := v.Int64(); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

type protocolRequestInput struct {
	Model           string
	Messages        []aidto.ChatMessage
	Tools           []aidto.ToolSpec
	MaxOutputTokens int64
	ReasoningEffort string

	Stream bool
}

// ContextWindowOf 查询指定供应商下某个模型的上下文窗口大小；未登记时回退内置预设，再回退 128000。
func (s *Service) ContextWindowOf(ctx context.Context, providerKey, model string) int64 {
	const defaultWindow = 128000
	if s == nil || s.m == nil {
		return defaultWindow
	}
	pk := strings.TrimSpace(providerKey)
	mid := strings.TrimSpace(model)
	if pk == "" || mid == "" {
		return defaultWindow
	}
	if provider, err := s.m.FindByKey(ctx, pk); err == nil && provider != nil {
		for _, m := range parseModels(provider.ConfigData) {
			if m.ID == mid && m.ContextWindow > 0 {
				return m.ContextWindow
			}
		}
	}
	if builtin, ok := BuiltinModels(pk); ok {
		for _, m := range builtin {
			if m.ID == mid && m.ContextWindow > 0 {
				return m.ContextWindow
			}
		}
	}
	return defaultWindow
}

// ListWorkbenchProviders 返回所有已启用供应商及其可用模型列表（未手填目录时自动回退内置预设模型）。
func (s *Service) ListWorkbenchProviders(ctx context.Context) ([]aidto.Provider, error) {
	all, err := s.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]aidto.Provider, 0, len(all))
	for _, p := range all {
		if p.Status != aienums.StatusEnabled {
			continue
		}
		if len(p.Models) == 0 {
			if builtin, ok := BuiltinModels(p.ProviderKey); ok && len(builtin) > 0 {
				p.Models = builtin
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) buildProtocolRequest(ctx context.Context, provider *aimodel.AIProviderEntity, in protocolRequestInput) (*http.Request, error) {
	if provider == nil {
		return nil, ErrProviderNotFound
	}
	baseURL := strings.TrimSpace(provider.BaseURL)
	if baseURL == "" {
		baseURL = BuiltinBaseURL(provider.ProviderKey)
	}
	if baseURL == "" {
		return nil, ErrBaseURLRequired
	}
	rel, perr := protocolPath(provider.Protocol)
	if perr != nil {
		return nil, perr
	}
	endpoint := strings.TrimRight(baseURL, "/") + rel
	if verr := validateURL(ctx, endpoint); verr != nil {
		return nil, verr
	}
	body, berr := buildProtocolBodyWithEffort(provider.Protocol, in.Model, in.Messages, in.Tools, in.MaxOutputTokens, in.Stream, in.ReasoningEffort)
	if berr != nil {
		return nil, berr
	}
	apiKey, kerr := s.decryptSecret(provider.APIKeyCipher)
	if kerr != nil {
		return nil, kerr
	}
	req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if rerr != nil {
		return nil, ErrURLMalformed
	}
	req.Header.Set("Content-Type", "application/json")
	if in.Stream {

		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	applyProviderHeaders(req, providerHeaders(provider.ConfigData))

	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	return req, nil
}

const headerUUIDPlaceholder = "{{uuid}}"

var newHeaderUUID = uuid.NewString

func providerHeaders(cfg aimodel.JSONMap) map[string]string {
	if len(cfg) == 0 {
		return nil
	}
	raw, ok := cfg["headers"]
	if !ok || raw == nil {
		return nil
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(obj))
	for key, val := range obj {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		text, ok := val.(string)
		if !ok {
			continue
		}
		out[key] = text
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func applyProviderHeaders(req *http.Request, headers map[string]string) {
	if len(headers) == 0 {
		return
	}
	id := newHeaderUUID()
	for key, val := range headers {
		req.Header.Set(key, strings.ReplaceAll(val, headerUUIDPlaceholder, id))
	}
}
