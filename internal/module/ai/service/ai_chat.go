package aiservice

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	json "go_wp/pkg/jsonx"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/logger"
)

const defaultChatMaxOutputTokens = 4096

// 上游明确报告生成被截断，保留用量供对账，禁止执行不完整的工具参数。
var ErrRoleProtocol = aienums.Err(aienums.ErrRoleProtocol)
var ErrOutputLimit = aienums.Err(aienums.ErrOutputLimit)

func chatOutputBudget(provider *aimodel.AIProviderEntity, model string, requested int64) int64 {
	if requested <= 0 {
		requested = defaultChatMaxOutputTokens
	}
	if limit := catalogMaxOutputTokens(provider, model); limit > 0 {
		return min(requested, limit)
	}
	return requested
}

// ErrContextLengthExceeded 表示上游明确拒绝请求：上下文超出模型窗口上限。
var ErrContextLengthExceeded = aienums.Err(aienums.ErrContextLimit)

const (
	ReasoningEffortAuto   = "auto"
	ReasoningEffortLow    = "low"
	ReasoningEffortMedium = "medium"
	ReasoningEffortHigh   = "high"
	ReasoningEffortXHigh  = "xhigh"
)

func normalizeReasoningEffort(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ReasoningEffortAuto:
		return ""
	case ReasoningEffortLow:
		return ReasoningEffortLow
	case ReasoningEffortMedium:
		return ReasoningEffortMedium
	case ReasoningEffortHigh:
		return ReasoningEffortHigh
	case ReasoningEffortXHigh, "max":
		return ReasoningEffortXHigh
	default:
		return ""
	}
}

