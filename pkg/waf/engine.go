package waf

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
	"github.com/corazawaf/coraza-coreruleset/crs/v4"
	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/debuglog"
	"github.com/corazawaf/coraza/v3/experimental"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/jcchavezs/mergefs"
)

const (
	maxMetadataBytes = 64 << 10
	maxHeaders       = 128
	maxMatches       = 64
)

// Prepared 是已验证、编译成功且可直接安装的不可变策略。
// service 可以先准备，再持久化配置；只有事务提交成功后才安装。
type Prepared struct {
	config Config
	rules  coraza.WAF
}

type Engine struct {
	current  atomic.Pointer[Prepared]
	requests atomic.Uint64
	matched  atomic.Uint64
	skipped  atomic.Uint64
	errors   atomic.Uint64
}

func (c Config) Validate() error {
	if c.BodyLimit < MinBodyLimit || c.BodyLimit > MaxBodyLimit {
		return fmt.Errorf("waf: 正文检查上限必须在 %d 与 %d 字节之间", MinBodyLimit, MaxBodyLimit)
	}
	if c.ParanoiaLevel < 1 || c.ParanoiaLevel > 4 {
		return fmt.Errorf("waf: 规则等级必须在 1 与 4 之间")
	}
	return nil
}

func New(config Config) (*Engine, error) {
	p, err := Prepare(config)
	if err != nil {
		return nil, err
	}
	e := &Engine{}
	e.Install(p)
	return e, nil
}

func Prepare(config Config) (*Prepared, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	p := &Prepared{config: config}
	if !config.Enabled {
		return p, nil
	}
	rules, err := build(config)
	if err != nil {
		return nil, err
	}
	p.rules = rules
	// Coraza 按实例登记共享匹配器的所有者。旧策略及未安装的候选策略
	// 不再可达时解除登记，不能在切换时关闭仍由其他引擎持有的策略。
	if closer, ok := rules.(experimental.WAFCloser); ok {
		runtime.AddCleanup(p, releaseRules, closer)
	}
	return p, nil
}

func releaseRules(closer experimental.WAFCloser) {
	if err := closer.Close(); err != nil {
		log.Printf("waf: 释放共享规则缓存失败: %v", err)
	}
}

// Coraza 3.9 的 Noop 仍会格式化事务和链式规则的上下文字段。
// 静默时复用同一个日志器，显式切换日志级别或输出仍交给 Coraza。
type quietLogger struct{ debuglog.Logger }

func (l *quietLogger) With(...debuglog.ContextField) debuglog.Logger { return l }

func build(config Config) (coraza.WAF, error) {
	// 原生审计、错误回调和调试日志均关闭，事件仅通过受限的规则事实返回。
	// 不装载响应检查阶段，不会包装或缓冲 SSE、下载和 WebSocket。
	directives := fmt.Sprintf(`Include @coraza.conf-recommended
SecRuleEngine DetectionOnly
SecAuditEngine Off
SecResponseBodyAccess Off
SecRequestBodyAccess On
SecRequestBodyLimit %d
SecRequestBodyInMemoryLimit %d
SecRequestBodyJsonDepthLimit 64
SecArgumentsLimit 1000
Include @crs-setup.conf.example
SecAction "id:1000001,phase:1,pass,nolog,setvar:tx.blocking_paranoia_level=%d,setvar:tx.detection_paranoia_level=%d"
Include @owasp_crs/*.conf
`, config.BodyLimit, config.BodyLimit, config.ParanoiaLevel, config.ParanoiaLevel)
	engine, err := coraza.NewWAF(coraza.NewWAFConfig().
		WithRootFS(mergefs.Merge(corazaconf.FS, crs.FS)).
		WithDebugLogger(&quietLogger{debuglog.Noop()}).
		WithErrorCallback(func(types.MatchedRule) {}).
		WithDirectives(directives))
	if err != nil {
		return nil, fmt.Errorf("waf: 编译观察规则失败: %w", err)
	}
	return engine, nil
}

func (e *Engine) Install(prepared *Prepared) {
	if e != nil && prepared != nil {
		e.current.Store(prepared)
	}
}

