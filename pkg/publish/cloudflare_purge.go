package publish

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

const (
	defaultCloudflareAPIBase  = "https://api.cloudflare.com/client/v4"
	defaultPurgeDebounce      = time.Second
	cloudflareMaxFilesPerCall = 30
	maxPendingURLsPerZone     = 10000
	purgeRequestTimeout       = 10 * time.Second
	shutdownFlushTimeout      = 5 * time.Second
)

// CloudflareConfig 描述 Cloudflare 边缘缓存主动刷新配置。
type CloudflareConfig struct {
	Enabled  bool
	APIToken string
	ZoneID   string
	ZoneMap  map[string]string
	Scheme   string
	Debounce time.Duration
	APIBase  string
}

type zonePending struct {
	purgeAll bool
	urls     map[string]struct{}
}

// CloudflarePurger 对发布/回滚产生的 URL 变更做非阻塞聚合防抖，并按 Cloudflare API
// 单次 ≤30 URL 的上限批量异步刷新边缘缓存；支持运行期热重载配置，未启用时零开销。
type CloudflarePurger struct {
	client *http.Client

	mu      sync.Mutex
	cfg     CloudflareConfig
	apiBase string
	scheme  string
	zoneMap map[string]string
	pending map[string]*zonePending
	wake    chan struct{}
}

func normalizeCloudflareConfig(cfg CloudflareConfig) (CloudflareConfig, string, string, map[string]string) {
	apiBase := strings.TrimRight(strings.TrimSpace(cfg.APIBase), "/")
	if apiBase == "" {
		apiBase = defaultCloudflareAPIBase
	}
	scheme := strings.ToLower(strings.TrimSpace(cfg.Scheme))
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = defaultPurgeDebounce
	}
	zm := make(map[string]string, len(cfg.ZoneMap))
	for k, v := range cfg.ZoneMap {
		host := strings.ToLower(strings.TrimSpace(k))
		zid := strings.TrimSpace(v)
		if host != "" && zid != "" {
			zm[host] = zid
		}
	}
	cfg.APIToken = strings.TrimSpace(cfg.APIToken)
	cfg.ZoneID = strings.TrimSpace(cfg.ZoneID)
	return cfg, apiBase, scheme, zm
}

// NewCloudflarePurger 构造异步 Cloudflare 缓存刷新器。
func NewCloudflarePurger(cfg CloudflareConfig, client *http.Client) *CloudflarePurger {
	if client == nil {
		client = &http.Client{
			Transport: httpclient.NewSafeTransport(false, purgeRequestTimeout),
			Timeout:   purgeRequestTimeout,
		}
	}
	norm, apiBase, scheme, zm := normalizeCloudflareConfig(cfg)
	return &CloudflarePurger{
		client:  client,
		cfg:     norm,
		apiBase: apiBase,
		scheme:  scheme,
		zoneMap: zm,
		pending: make(map[string]*zonePending),
		wake:    make(chan struct{}, 1),
	}
}

// Reconfigure 在运行期热更新 Cloudflare 刷新配置（无需重启进程或后台协程）。
func (p *CloudflarePurger) Reconfigure(cfg CloudflareConfig) {
	if p == nil {
		return
	}
	norm, apiBase, scheme, zm := normalizeCloudflareConfig(cfg)
	p.mu.Lock()
	p.cfg = norm
	p.apiBase = apiBase
	p.scheme = scheme
	p.zoneMap = zm
	if !p.enabledLocked() {
		p.pending = make(map[string]*zonePending)
	}
	p.mu.Unlock()
}

func (p *CloudflarePurger) enabledLocked() bool {
	if p == nil || !p.cfg.Enabled || p.cfg.APIToken == "" {
		return false
	}
	return p.cfg.ZoneID != "" || len(p.zoneMap) > 0
}

// Enabled 返回当前刷新器是否具备有效配置并已启用。
func (p *CloudflarePurger) Enabled() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enabledLocked()
}