func isContextLengthError(status int, body []byte) bool {
	if status != 400 && status != 413 && status != 422 {
		return false
	}
	s := strings.ToLower(string(body))
	for _, needle := range []string{
		"context_length_exceeded",
		"maximum context length",
		"context length",
		"too many tokens",
		"token limit",
		"prompt is too long",
		"exceeds the context window",
		"input is too long",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func isUnsupportedReasoningParam(status int, body []byte) bool {
	if status != 400 && status != 422 {
		return false
	}
	s := strings.ToLower(string(body))
	hasReasoning := strings.Contains(s, "reasoning_effort") || strings.Contains(s, "reasoning")
	if !hasReasoning {
		return false
	}
	for _, needle := range []string{
		"unsupported",
		"unknown",
		"unrecognized",
		"invalid",
		"not supported",
		"extra_forbidden",
		"unexpected",
		"cannot be used",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

var ErrNoBalance = aienums.Err(aienums.ErrNoBalance)

// 供应商错误可能包含地址、认证参数或原始响应，只向日志写入固定分类。
func chatTransportFailure(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, ErrURLDenied):
		return "address_denied"
	case errors.Is(err, ErrURLUnresolvable):
		return "dns"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	var dns *net.DNSError
	var timeout net.Error
	var verification *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var record tls.RecordHeaderError
	var alert tls.AlertError
	var op *net.OpError
	switch {
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.As(err, &verification), errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &hostname):
		return "certificate"
	case errors.As(err, &record), errors.As(err, &alert):
		return "tls"
	case errors.As(err, &op), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection"
	default:
		return "transport"
	}
}

// 普通及流式请求共用上游状态识别。仅参数不兼容时重试一次，不记录供应商响应原文。
func (s *Service) requestChat(ctx context.Context, provider *aimodel.AIProviderEntity, in protocolRequestInput) (*http.Response, error) {
	cli := s.client
	if in.Stream && s.streamClient != nil {
		cli = s.streamClient
	}
	log := logger.Scene("ai").With("stream", in.Stream)
	for {
		req, err := s.buildProtocolRequest(ctx, provider, in)
		if err != nil {
			if errors.Is(err, ErrURLUnresolvable) || errors.Is(err, ErrURLDenied) {
				cause := err
				if ctx.Err() != nil {
					cause = ctx.Err()
				}
				log.With("failure", chatTransportFailure(cause)).Error(ErrInternal, "模型地址预检失败")
			}
			return nil, err
		}
		resp, err := cli.Do(req)
		if err != nil {
			log.With("failure", chatTransportFailure(err)).Error(ErrInternal, "模型请求失败")
			return nil, ErrInternal
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusPaymentRequired {
			return nil, ErrNoBalance
		}
		if in.ReasoningEffort != "" && isUnsupportedReasoningParam(resp.StatusCode, body) {
			log.With("status", resp.StatusCode).Warn("上游不支持推理参数，移除后重试")
			in.ReasoningEffort = ""
			continue
		}
		if isContextLengthError(resp.StatusCode, body) {
			return nil, ErrContextLengthExceeded
		}
		log.With("status", resp.StatusCode).Error(ErrInternal, "模型响应失败")
		return nil, ErrInternal
	}
}

func (s *Service) Chat(ctx context.Context, req *aidto.ChatReq) (res *aidto.ChatResult, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	providerKey := strings.TrimSpace(req.ProviderKey)
	model := strings.TrimSpace(req.Model)
	if providerKey == "" || model == "" {
		return nil, ErrInvalidParam
	}

	entry := &aimodel.AICallLogEntity{
		SessionID:   req.SessionID,
		UserID:      req.UserID,
		ProviderKey: providerKey,
		ModelID:     model,
	}
	started := time.Now()
	defer func() {
		entry.LatencyMs = time.Since(started).Milliseconds()
		if err != nil {
			entry.Status = string(aienums.CallStatusError)
			entry.ErrorKey = callErrorKey(err)
		} else {
			entry.Status = string(aienums.CallStatusOK)
		}
		s.recordCall(ctx, entry)
	}()

	provider, ferr := s.m.FindByKey(ctx, providerKey)
	if ferr != nil {
		return nil, ferr
	}
	if provider == nil || normalizeStatus(provider.Status) != aienums.StatusEnabled {
		return nil, ErrProviderNotFound
	}
	entry.Protocol = provider.Protocol

	maxTokens := chatOutputBudget(provider, model, req.MaxOutputTokens)

	reqCtx, cancel := context.WithTimeout(ctx, ClientTimeout)
	defer cancel()

	msgs := req.Messages
	if len(msgs) == 0 {
		msgs = []aidto.ChatMessage{{Role: roleUser, Content: req.Input}}
	}
	effort := normalizeReasoningEffort(req.ReasoningEffort)
	protoIn := protocolRequestInput{
		Model:           model,
		Messages:        msgs,
		Tools:           req.Tools,
		MaxOutputTokens: maxTokens,
		ReasoningEffort: effort,
	}
	resp, callErr := s.requestChat(reqCtx, provider, protoIn)
	if callErr != nil {
		return nil, callErr
	}
	log := logger.Scene("ai").With("stream", protoIn.Stream)
	defer func() { _ = resp.Body.Close() }()
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, MaxModelsRead))
	if rerr != nil {
		log.With("failure", chatTransportFailure(rerr)).Error(ErrInternal, "对话失败：读取响应中断")
		return nil, ErrInternal
	}
	reply, perr := parseProtocolReply(provider.Protocol, body)
	if perr != nil {
		return nil, perr
	}
	usage := reply.Usage

	entry.InputTokens = usage.InputTokens
	entry.OutputTokens = usage.OutputTokens
	entry.TotalTokens = usage.TotalTokens
	entry.CachedTokens = usage.CachedTokens
	entry.CachedReported = usage.CachedReported
	entry.UsageReported = usage.Reported
	if reply.Truncated {
		return nil, ErrOutputLimit
	}
	if req.ExpertOnly && (len(reply.ToolCalls) > 0 || roleProtocol.MatchString(reply.Content)) {
		return nil, ErrRoleProtocol
	}

	return &aidto.ChatResult{
		Incomplete:    reply.Incomplete,
		ProviderKey:   provider.ProviderKey,
		Model:         model,
		Output:        reply.Content,
		Reasoning:     reply.Reasoning,
		ToolCalls:     reply.ToolCalls,
		Protocol:      provider.Protocol,
		InputTokens:   usage.InputTokens,
		OutputTokens:  usage.OutputTokens,
		TotalTokens:   usage.TotalTokens,
		CachedTokens:  usage.CachedTokens,
		UsageReported: usage.Reported,
	}, nil
}

func catalogMaxOutputTokens(provider *aimodel.AIProviderEntity, model string) int64 {
	for _, m := range parseModels(provider.ConfigData) {
		if m.ID == model {
			return m.MaxOutputTokens
		}
	}
	if builtin, ok := BuiltinModels(provider.ProviderKey); ok {
		for _, m := range builtin {
			if m.ID == model {
				return m.MaxOutputTokens
			}
		}
	}
	return 0
}

const streamScanBufMax = 1 << 20

const streamRawCap = 2 << 20

func rescueNonStream(body []byte, protocol string) (ProtocolReply, bool) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ProtocolReply{}, false
	}
	payload := trimmed
	if !json.Valid(payload) {

		var sb strings.Builder
		for _, line := range strings.Split(string(trimmed), "\n") {
			line = strings.TrimRight(line, "\r")
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			piece := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if piece == "" || piece == streamDoneMarker {
				continue
			}
			sb.WriteString(piece)
		}
		payload = []byte(sb.String())
		if len(payload) == 0 || !json.Valid(payload) {
			return ProtocolReply{}, false
		}
	}
	var reply ProtocolReply
	var err error
	if protocol == aienums.ProtocolOpenAIResponses {
		reply, err = parseResponsesReply(payload)
	} else {
		reply, err = parseChatCompletionsReply(payload)
	}
	if err != nil {
		return ProtocolReply{}, false
	}
	return reply, true
}

