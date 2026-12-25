package upload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/logger"
	uploadprovider "go_wp/pkg/storage/upload/provider"
)

const (
	localProviderDefaultDir  = "public/storage"
	mimeSniffBytes           = 512
	dangerousScanPrefixBytes = 64 * 1024
)

type Config = uploadprovider.Config

// 内置安全白名单：当配置未显式指定允许列表时兜底使用，避免空配置退化为任意文件放行（fail-closed）。
var (
	builtinAllowedExtensions = []string{
		".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif",
		".pdf", ".txt", ".csv", ".xlsx", ".woff2",
	}
	builtinAllowedMIMETypes = []string{
		"image/jpeg", "image/png", "image/gif", "image/webp", "image/avif",
		"application/pdf", "text/plain", "text/csv",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"font/woff2",
	}
)

func defaultValidationRules() validationRules {
	exts := make(map[string]struct{}, len(builtinAllowedExtensions))
	for _, e := range builtinAllowedExtensions {
		exts[e] = struct{}{}
	}
	mimes := make(map[string]struct{}, len(builtinAllowedMIMETypes))
	for _, m := range builtinAllowedMIMETypes {
		mimes[m] = struct{}{}
	}
	return validationRules{
		maxSize:           10 * 1024 * 1024,
		allowedExtensions: exts,
		allowedMIMETypes:  mimes,
	}
}

var (
	stateMu         sync.RWMutex
	runtimeMu       sync.RWMutex
	inited          bool
	configSource    *Config
	defaultProvider = "local"
	providers       = map[string]*providerEntry{}
	uploadRules     = defaultValidationRules()

	mediaBaseURL string
)

type providerEntry struct {
	provider uploadprovider.Provider
	mu       sync.Mutex
	ready    bool
}

type validationRules struct {
	maxSize           int64
	allowedExtensions map[string]struct{}
	allowedMIMETypes  map[string]struct{}
}

type File = uploadprovider.File

type Request = uploadprovider.Request

type RuntimeConfig = uploadprovider.RuntimeConfig

type Result = uploadprovider.Result

type Client struct {
	provider string
	runtime  *RuntimeConfig
}

type Uploader struct {
	client  Client
	request Request
}

func Init(cfg Config) error {
	baseURL, err := uploadprovider.MediaBaseURL(cfg)
	if err != nil {
		return err
	}

	if err := registerBuiltinProviders(); err != nil {
		return err
	}

	selected := normalizeProvider(cfg.DefaultProvider)
	if selected == "" {
		selected = normalizeProvider(cfg.Provider)
	}
	if selected == "" {
		return fmt.Errorf("upload.default_provider 不能为空")
	}

	cfgCopy := cfg
	stateMu.Lock()
	configSource = &cfgCopy
	defaultProvider = selected
	mediaBaseURL = baseURL
	rules, err := parseValidationRules(cfgCopy)
	if err != nil {
		stateMu.Unlock()
		return err
	}
	uploadRules = rules
	inited = true
	_, ok := providers[selected]
	stateMu.Unlock()

	if !ok {
		stateMu.Lock()
		inited = false
		stateMu.Unlock()
		return fmt.Errorf("默认 provider=%s 不存在", selected)
	}

	if err := ensureProviderReady(selected); err != nil {
		stateMu.Lock()
		inited = false
		stateMu.Unlock()
		return err
	}

	return nil
}

func Close() error {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()

	stateMu.RLock()
	if !inited {
		stateMu.RUnlock()
		return nil
	}
	entries := make([]*providerEntry, 0, len(providers))
	for _, entry := range providers {
		entries = append(entries, entry)
	}
	stateMu.RUnlock()

	var closeErr error
	for _, entry := range entries {
		entry.mu.Lock()
		if entry.ready {
			if err := entry.provider.Close(); err != nil {
				closeErr = errors.Join(closeErr, err)
			}
			entry.ready = false
		}
		entry.mu.Unlock()
	}

	stateMu.Lock()
	inited = false
	configSource = nil
	mediaBaseURL = ""
	stateMu.Unlock()

	return closeErr
}