func (e *Engine) Apply(config Config) error {
	if e == nil {
		return fmt.Errorf("waf: 引擎未初始化")
	}
	if old := e.current.Load(); old != nil && old.config == config {
		return nil
	}
	p, err := Prepare(config)
	if err != nil {
		return err
	}
	e.Install(p)
	return nil
}

func (e *Engine) Snapshot() Status {
	s := Status{EngineVersion: engineVersion, CRSVersion: crs.Version}
	if e == nil {
		return s
	}
	if p := e.current.Load(); p != nil {
		s.Config = p.config
	}
	s.Requests, s.Matched, s.Skipped, s.Errors = e.requests.Load(), e.matched.Load(), e.skipped.Load(), e.errors.Load()
	return s
}

// Inspect 只返回观察结果；中断指令不会转化为 HTTP 拒绝。
// 它仅暂存有界请求正文，所有已读字节和读取错误都回放给下游。
func (e *Engine) Inspect(req *http.Request, metadata Metadata) (result Result) {
	result = Result{Metadata: cleanMetadata(metadata), Time: time.Now().UTC(), BodyInspection: BodyInspectionDisabled}
	if req != nil {
		result.Method = bounded(req.Method, 16)
	}
	if e == nil {
		return result
	}
	p := e.current.Load()
	if p == nil || !p.config.Enabled {
		return result
	}
	e.requests.Add(1)
	defer func() {
		if recover() != nil {
			result.Error = true
			result.BodyInspection = BodyInspectionEngineError
		}
		if len(result.Matches) > 0 {
			e.matched.Add(1)
		}
		if result.BodyInspection != BodyInspectionNone && result.BodyInspection != BodyInspectionFull {
			e.skipped.Add(1)
		}
		if result.Error {
			e.errors.Add(1)
		}
	}()
	if req == nil || req.URL == nil {
		result.BodyInspection, result.Error = BodyInspectionEngineError, true
		return result
	}
	if !metadataWithinLimit(req) {
		result.BodyInspection = BodyInspectionMetadataLimit
		return result
	}
	if req.Context().Err() != nil {
		result.BodyInspection, result.Error = BodyInspectionReadError, true
		return result
	}
	result.BodyInspection = bodyCoverage(req, p.config.BodyLimit)
	var data []byte
	if result.BodyInspection == BodyInspectionFull {
		var err error
		data, err = readReplay(req, p.config.BodyLimit)
		if err != nil {
			result.BodyInspection, result.Error = BodyInspectionReadError, true
			data = nil
		} else if int64(len(data)) > p.config.BodyLimit {
			result.BodyInspection = BodyInspectionTooLarge
			data = nil
		}
	}
	defer runtime.KeepAlive(p)
	tx := p.rules.NewTransaction()
	defer func() {
		if err := tx.Close(); err != nil {
			result.Error = true
		}
	}()
	// 即使日志阶段异常，独立关闭动作仍释放临时缓冲。
	defer tx.ProcessLogging()
	tx.ProcessConnection(result.ClientIP, 0, "", 0)
	// 固定版本的 ProcessURI 已解析 query；不得再次 AddGetRequestArgument 导致重复值。
	tx.ProcessURI(req.URL.RequestURI(), req.Method, req.Proto)
	tx.SetServerName(req.Host)
	tx.AddRequestHeader("Host", req.Host)
	for name, values := range req.Header {
		for _, value := range values {
			tx.AddRequestHeader(name, value)
		}
	}
	if req.ContentLength >= 0 && req.Header.Get("Content-Length") == "" && req.Body != nil && req.Body != http.NoBody {
		tx.AddRequestHeader("Content-Length", strconv.FormatInt(req.ContentLength, 10))
	}
	tx.ProcessRequestHeaders()
	// Coraza 3.9.0 在正文缓冲为空时与关闭正文访问一样，仍执行第二阶段规则。
	// 只传递已完成检查的有界数据，不把原始请求流交给引擎。
	if result.BodyInspection == BodyInspectionFull && len(data) > 0 {
		if _, _, err := tx.WriteRequestBody(data); err != nil {
			result.Error = true
		}
	}
	if _, err := tx.ProcessRequestBody(); err != nil {
		result.Error = true
	}
	seen := make(map[int]bool)
	for rule := range matchedRuleMetadata(tx) {
		severity := int(rule.Severity())
		// CRS 的初始化、跳转和评分汇总也会命中；未声明严重度的控制规则不算安全发现。
		if severity < 0 || severity > 7 || seen[rule.ID()] {
			continue
		}
		seen[rule.ID()] = true
		result.Matches = append(result.Matches, Match{ID: rule.ID(), Severity: severity})
		if len(result.Matches) == maxMatches {
			break
		}
	}
	sort.Slice(result.Matches, func(i, j int) bool { return result.Matches[i].ID < result.Matches[j].ID })
	return result
}