func (s *Service) ChatStream(ctx context.Context, req *aidto.ChatReq, onDelta func(StreamDelta)) (*aidto.ChatResult, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	providerKey := strings.TrimSpace(req.ProviderKey)
	modelName := strings.TrimSpace(req.Model)
	if providerKey == "" || modelName == "" {
		return nil, ErrInvalidParam
	}

	entry := &aimodel.AICallLogEntity{
		SessionID:   req.SessionID,
		UserID:      req.UserID,
		ProviderKey: providerKey,
		ModelID:     modelName,
	}
	started := time.Now()
	var streamErr error
	defer func() {
		entry.LatencyMs = time.Since(started).Milliseconds()
		if streamErr != nil {
			entry.Status = string(aienums.CallStatusError)
			entry.ErrorKey = callErrorKey(streamErr)
		} else {
			entry.Status = string(aienums.CallStatusOK)
		}
		s.recordCall(ctx, entry)
	}()

	fail := func(err error) (*aidto.ChatResult, error) {
		streamErr = err
		return nil, err
	}

	provider, ferr := s.m.FindByKey(ctx, providerKey)
	if ferr != nil {
		return fail(ferr)
	}
	if provider == nil || normalizeStatus(provider.Status) != aienums.StatusEnabled {
		return fail(ErrProviderNotFound)
	}
	entry.Protocol = provider.Protocol

	maxTokens := chatOutputBudget(provider, modelName, req.MaxOutputTokens)

	reqCtx, cancel := context.WithTimeout(ctx, StreamTimeout)
	defer cancel()
	msgs := req.Messages
	if len(msgs) == 0 {
		msgs = []aidto.ChatMessage{{Role: roleUser, Content: req.Input}}
	}
	effort := normalizeReasoningEffort(req.ReasoningEffort)
	protoIn := protocolRequestInput{
		Model:           modelName,
		Messages:        msgs,
		Tools:           req.Tools,
		MaxOutputTokens: maxTokens,
		ReasoningEffort: effort,
		Stream:          true,
	}
	resp, callErr := s.requestChat(reqCtx, provider, protoIn)
	if callErr != nil {
		return fail(callErr)
	}
	log := logger.Scene("ai").With("stream", protoIn.Stream)
	defer func() { _ = resp.Body.Close() }()

	acc := newStreamAccumulator()
	// 协议标记可能被拆成多帧，从首个尖括号起暂存，等完整结果通过验证后再交付余下的正文。
	var deferredText strings.Builder
	emit := onDelta
	if req.ExpertOnly && emit != nil {
		onDelta = func(d StreamDelta) {
			if deferredText.Len() > 0 || strings.ContainsAny(d.Text, "<＜") {
				deferredText.WriteString(d.Text)
				d.Text = ""
			}
			if d.Text != "" || d.Reasoning != "" {
				emit(d)
			}
		}
	}

	var raw bytes.Buffer
	// 原始样本只用于非流式响应降级，不能拿样本容量当作 SSE 流长度。
	wire := &io.LimitedReader{R: resp.Body, N: 32 << 20}
	body := io.MultiReader(io.TeeReader(io.LimitReader(wire, streamRawCap), &raw), wire)
	if rerr := readStreamBody(body, provider.Protocol, acc, onDelta); rerr != nil {

		log.With("failure", chatTransportFailure(rerr)).Error(ErrInternal, "流式对话失败：读取响应中断")
		return fail(ErrInternal)
	}
	if wire.N == 0 && !acc.done {
		return fail(ErrInternal)
	}
	if acc.isSilent() {

		if rescued, ok := rescueNonStream(raw.Bytes(), provider.Protocol); ok {
			log.With("bytes", raw.Len()).Warn("流式对话降级：上游回了非流式响应，已按非流式解析")
			acc.adoptProtocolReply(rescued)
			if onDelta != nil && !rescued.Truncated {
				onDelta(StreamDelta{Text: rescued.Content, Reasoning: rescued.Reasoning})
			}
		} else {
			log.With("bytes", raw.Len()).
				With("failure", "invalid_stream").
				Error(ErrInternal, "流式对话失败：整轮没有任何可识别的事件")
			return fail(ErrInternal)
		}
	}

	reply := acc.Reply()
	usage := reply.Usage
	entry.InputTokens = usage.InputTokens
	entry.OutputTokens = usage.OutputTokens
	entry.TotalTokens = usage.TotalTokens
	entry.CachedTokens = usage.CachedTokens
	entry.CachedReported = usage.CachedReported
	entry.UsageReported = usage.Reported
	if reply.Truncated {
		return fail(ErrOutputLimit)
	}
	if req.ExpertOnly && (len(reply.ToolCalls) > 0 || roleProtocol.MatchString(reply.Content)) {
		return fail(ErrRoleProtocol)
	}
	if deferredText.Len() > 0 {
		emit(StreamDelta{Text: deferredText.String()})
	}
	if acc.incomplete && strings.TrimSpace(reply.Content) == "" {
		return fail(ErrInternal)
	}

	return &aidto.ChatResult{
		Incomplete:    reply.Incomplete,
		ProviderKey:   provider.ProviderKey,
		Model:         modelName,
		Output:        reply.Content,
		Reasoning:     reply.Reasoning,
		ToolCalls:     reply.ToolCalls,
		Protocol:      provider.Protocol,
		InputTokens:   usage.InputTokens,
		OutputTokens:  usage.OutputTokens,
		TotalTokens:   usage.TotalTokens,
		CachedTokens:  usage.CachedTokens,
		UsageReported: usage.Reported,
	}, nil
}