func IsInited() bool {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return inited
}

func LocalDir() string {
	stateMu.RLock()
	cfg := configSource
	stateMu.RUnlock()
	if cfg != nil {
		if dir := strings.TrimSpace(cfg.LocalDir); dir != "" {
			return filepath.Clean(dir)
		}
	}
	return filepath.Clean(localProviderDefaultDir)
}

// DefaultMaxSize 交当前生效的单文件大小上限（字节）：上传页据此说明限制。
func DefaultMaxSize() int64 {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return uploadRules.maxSize
}

// DefaultAllowedExtensions 交当前生效的允许扩展名列表（含前导点、去重、升序）。
func DefaultAllowedExtensions() []string {
	stateMu.RLock()
	raw := make([]string, 0, len(uploadRules.allowedExtensions))
	for ext := range uploadRules.allowedExtensions {
		raw = append(raw, ext)
	}
	stateMu.RUnlock()
	sort.Strings(raw)
	return raw
}

func BaseURL() string {
	stateMu.RLock()
	base := mediaBaseURL
	stateMu.RUnlock()
	return strings.TrimRight(base, "/")
}

func StorageKey(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.User != nil || strings.Contains(u, "\\") {
		return ""
	}
	if parsed.IsAbs() || parsed.Host != "" {
		base, baseErr := url.Parse(BaseURL())
		if baseErr != nil || base.Host == "" || !strings.EqualFold(parsed.Host, base.Host) || parsed.Scheme != base.Scheme {
			return ""
		}
		prefix := strings.TrimRight(base.Path, "/") + "/"
		if !strings.HasPrefix(parsed.Path, prefix) {
			return ""
		}
		u = strings.TrimPrefix(parsed.Path, prefix)
	} else {
		u = parsed.Path
	}
	key := strings.TrimLeft(u, "/")
	if rest, ok := strings.CutPrefix(key, "storage/"); ok {
		key = rest
	}
	if key == "" || key == ".." || strings.HasPrefix(key, "../") || path.Clean(key) != key || strings.Contains(key, "\x00") {
		return ""
	}
	return key
}

func StorageURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.User != nil || strings.ContainsAny(u, "\\\x00\r\n\t") {
		return ""
	}
	if parsed.IsAbs() || parsed.Host != "" {
		if parsed.Scheme == "" && parsed.Host != "" {
			parsed.Scheme = "https"
		}
		if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
			return ""
		}
		return parsed.String()
	}
	if strings.HasPrefix(parsed.Path, "/") && !strings.HasPrefix(parsed.Path, "/storage/") {
		// 站内自带的静态资产（组件示例图等）也是一等媒体来源：只放行 /static/，
		// 且拒绝路径穿越。其余站内绝对路径仍必须是媒体库地址，免得作者随手引用
		// 后台或内部端点当图片。
		if strings.HasPrefix(parsed.Path, "/static/") && !strings.Contains(parsed.Path, "..") {
			return parsed.String()
		}
		return ""
	}
	if key := StorageKey(u); key != "" && BaseURL() != "" {
		base, _ := url.Parse(BaseURL())
		base.Path += "/" + key
		base.RawQuery = parsed.RawQuery
		base.Fragment = parsed.Fragment
		return base.String()
	}
	return ""
}

func Ready() error {
	if !IsInited() {
		return fmt.Errorf("上传组件未初始化")
	}
	return nil
}

func Register(provider uploadprovider.Provider) error {
	if provider == nil {
		return fmt.Errorf("上传 provider 不能为空")
	}

	name := normalizeProvider(provider.Name())
	if name == "" {
		return fmt.Errorf("上传 provider 名称不能为空")
	}

	stateMu.Lock()
	providers[name] = &providerEntry{provider: provider}
	shouldInit := inited && configSource != nil
	stateMu.Unlock()

	if shouldInit {
		if err := ensureProviderReady(name); err != nil {
			return fmt.Errorf("初始化 provider=%s 失败: %w", name, err)
		}
	}

	return nil
}