// 本地 Coraza 可以只遍历规则元数据；其他实现沿用公开事务接口。
func matchedRuleMetadata(tx types.Transaction) func(func(types.RuleMetadata) bool) {
	if reader, ok := tx.(interface {
		MatchedRuleMetadata(func(types.RuleMetadata) bool)
	}); ok {
		return reader.MatchedRuleMetadata
	}
	return func(yield func(types.RuleMetadata) bool) {
		for _, match := range tx.MatchedRules() {
			if !yield(match.Rule()) {
				return
			}
		}
	}
}

func metadataWithinLimit(req *http.Request) bool {
	size := len(req.Method) + len(req.Proto) + len(req.Host) + len(req.URL.Path) + len(req.URL.RawPath) + len(req.URL.RawQuery)
	count := 0
	for name, values := range req.Header {
		for _, value := range values {
			count++
			size += len(name) + len(value)
			if count > maxHeaders || size > maxMetadataBytes {
				return false
			}
		}
	}
	return size <= maxMetadataBytes
}

func bodyCoverage(req *http.Request, limit int64) string {
	// 上游请求体限制器可能包装 http.NoBody，应按 HTTP framing 判断无正文。
	if req.Body == nil || req.Body == http.NoBody || (req.ContentLength == 0 && len(req.TransferEncoding) == 0) {
		return BodyInspectionNone
	}
	contentType, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil {
		return BodyInspectionUnsupported
	}
	if strings.HasPrefix(contentType, "multipart/") {
		return BodyInspectionMultipart
	}
	if req.ContentLength > limit {
		return BodyInspectionTooLarge
	}
	if contentType != "application/json" && contentType != "application/x-www-form-urlencoded" && !(strings.HasPrefix(contentType, "application/") && strings.HasSuffix(contentType, "+json")) {
		return BodyInspectionUnsupported
	}
	return BodyInspectionFull
}

var engineVersion = dependencyVersion("github.com/corazawaf/coraza/v3")

func dependencyVersion(path string) string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == path {
				// 本地替换显示为 (devel) 或空版本，沿用 go.mod 锁定的上游版本。
				if dep.Replace != nil && dep.Replace.Version != "" && dep.Replace.Version != "(devel)" {
					return dep.Replace.Version
				}
				return dep.Version
			}
		}
	}
	return "unknown"
}

type replayBody struct {
	io.Reader
	io.Closer
}

type replayError struct{ err error }

func (r *replayError) Read([]byte) (int, error) {
	if r.err == nil {
		return 0, io.EOF
	}
	err := r.err
	r.err = nil
	return 0, err
}

func readReplay(req *http.Request, limit int64) ([]byte, error) {
	original := req.Body
	data, err := io.ReadAll(io.LimitReader(original, limit+1))
	readers := []io.Reader{bytes.NewReader(data)}
	if err != nil {
		readers = append(readers, &replayError{err: err})
	}
	readers = append(readers, original)
	req.Body = &replayBody{Reader: io.MultiReader(readers...), Closer: original}
	return data, err
}

func cleanMetadata(metadata Metadata) Metadata {
	route, _, _ := strings.Cut(metadata.Route, "?")
	if route == "" {
		route = "__unmatched__"
	}
	country := metadata.CountryCode
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		country = ""
	}
	return Metadata{RequestID: bounded(metadata.RequestID, 128), Route: bounded(route, 512), ClientIP: bounded(metadata.ClientIP, 64), CountryCode: country}
}

func bounded(value string, limit int) string {
	if len(value) > limit {
		value = value[:limit]
	}
	return strings.ToValidUTF8(value, "")
}