func readStreamBody(body io.Reader, protocol string, acc *streamAccumulator, onDelta func(StreamDelta)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), streamScanBufMax)

	event := ""
	emit := func(d StreamDelta) {
		if onDelta == nil {
			return
		}
		if d.Text == "" && d.Reasoning == "" && !d.Done {
			return
		}
		onDelta(d)
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		switch {
		case line == "":
			event = ""
		case strings.HasPrefix(line, ":"):

		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			payload := []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			var delta StreamDelta
			var done bool
			if protocol == aienums.ProtocolOpenAIResponses {
				delta, done = feedResponsesEvent(event, payload, acc)
			} else {
				delta, done = feedChatChunk(payload, acc)
			}
			if done {
				emit(delta)
				return nil
			}
			emit(delta)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	// 空流/非流式响应由调用方 ChatStream 通过 acc.isSilent() 统一执行 rescueNonStream 兜底与诊断日志（BUG-373/374）。
	return nil
}

const (
	callLogTimeout        = 5 * time.Second
	callLogMaxConcurrency = 32
)

var callLogSem = make(chan struct{}, callLogMaxConcurrency)

type CallLogWriter interface {
	Insert(ctx context.Context, e *aimodel.AICallLogEntity) error
}

func (s *Service) recordCall(ctx context.Context, e *aimodel.AICallLogEntity) {
	if s == nil || s.calls == nil || e == nil {
		return
	}

	if ctx == nil {
		ctx = context.Background()
	}
	base := context.WithoutCancel(ctx)
	write := func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Scene("ai").With("session", e.SessionID).With("panic", r).
					Error(nil, "AI 调用流水写入发生 panic，已忽略")
			}
		}()
		wctx, cancel := context.WithTimeout(base, callLogTimeout)
		defer cancel()
		if err := s.calls.Insert(wctx, e); err != nil {
			logger.Scene("ai").
				With("session", e.SessionID).
				With("provider", e.ProviderKey).
				With("model", e.ModelID).
				Error(err, "AI 调用流水写入失败（只记日志，不影响本次调用结果）")
		}
	}
	// 工作台在本轮结束时立即汇总调用流水，需先完成本次有时限的写入。
	if e.SessionID > 0 {
		write()
		return
	}
	select {
	case callLogSem <- struct{}{}:
	default:
		logger.Scene("ai").
			With("session", e.SessionID).
			With("provider", e.ProviderKey).
			With("model", e.ModelID).
			Warn("AI 调用流水异步写入并发已达上限，丢弃本次流水记录")
		return
	}
	go func() {
		defer func() { <-callLogSem }()
		write()
	}()
}

func chatMessageContent(m aidto.ChatMessage) any {
	if len(m.Images) == 0 {
		return m.Content
	}
	parts := make([]map[string]any, 0, len(m.Images)+1)
	if text := strings.TrimSpace(m.Content); text != "" {
		parts = append(parts, map[string]any{"type": "text", "text": m.Content})
	}
	for _, url := range m.Images {
		parts = append(parts, map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": url},
		})
	}
	return parts
}

func buildChatCompletionsBody(model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool) ([]byte, error) {
	return buildChatCompletionsBodyWithEffort(model, msgs, tools, maxOutputTokens, stream, "")
}