func Upload(ctx context.Context, file File, req Request) (Result, error) {
	return uploadWithProvider(ctx, "", RuntimeConfig{}, file, req)
}

func Use(provider string) Client {
	return Client{provider: normalizeProvider(provider)}
}

func NewUploader(provider string, request Request) Uploader {
	return Uploader{
		client:  Use(provider),
		request: request,
	}
}

func (c Client) Upload(ctx context.Context, file File, req Request) (Result, error) {
	if c.runtime != nil {
		return uploadWithProvider(ctx, c.provider, *c.runtime, file, req)
	}
	return uploadWithProvider(ctx, c.provider, RuntimeConfig{}, file, req)
}

func (u Uploader) Upload(ctx context.Context, file File) (Result, error) {
	return u.client.Upload(ctx, file, u.request)
}

func uploadWithProvider(ctx context.Context, providerName string, runtime RuntimeConfig, file File, req Request) (Result, error) {
	runtimeMu.RLock()
	defer runtimeMu.RUnlock()

	provider, name, err := getProvider(providerName)
	if err != nil {
		return Result{}, err
	}

	runtime.Provider = name
	if name != "local" && !hasOnlineRuntimeConfig(runtime) {
		return Result{}, fmt.Errorf("上传配置缺失")
	}

	if file.Reader == nil {
		return Result{}, fmt.Errorf("上传文件为空")
	}

	sniffed := make([]byte, dangerousScanPrefixBytes)
	n, readErr := io.ReadFull(file.Reader, sniffed)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return Result{}, fmt.Errorf("读取上传文件失败: %w", readErr)
	}
	var prefix, head []byte
	if n > 0 {
		prefix = sniffed[:n]
		if n > mimeSniffBytes {
			head = prefix[:mimeSniffBytes]
		} else {
			head = prefix
		}
		if reason := detectDangerousContent(prefix); reason != "" {
			return Result{}, fmt.Errorf("上传内容被拒绝（疑似 %s 脚本文件）", reason)
		}
		file.Reader = io.MultiReader(bytes.NewReader(prefix), file.Reader)
	}
	if err := validateFile(file, head); err != nil {
		return Result{}, err
	}
	// 纯文本类在流式写入时继续检查后续内容，防止攻击者把危险标签藏在前 512/64KB 之后。
	if mime := effectiveMIME(file, head); isTextMIME(mime) {
		if reason := detectDangerousTextBody(prefix); reason != "" {
			return Result{}, fmt.Errorf("上传内容被拒绝（疑似 %s 脚本文件）", reason)
		}
		file.Reader = newDangerousTextGuardReader(file.Reader)
	}

	enforceMaxSize := uploadRules.maxSize > 0
	if enforceMaxSize {
		// 不信任调用方传入的 file.Size，统一在读取侧加 LimitReader(maxSize+1)。
		file.Reader = io.LimitReader(file.Reader, uploadRules.maxSize+1)
	}

	result, err := provider.Upload(ctx, runtime, file, req)
	if err != nil {
		return Result{}, err
	}
	if enforceMaxSize && result.Size > uploadRules.maxSize {
		if deleter, ok := provider.(uploadprovider.ObjectDeleter); ok && strings.TrimSpace(result.Key) != "" {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			if derr := deleter.Delete(cleanCtx, runtime, result.Key); derr != nil {
				logger.Scene("storage").With("key", result.Key).Error(derr, "清理超限上传文件失败")
			}
			cancel()
		}
		return Result{}, fmt.Errorf("上传文件大小超限: max=%d current=%d", uploadRules.maxSize, result.Size)
	}
	if strings.TrimSpace(result.Provider) == "" {
		result.Provider = name
	}

	return result, nil
}

func getProvider(providerName string) (uploadprovider.Provider, string, error) {
	stateMu.RLock()
	initialized := inited
	name := normalizeProvider(providerName)
	if name == "" {
		name = defaultProvider
	}
	entry, ok := providers[name]
	stateMu.RUnlock()

	if !initialized {
		return nil, "", fmt.Errorf("上传组件未初始化")
	}
	if !ok {
		return nil, "", fmt.Errorf("provider=%s 不存在", name)
	}
	if err := ensureProviderReady(name); err != nil {
		return nil, "", err
	}

	return entry.provider, name, nil
}