func (p *CloudflarePurger) resolveZoneLocked(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.IndexByte(h, ':'); idx >= 0 {
		h = h[:idx]
	}
	h = strings.TrimSuffix(h, ".")
	if h != "" && len(p.zoneMap) > 0 {
		if zid, ok := p.zoneMap[h]; ok {
			return zid
		}
		for rest := h; ; {
			dot := strings.IndexByte(rest, '.')
			if dot < 0 {
				break
			}
			rest = rest[dot+1:]
			if zid, ok := p.zoneMap[rest]; ok {
				return zid
			}
		}
	}
	return p.cfg.ZoneID
}

// ResolveZone 按域名解析 Cloudflare Zone ID：先精确匹配 zone_map，再按父域名后缀匹配，最后回退默认 zone_id。
func (p *CloudflarePurger) ResolveZone(host string) string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.resolveZoneLocked(host)
}

// BuildURLs 按站点绑定域名与发布路径构造完整待刷新 URL 列表（去重，非根路径同时覆盖无尾斜杠与带尾斜杠形态）。
func (p *CloudflarePurger) BuildURLs(domains []string, paths []string) []string {
	if p == nil || len(domains) == 0 || len(paths) == 0 {
		return nil
	}
	p.mu.Lock()
	scheme := p.scheme
	p.mu.Unlock()
	seen := make(map[string]struct{}, len(domains)*len(paths)*2)
	out := make([]string, 0, len(domains)*len(paths)*2)
	add := func(raw string) {
		if _, ok := seen[raw]; ok {
			return
		}
		seen[raw] = struct{}{}
		out = append(out, raw)
	}
	for _, rawHost := range domains {
		host := strings.ToLower(strings.TrimSpace(rawHost))
		if host == "" {
			continue
		}
		base := scheme + "://" + host
		for _, rawPath := range paths {
			path := strings.TrimSpace(rawPath)
			if path == "" || path == "/" {
				add(base + "/")
				continue
			}
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			trimmed := strings.TrimRight(path, "/")
			if trimmed == "" {
				add(base + "/")
				continue
			}
			add(base + trimmed)
			add(base + trimmed + "/")
		}
	}
	return out
}

// Enqueue 将需要刷新的完整 URL 非阻塞入队；未启用或无匹配 Zone 时直接跳过。
func (p *CloudflarePurger) Enqueue(rawURLs ...string) {
	if p == nil || len(rawURLs) == 0 {
		return
	}
	enqueued := false
	p.mu.Lock()
	if !p.enabledLocked() {
		p.mu.Unlock()
		return
	}
	for _, raw := range rawURLs {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Host == "" {
			continue
		}
		zid := p.resolveZoneLocked(parsed.Host)
		if zid == "" {
			continue
		}
		bucket := p.pending[zid]
		if bucket == nil {
			bucket = &zonePending{urls: make(map[string]struct{})}
			p.pending[zid] = bucket
		}
		if bucket.purgeAll {
			enqueued = true
			continue
		}
		bucket.urls[u] = struct{}{}
		if len(bucket.urls) > maxPendingURLsPerZone {
			bucket.purgeAll = true
			bucket.urls = nil
		}
		enqueued = true
	}
	p.mu.Unlock()
	if enqueued {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

// Start 启动聚合防抖刷新协程并返回阻塞等待排空退出的 stop 函数（适配 lifecycle.BackgroundTask）。
// 未启用时协程在 channel 上零 CPU 休眠，支持后台系统设置热开启后立即生效。
func (p *CloudflarePurger) Start(ctx context.Context) func() {
	if p == nil {
		return func() {}
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.loop(runCtx)
	}()
	return func() {
		cancel()
		<-done
	}
}

func (p *CloudflarePurger) currentDebounce() time.Duration {
	p.mu.Lock()
	d := p.cfg.Debounce
	p.mu.Unlock()
	if d <= 0 {
		return defaultPurgeDebounce
	}
	return d
}

func (p *CloudflarePurger) loop(ctx context.Context) {
	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerC = nil
		}
	}
	defer stopTimer()

	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), shutdownFlushTimeout)
			p.Flush(flushCtx)
			cancel()
			return
		case <-p.wake:
			if timer == nil {
				timer = time.NewTimer(p.currentDebounce())
				timerC = timer.C
			}
		case <-timerC:
			stopTimer()
			p.Flush(ctx)
		}
	}
}