func buildChatCompletionsBodyWithEffort(model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool, reasoningEffort string) ([]byte, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, ErrInvalidParam
	}
	if len(msgs) == 0 {
		return nil, ErrInvalidParam
	}
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		item := map[string]any{"role": m.Role, "content": chatMessageContent(m)}
		if m.Role == roleAssistant && strings.TrimSpace(m.ReasoningContent) != "" {
			item["reasoning_content"] = m.ReasoningContent
		}
		if len(m.ToolCalls) > 0 {
			item["tool_calls"] = chatToolCalls(m.ToolCalls)
		}
		if m.ToolCallID != "" {
			item["tool_call_id"] = m.ToolCallID
		}
		if m.Name != "" {
			item["name"] = m.Name
		}
		out = append(out, item)
	}
	// 固定工具声明和推理参数置前，可增长的对话数组始终置尾。
	payload := struct {
		Model           string           `json:"model"`
		Stream          bool             `json:"stream,omitzero"`
		StreamOptions   map[string]bool  `json:"stream_options,omitempty"`
		MaxTokens       int64            `json:"max_tokens,omitzero"`
		ReasoningEffort string           `json:"reasoning_effort,omitempty"`
		Tools           []map[string]any `json:"tools,omitempty"`
		ToolChoice      string           `json:"tool_choice,omitempty"`
		Messages        []map[string]any `json:"messages"`
	}{Model: model, Stream: stream, MaxTokens: max(0, maxOutputTokens), Messages: out}
	if stream {
		payload.StreamOptions = map[string]bool{"include_usage": true}
	}
	if len(tools) > 0 {
		payload.Tools = chatTools(tools)
		payload.ToolChoice = toolChoiceAuto
	}
	payload.ReasoningEffort = normalizeReasoningEffort(reasoningEffort)
	if payload.ReasoningEffort == ReasoningEffortXHigh {
		payload.ReasoningEffort = ReasoningEffortHigh
	}
	return json.Marshal(payload)
}

func chatTools(tools []aidto.ToolSpec) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		fn := map[string]any{"name": t.Name, "description": t.Description}
		if len(t.Parameters) > 0 {
			fn["parameters"] = json.RawMessage(t.Parameters)
		} else {
			fn["parameters"] = emptyObjectSchema()
		}
		out = append(out, map[string]any{"type": toolTypeFunction, "function": fn})
	}
	return out
}

func chatToolCalls(calls []aidto.ToolCall) []map[string]any {
	out := make([]map[string]any, 0, len(calls))
	for _, c := range calls {
		out = append(out, map[string]any{
			"id":   c.ID,
			"type": toolTypeFunction,
			"function": map[string]any{
				"name": c.Name,

				"arguments": orEmptyJSONObject(c.Arguments),
			},
		})
	}
	return out
}

func parseChatCompletionsReply(body []byte) (ProtocolReply, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return ProtocolReply{}, ErrInternal
	}
	usage := usageFromJSON(root["usage"])
	choices, _ := root["choices"].([]any)
	if len(choices) == 0 {
		return ProtocolReply{Usage: usage}, ErrInternal
	}
	first, _ := choices[0].(map[string]any)
	if first["finish_reason"] == "length" {
		return ProtocolReply{Usage: usage, Truncated: true}, nil
	}
	msg, _ := first["message"].(map[string]any)
	text, _ := msg["content"].(string)
	calls := parseChatToolCalls(msg["tool_calls"])

	reasoning := firstNonEmptyString(msg, "reasoning_content", "reasoning")

	if strings.TrimSpace(text) == "" && len(calls) == 0 {
		return ProtocolReply{Usage: usage}, ErrInternal
	}
	return ProtocolReply{Content: text, Reasoning: reasoning, ToolCalls: calls, Usage: usage, Incomplete: first["finish_reason"] == "content_filter"}, nil
}