func ensureProviderReady(providerName string) error {
	stateMu.RLock()
	initialized := inited
	cfg := configSource
	entry, ok := providers[providerName]
	stateMu.RUnlock()

	if !initialized {
		return fmt.Errorf("上传组件未初始化")
	}
	if !ok {
		return fmt.Errorf("provider=%s 不存在", providerName)
	}
	if cfg == nil {
		return fmt.Errorf("上传配置无效")
	}

	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.ready {
		return nil
	}

	if err := entry.provider.Init(*cfg); err != nil {
		return fmt.Errorf("初始化 provider=%s 失败: %w", providerName, err)
	}
	entry.ready = true
	return nil
}

func hasOnlineRuntimeConfig(cfg RuntimeConfig) bool {
	if strings.TrimSpace(cfg.Endpoint) != "" {
		return true
	}
	if strings.TrimSpace(cfg.Bucket) != "" {
		return true
	}
	if strings.TrimSpace(cfg.Region) != "" {
		return true
	}
	if strings.TrimSpace(cfg.BaseURL) != "" {
		return true
	}
	if strings.TrimSpace(cfg.AccessKey) != "" {
		return true
	}
	if strings.TrimSpace(cfg.SecretKey) != "" {
		return true
	}
	return len(cfg.Extra) > 0
}

func normalizeProvider(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func parseValidationRules(cfg Config) (validationRules, error) {
	defaults := defaultValidationRules()
	rules := validationRules{
		maxSize:           defaults.maxSize,
		allowedExtensions: map[string]struct{}{},
		allowedMIMETypes:  map[string]struct{}{},
	}

	if raw := strings.TrimSpace(cfg.MaxSize); raw != "" {
		size, err := uploadprovider.ParseByteSize(raw)
		if err != nil {
			return validationRules{}, fmt.Errorf("upload.max_size 配置无效: %w", err)
		}
		rules.maxSize = size
	}

	for _, ext := range cfg.AllowedExtensions {
		normalized := strings.ToLower(strings.TrimSpace(ext))
		if normalized == "" {
			continue
		}
		if !strings.HasPrefix(normalized, ".") {
			normalized = "." + normalized
		}
		rules.allowedExtensions[normalized] = struct{}{}
	}
	if len(rules.allowedExtensions) == 0 {
		rules.allowedExtensions = defaults.allowedExtensions
	}

	for _, mimeType := range cfg.AllowedMIMETypes {
		normalized := strings.ToLower(strings.TrimSpace(mimeType))
		if normalized == "" {
			continue
		}
		rules.allowedMIMETypes[normalized] = struct{}{}
	}
	if len(rules.allowedMIMETypes) == 0 {
		rules.allowedMIMETypes = defaults.allowedMIMETypes
	}

	return rules, nil
}

func validateFile(file File, head []byte) error {
	if file.Size > 0 && uploadRules.maxSize > 0 && file.Size > uploadRules.maxSize {
		return fmt.Errorf("上传文件大小超限: max=%d current=%d", uploadRules.maxSize, file.Size)
	}

	// fail-closed：扩展名与 MIME 白名单任意一项为空时一律拒绝上传。
	if len(uploadRules.allowedExtensions) == 0 || len(uploadRules.allowedMIMETypes) == 0 {
		return fmt.Errorf("上传白名单未配置，拒绝上传")
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(file.Filename)))
	if _, ok := uploadRules.allowedExtensions[ext]; !ok {
		return fmt.Errorf("上传扩展名不允许: %s", ext)
	}

	if mime := effectiveMIME(file, head); mime == "" {
		return fmt.Errorf("上传 MIME 类型无法判定: %s", file.ContentType)
	} else if _, ok := uploadRules.allowedMIMETypes[mime]; !ok {
		return fmt.Errorf("上传 MIME 类型不允许: 声明=%s 实际=%s", file.ContentType, mime)
	}

	return nil
}