// Flush 立即将当前队列中的待刷新 URL 按 Zone 分批提交至 Cloudflare Purge Cache API。
func (p *CloudflarePurger) Flush(ctx context.Context) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if !p.enabledLocked() || len(p.pending) == 0 {
		p.mu.Unlock()
		return
	}
	batch := p.pending
	p.pending = make(map[string]*zonePending)
	apiBase := p.apiBase
	apiToken := p.cfg.APIToken
	p.mu.Unlock()

	for zoneID, bucket := range batch {
		if bucket == nil {
			continue
		}
		if bucket.purgeAll {
			p.sendPurge(ctx, apiBase, apiToken, zoneID, map[string]any{"purge_everything": true}, -1)
			continue
		}
		if len(bucket.urls) == 0 {
			continue
		}
		urls := make([]string, 0, len(bucket.urls))
		for u := range bucket.urls {
			urls = append(urls, u)
		}
		sort.Strings(urls)
		for i := 0; i < len(urls); i += cloudflareMaxFilesPerCall {
			end := i + cloudflareMaxFilesPerCall
			if end > len(urls) {
				end = len(urls)
			}
			chunk := urls[i:end]
			p.sendPurge(ctx, apiBase, apiToken, zoneID, map[string]any{"files": chunk}, len(chunk))
		}
	}
}

func (p *CloudflarePurger) sendPurge(ctx context.Context, apiBase, apiToken, zoneID string, payload map[string]any, count int) {
	started := time.Now()
	log := logger.Scene("cdn").With("zone_id", zoneID).With("urls", count)
	body, err := json.Marshal(payload)
	if err != nil {
		log.Error(err, "编码缓存刷新请求失败")
		return
	}
	endpoint := fmt.Sprintf("%s/zones/%s/purge_cache", apiBase, url.PathEscape(zoneID))
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				log.With("elapsed_ms", time.Since(started).Milliseconds()).Warn("缓存刷新重试已取消")
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
		status, err := p.requestPurge(ctx, endpoint, apiToken, body)
		entry := log.With("attempt", attempt).With("status", status).With("elapsed_ms", time.Since(started).Milliseconds())
		if err == nil {
			entry.Info("Cloudflare 已接受缓存刷新请求")
			return
		}
		entry.Error(err, "Cloudflare 缓存刷新请求未获确认")
		if ctx.Err() != nil || (status != 0 && status != http.StatusTooManyRequests && status < 500) {
			return
		}
	}
}

// API 受理不代表边缘已更新。返回固定错误，避免在日志中记录请求地址和原始回执。
func (p *CloudflarePurger) requestPurge(ctx context.Context, endpoint, token string, body []byte) (int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, purgeRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("缓存刷新请求地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if reqCtx.Err() != nil {
			return 0, reqCtx.Err()
		}
		return 0, errors.New("发送缓存刷新请求失败")
	}
	const limit = 64 << 10
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var problem error
	if readErr != nil {
		problem = errors.New("读取刷新回执失败")
	}
	if err := resp.Body.Close(); err != nil {
		problem = errors.Join(problem, errors.New("关闭刷新回执失败"))
	}
	code := resp.StatusCode
	if problem != nil {
		return code, problem
	}
	if code < 200 || code >= 300 {
		return code, errors.New("缓存刷新响应状态异常")
	}
	var ack struct {
		Success bool `json:"success"`
	}
	if len(raw) > limit || json.Unmarshal(raw, &ack) != nil {
		return code, errors.New("缓存刷新回执无效")
	}
	if !ack.Success {
		return code, errors.New("缓存刷新未被接受")
	}
	return code, nil
}