func firstNonEmptyString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func parseChatToolCalls(raw any) []aidto.ToolCall {
	list, _ := raw.([]any)
	if len(list) == 0 {
		return nil
	}
	out := make([]aidto.ToolCall, 0, len(list))
	for _, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		fn, _ := obj["function"].(map[string]any)
		name, _ := fn["name"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		args, _ := fn["arguments"].(string)
		id, _ := obj["id"].(string)
		out = append(out, aidto.ToolCall{ID: id, Name: name, Arguments: args})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

const (
	roleSystem    = "system"
	roleUser      = "user"
	roleAssistant = "assistant"
	roleTool      = "tool"
)

const (
	toolTypeFunction = "function"

	toolChoiceAuto = "auto"
)

type ProtocolReply struct {
	Incomplete bool
	Truncated  bool
	Content    string

	Reasoning string

	ToolCalls []aidto.ToolCall

	Usage ReplyUsage
}

func emptyObjectSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

func orEmptyJSONObject(args string) string {
	if strings.TrimSpace(args) == "" {
		return "{}"
	}
	return args
}

const (
	streamDoneMarker = "[DONE]"

	responsesEventCompleted      = "response.completed"
	responsesEventIncomplete     = "response.incomplete"
	responsesEventTextDelta      = "response.output_text.delta"
	responsesEventReasoningDelta = "response.reasoning_summary_text.delta"
)

const (
	responsesObjectName   = "response"
	responsesTextPartType = "output_text"

	responsesReasoningPartType = "reasoning"

	responsesCallPartType = "function_call"

	responsesCallOutputType = "function_call_output"

	responsesMessagePartType = "message"

	responsesStatusFailed = "failed"
)

func buildResponsesBody(model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool) ([]byte, error) {
	return buildResponsesBodyWithEffort(model, msgs, tools, maxOutputTokens, stream, "")
}

func buildResponsesBodyWithEffort(model string, msgs []aidto.ChatMessage, tools []aidto.ToolSpec, maxOutputTokens int64, stream bool, reasoningEffort string) ([]byte, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, ErrInvalidParam
	}
	if len(msgs) == 0 {
		return nil, ErrInvalidParam
	}
	instructions, rest := splitSystemMessages(msgs)

	if len(rest) == 0 {
		return nil, ErrInvalidParam
	}
	payload := struct {
		Model           string            `json:"model"`
		Stream          bool              `json:"stream,omitzero"`
		MaxOutputTokens int64             `json:"max_output_tokens,omitzero"`
		Reasoning       map[string]string `json:"reasoning,omitempty"`
		Instructions    string            `json:"instructions,omitempty"`
		Tools           []map[string]any  `json:"tools,omitempty"`
		ToolChoice      string            `json:"tool_choice,omitempty"`
		Input           any               `json:"input"`
	}{Model: model, Stream: stream, MaxOutputTokens: max(0, maxOutputTokens), Instructions: instructions}
	if len(tools) > 0 {
		payload.Tools = responsesTools(tools)
		payload.ToolChoice = toolChoiceAuto
	}
	if eff := normalizeReasoningEffort(reasoningEffort); eff != "" {
		if eff == ReasoningEffortXHigh {
			eff = ReasoningEffortHigh
		}
		payload.Reasoning = map[string]string{"effort": eff}
	}
	// 工作台从首轮起使用相同的消息结构。独立纯文本调用使用字符串。
	if len(tools) == 0 && instructions == "" && len(rest) == 1 && isPlainMessage(rest[0]) {
		payload.Input = rest[0].Content
	} else {
		payload.Input = responsesInput(rest)
	}
	return json.Marshal(payload)
}

func splitSystemMessages(msgs []aidto.ChatMessage) (string, []aidto.ChatMessage) {
	var b strings.Builder
	rest := make([]aidto.ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == roleSystem {

			if m.Content != "" {
				if b.Len() > 0 {
					b.WriteString("\n\n")
				}
				b.WriteString(m.Content)
			}
			continue
		}
		rest = append(rest, m)
	}
	return b.String(), rest
}

func responsesInput(msgs []aidto.ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		if len(m.ToolCalls) > 0 {

			if text := strings.TrimSpace(m.Content); text != "" {
				out = append(out, map[string]any{"role": roleAssistant, "content": text})
			}
			for _, c := range m.ToolCalls {
				out = append(out, map[string]any{
					"type":      responsesCallPartType,
					"call_id":   c.ID,
					"name":      c.Name,
					"arguments": orEmptyJSONObject(c.Arguments),
				})
			}
			continue
		}
		if m.ToolCallID != "" {
			out = append(out, map[string]any{
				"type":    responsesCallOutputType,
				"call_id": m.ToolCallID,
				"output":  m.Content,
			})
			continue
		}
		out = append(out, map[string]any{"role": m.Role, "content": responsesMessageContent(m)})
	}
	return out
}

func responsesMessageContent(m aidto.ChatMessage) any {
	if len(m.Images) == 0 {
		return m.Content
	}
	parts := make([]map[string]any, 0, len(m.Images)+1)
	if text := strings.TrimSpace(m.Content); text != "" {
		parts = append(parts, map[string]any{"type": "input_text", "text": m.Content})
	}
	for _, url := range m.Images {
		parts = append(parts, map[string]any{"type": "input_image", "image_url": url})
	}
	return parts
}

func isPlainMessage(m aidto.ChatMessage) bool {

	return m.Role == roleUser && m.ToolCallID == "" && len(m.ToolCalls) == 0 && m.Name == "" && len(m.Images) == 0
}

func responsesTools(tools []aidto.ToolSpec) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		item := map[string]any{"type": toolTypeFunction, "name": t.Name, "description": t.Description}
		if len(t.Parameters) > 0 {
			item["parameters"] = json.RawMessage(t.Parameters)
		} else {
			item["parameters"] = emptyObjectSchema()
		}
		out = append(out, item)
	}
	return out
}