func DetectMIME(head []byte) string {
	if len(head) == 0 {
		return ""
	}
	detected := normalizeMIME(http.DetectContentType(head))
	if detected == "application/octet-stream" {
		return ""
	}
	return detected
}

func normalizeMIME(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(t, ";"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t
}

func effectiveMIME(file File, head []byte) string {
	if len(head) == 0 {
		return ""
	}
	detected := normalizeMIME(http.DetectContentType(head))
	if detected == "application/zip" {
		if ext := strings.ToLower(filepath.Ext(strings.TrimSpace(file.Filename))); ext == ".xlsx" {
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}
	}
	if detected != "" && detected != "application/octet-stream" {
		return detected
	}
	// 仅信任已知魔数识别结果，不再在 octet-stream 时回退信任客户端声明的 Content-Type。
	return detectMagicMIME(head)
}

func detectMagicMIME(head []byte) string {
	if len(head) >= 4 && bytes.Equal(head[:4], []byte("wOF2")) {
		return "font/woff2"
	}
	if len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")) {
		brand := string(head[8:12])
		if brand == "avif" || brand == "avis" || brand == "mif1" {
			return "image/avif"
		}
	}
	return ""
}

func isTextMIME(mime string) bool {
	return mime == "text/plain" || mime == "text/csv"
}

var dangerousTextMarkers = [][]byte{
	[]byte("<script"),
	[]byte("<svg"),
	[]byte("<!doctype html"),
	[]byte("<html"),
}

func detectDangerousTextBody(data []byte) string {
	lower := bytes.ToLower(data)
	for _, marker := range dangerousTextMarkers {
		if bytes.Contains(lower, marker) {
			return "html/svg/script"
		}
	}
	return ""
}

// dangerousTextGuardReader 在流式读取时保留跨分片边界的尾巴，防止危险标记被拆跨 Read 边界绕过。
type dangerousTextGuardReader struct {
	r    io.Reader
	tail []byte
}

func newDangerousTextGuardReader(r io.Reader) *dangerousTextGuardReader {
	return &dangerousTextGuardReader{r: r}
}

func (g *dangerousTextGuardReader) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if n > 0 {
		const keep = 32
		combined := make([]byte, len(g.tail)+n)
		copy(combined, g.tail)
		copy(combined[len(g.tail):], p[:n])
		if reason := detectDangerousTextBody(combined); reason != "" {
			return 0, fmt.Errorf("上传内容被拒绝（疑似 %s 脚本文件）", reason)
		}
		if len(combined) > keep {
			g.tail = append(g.tail[:0], combined[len(combined)-keep:]...)
		} else {
			g.tail = append(g.tail[:0], combined...)
		}
	}
	return n, err
}

func detectDangerousContent(head []byte) string {
	sniff := head
	if len(sniff) > mimeSniffBytes {
		sniff = sniff[:mimeSniffBytes]
	}
	detected := http.DetectContentType(sniff)
	mediaType := detected
	if i := strings.Index(mediaType, ";"); i >= 0 {
		mediaType = strings.TrimSpace(mediaType[:i])
	}
	switch mediaType {
	case "text/html", "application/xhtml+xml", "text/javascript", "application/javascript", "image/svg+xml":
		return mediaType
	}

	trimmed := bytes.TrimLeft(head, " \t\r\n\x00\xEF\xBB\xBF")
	lower := bytes.ToLower(trimmed)
	switch {
	case bytes.HasPrefix(lower, []byte("<?xml")),
		bytes.HasPrefix(lower, []byte("<svg")),
		bytes.HasPrefix(lower, []byte("<!doctype")),
		bytes.HasPrefix(lower, []byte("<html")),
		bytes.HasPrefix(lower, []byte("<script")):
		return "html/svg/xml"
	}
	return ""
}

func registerBuiltinProviders() error {
	if err := Register(uploadprovider.NewLocalProvider()); err != nil {
		return err
	}
	if err := Register(uploadprovider.NewQiniuProvider()); err != nil {
		return err
	}
	return nil
}