func parseResponsesReasoning(output []any) string {
	var parts []string
	for _, item := range output {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if kind, _ := obj["type"].(string); kind != responsesReasoningPartType {
			continue
		}
		for _, key := range []string{"summary", "content"} {
			for _, seg := range asAnyList(obj[key]) {
				if m, ok := seg.(map[string]any); ok {
					parts = append(parts, firstNonEmptyString(m, "text", "summary_text"))
				} else if s, ok := seg.(string); ok && strings.TrimSpace(s) != "" {
					parts = append(parts, s)
				}
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func asAnyList(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return nil
}

func responseOutputLimit(payload map[string]any) bool {
	details, _ := payload["incomplete_details"].(map[string]any)
	return details["reason"] == "max_output_tokens"
}

func parseResponsesReply(body []byte) (ProtocolReply, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return ProtocolReply{}, ErrInternal
	}
	if obj, _ := root["object"].(string); obj != "" && obj != responsesObjectName {
		return ProtocolReply{}, ErrInternal
	}
	if status, _ := root["status"].(string); status == responsesStatusFailed {
		return ProtocolReply{}, ErrInternal
	}

	usage := usageFromJSON(root["usage"])

	if responseOutputLimit(root) {
		return ProtocolReply{Usage: usage, Truncated: true}, nil
	}
	output, _ := root["output"].([]any)
	// 未知中止原因仍可返回可用正文，但不执行可能缺少参数的工具调用。
	var calls []aidto.ToolCall
	if root["status"] != "incomplete" {
		calls = parseResponsesToolCalls(output)
	}
	reasoning := parseResponsesReasoning(output)
	text := firstNonEmptyString(root, "output_text")
	if text == "" {
		text = parseResponsesOutputText(output)
	}
	if strings.TrimSpace(text) == "" && len(calls) == 0 {
		return ProtocolReply{Usage: usage}, ErrInternal
	}
	return ProtocolReply{Content: text, Reasoning: reasoning, ToolCalls: calls, Usage: usage, Incomplete: root["status"] == "incomplete"}, nil
}

func parseResponsesOutputText(output []any) string {
	var sb strings.Builder
	for _, item := range output {
		msg, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if kind, _ := msg["type"].(string); kind != "" && kind != responsesMessagePartType {
			continue
		}
		content, _ := msg["content"].([]any)
		for _, part := range content {
			piece, ok := part.(map[string]any)
			if !ok {
				continue
			}
			if kind, _ := piece["type"].(string); kind != responsesTextPartType {
				continue
			}
			if text, _ := piece["text"].(string); text != "" {
				if sb.Len() > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(text)
			}
		}
	}
	return sb.String()
}

func parseResponsesToolCalls(output []any) []aidto.ToolCall {
	var out []aidto.ToolCall
	for _, item := range output {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if kind, _ := obj["type"].(string); kind != responsesCallPartType {
			continue
		}
		name, _ := obj["name"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		args, _ := obj["arguments"].(string)
		id, _ := obj["call_id"].(string)
		out = append(out, aidto.ToolCall{ID: id, Name: name, Arguments: args})
	}
	return out
}

type StreamDelta struct {
	Text string

	Reasoning string

	Done bool

	Usage ReplyUsage
}

type streamAccumulator struct {
	text       strings.Builder
	reasoning  strings.Builder
	calls      map[int]*aidto.ToolCall
	order      []int
	usage      ReplyUsage
	done       bool
	truncated  bool
	incomplete bool
}

func newStreamAccumulator() *streamAccumulator {
	return &streamAccumulator{calls: map[int]*aidto.ToolCall{}}
}

func (a *streamAccumulator) Reply() ProtocolReply {
	calls := make([]aidto.ToolCall, 0, len(a.order))
	for _, idx := range a.order {
		call := a.calls[idx]
		if call == nil || strings.TrimSpace(call.Name) == "" {

			continue
		}
		calls = append(calls, *call)
	}
	return ProtocolReply{
		Content:    a.text.String(),
		Truncated:  a.truncated,
		Incomplete: a.incomplete || !a.done,
		Reasoning:  strings.TrimSpace(a.reasoning.String()),
		ToolCalls:  calls,
		Usage:      a.usage,
	}
}

func (a *streamAccumulator) isSilent() bool {
	return !a.done && !a.truncated && a.text.Len() == 0 && a.reasoning.Len() == 0 && len(a.calls) == 0
}

func (a *streamAccumulator) adoptProtocolReply(reply ProtocolReply) {
	a.truncated = reply.Truncated
	a.incomplete = reply.Incomplete
	a.text.Reset()
	a.text.WriteString(reply.Content)
	a.reasoning.Reset()
	a.reasoning.WriteString(reply.Reasoning)
	for i, c := range reply.ToolCalls {
		a.mergeCallPart(i, c.ID, c.Name, c.Arguments)
	}
	if reply.Usage.Reported {
		a.usage = reply.Usage
	}
	a.done = true
}

func (a *streamAccumulator) mergeCallPart(index int, id, name, args string) {
	call, ok := a.calls[index]
	if !ok {
		call = &aidto.ToolCall{}
		a.calls[index] = call
		a.order = append(a.order, index)
	}
	if id != "" {
		call.ID = id
	}
	if name != "" {
		call.Name += name
	}
	if args != "" {
		call.Arguments += args
	}
}

func feedChatChunk(data []byte, acc *streamAccumulator) (StreamDelta, bool) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return StreamDelta{}, false
	}
	if trimmed == streamDoneMarker {
		acc.done = true
		return StreamDelta{Done: true, Usage: acc.usage}, true
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(trimmed), &root); err != nil {

		return StreamDelta{}, false
	}

	if raw, ok := root["usage"]; ok && raw != nil {
		if u := usageFromJSON(raw); u.Reported {
			acc.usage = u
		}
	}
	choices, _ := root["choices"].([]any)
	if len(choices) == 0 {
		return StreamDelta{}, false
	}
	first, _ := choices[0].(map[string]any)
	if first["finish_reason"] == "content_filter" {
		acc.incomplete = true
	}
	if first["finish_reason"] == "length" {
		acc.truncated = true
	}
	delta, _ := first["delta"].(map[string]any)
	if delta == nil {

		delta, _ = first["message"].(map[string]any)
	}
	if delta == nil {
		return StreamDelta{}, false
	}

	text, _ := delta["content"].(string)
	reasoning := firstNonEmptyString(delta, "reasoning_content", "reasoning")
	if text != "" {
		acc.text.WriteString(text)
	}
	if reasoning != "" {
		acc.reasoning.WriteString(reasoning)
	}
	for _, part := range asAnyList(delta["tool_calls"]) {
		obj, ok := part.(map[string]any)
		if !ok {
			continue
		}
		fn, _ := obj["function"].(map[string]any)
		idx := 0
		switch v := obj["index"].(type) {
		case float64:
			idx = int(v)
		case int:
			idx = v
		}
		id, _ := obj["id"].(string)
		name, _ := fn["name"].(string)
		args, _ := fn["arguments"].(string)
		acc.mergeCallPart(idx, id, name, args)
	}
	return StreamDelta{Text: text, Reasoning: reasoning}, false
}

func feedResponsesEvent(event string, data []byte, acc *streamAccumulator) (StreamDelta, bool) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return StreamDelta{}, false
	}
	if trimmed == streamDoneMarker {
		acc.done = true
		return StreamDelta{Done: true, Usage: acc.usage}, true
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
		return StreamDelta{}, false
	}
	if event == "" {
		event, _ = root["type"].(string)
	}

	payload := root
	if sub, ok := root["response"].(map[string]any); ok {
		payload = sub
	}
	if responseOutputLimit(payload) {
		acc.truncated = true
	}
	if raw, ok := payload["usage"]; ok && raw != nil {
		if u := usageFromJSON(raw); u.Reported {
			acc.usage = u
		}
	}

	var fillerText, fillerThink string

	switch event {
	case responsesEventCompleted, responsesEventIncomplete:
		acc.incomplete = event == responsesEventIncomplete || payload["status"] == "incomplete"
		if !acc.truncated {
			output, _ := payload["output"].([]any)
			if !acc.incomplete {
				for i, c := range parseResponsesToolCalls(output) {
					acc.mergeCallPart(i, c.ID, c.Name, c.Arguments)
				}
			}
			if acc.text.Len() == 0 {
				full := firstNonEmptyString(payload, "output_text")
				if full == "" {
					full = strings.TrimSpace(parseResponsesOutputText(output))
				}
				if full != "" {
					acc.text.WriteString(full)
					fillerText = full
				}
			}
			if acc.reasoning.Len() == 0 {
				if think := strings.TrimSpace(parseResponsesReasoning(output)); think != "" {
					acc.reasoning.WriteString(think)
					fillerThink = think
				}
			}
		}
		acc.done = true
		return StreamDelta{Text: fillerText, Reasoning: fillerThink, Done: true, Usage: acc.usage}, true
	case responsesEventTextDelta:
		text, _ := root["delta"].(string)
		if text == "" {
			text, _ = root["text"].(string)
		}
		acc.text.WriteString(text)
		return StreamDelta{Text: text}, false
	case responsesEventReasoningDelta:
		text, _ := root["delta"].(string)
		if text == "" {
			text, _ = root["text"].(string)
		}
		acc.reasoning.WriteString(text)
		return StreamDelta{Reasoning: text}, false
	}
	return StreamDelta{}, false
}
