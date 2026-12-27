package aiservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"sync"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/enums"
)

var (
	browserKeyPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	browserMissing    = aienums.Err(aienums.ErrBrowserLink)
	browserExpired    = aienums.Err(aienums.ErrBrowserTask)
	browserBusy       = aienums.Err(aienums.ErrBrowserBusy)
)

const (
	browserResultLimit = 32 << 20
	browserHTMLLimit   = 36 << 20
	browserClaimWait   = 12 * time.Second
	browserJobTimeout  = 30 * time.Second
)

// 每个进程内同一账号最多一个活跃请求、一个长轮询和一份在途回传。只在内存中保存单次令牌。
type browserHub struct {
	mu    sync.Mutex
	links map[int64]*browserLink
	polls map[int64]chan struct{}
	used  map[[32]byte]time.Time
}
type browserLink struct {
	hub          *browserHub
	ctx          context.Context
	cancel       context.CancelFunc
	scope        overviewScope
	resolvedSite string
	key          [32]byte
	render       bool
	pending      *browserJob
	uploading    bool
	failed       bool
	tab          browserTab
}
type browserJob struct {
	ctx     context.Context
	task    aidto.BrowserJobResp
	claimed bool
	reply   chan []byte
}
type browserSessionKey struct{}

func (h *browserHub) signal(uid int64) {
	if ch := h.polls[uid]; ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (h *browserHub) open(ctx context.Context, scope overviewScope, key string, render bool) (*browserLink, error) {
	if scope.Owner <= 0 || !browserKeyPattern.MatchString(key) || ctx.Err() != nil {
		return nil, browserMissing
	}
	hash := sha256.Sum256([]byte(key))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.links == nil {
		h.links = make(map[int64]*browserLink)
		h.used = make(map[[32]byte]time.Time)
	}
	now := time.Now()
	for k, expiry := range h.used {
		if now.After(expiry) {
			delete(h.used, k)
		}
	}
	if _, ok := h.used[hash]; ok {
		return nil, browserExpired
	}
	if len(h.used) >= 4096 || len(h.links) >= 24 || h.links[scope.Owner] != nil {
		return nil, browserBusy
	}
	parent, cancel := context.WithTimeout(ctx, 10*time.Minute)
	link := &browserLink{hub: h, ctx: parent, cancel: cancel, scope: scope, key: hash, render: render}
	h.links[scope.Owner] = link
	h.used[hash] = now.Add(15 * time.Minute)
	h.signal(scope.Owner)
	context.AfterFunc(parent, link.close)
	return link, nil
}

// 空站点由页面预演解析。客户端仍按原通道领取，服务端按解析结果复核候选页资格。
func (l *browserLink) bindResolvedSite(site string) {
	l.hub.mu.Lock()
	defer l.hub.mu.Unlock()
	l.resolvedSite = site
}
func (l *browserLink) active() bool {
	l.hub.mu.Lock()
	defer l.hub.mu.Unlock()
	return l.ctx.Err() == nil && !l.failed
}
func (l *browserLink) close() {
	l.cancel()
	h := l.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.links[l.scope.Owner] == l {
		delete(h.links, l.scope.Owner)
		l.pending = nil
		h.signal(l.scope.Owner)
	}
}

func (l *browserLink) exchange(ctx context.Context, task aidto.BrowserJobResp) ([]byte, error) {
	if ctx.Err() != nil || l.ctx.Err() != nil || l.render != (task.Action == "render") {
		return nil, browserExpired
	}
	if len(task.HTML) > browserHTMLLimit {
		return nil, documentTooLarge()
	}
	var token [32]byte
	rand.Read(token[:])
	task.Token = hex.EncodeToString(token[:])
	bounded, cancel := context.WithTimeout(ctx, browserJobTimeout)
	defer cancel()
	j := &browserJob{ctx: bounded, task: task, reply: make(chan []byte, 1)}
	h := l.hub
	h.mu.Lock()
	if l.pending != nil || h.links[l.scope.Owner] != l || l.failed {
		h.mu.Unlock()
		return nil, browserExpired
	}
	l.pending = j
	h.signal(l.scope.Owner)
	h.mu.Unlock()
	var result []byte
	select {
	case <-l.ctx.Done():
	case <-bounded.Done():
	case result = <-j.reply:
	}
	h.mu.Lock()
	if l.pending == j {
		l.pending = nil
	}
	if len(result) == 0 {
		l.failed = true
	}
	h.mu.Unlock()
	if l.ctx.Err() != nil || bounded.Err() != nil || len(result) == 0 {
		return nil, browserMissing
	}
	return result, nil
}

func (l *browserLink) matches(uid int64, q aidto.BrowserClaimReq) bool {
	return l != nil && l.ctx.Err() == nil && l.scope == (overviewScope{uid, q.ProjectID, q.SiteID}) && l.key == sha256.Sum256([]byte(q.BrowserKey))
}

func (h *browserHub) claim(ctx context.Context, uid int64, q aidto.BrowserClaimReq) (*aidto.BrowserJobResp, error) {
	h.mu.Lock()
	if h.polls == nil {
		h.polls = make(map[int64]chan struct{})
	}
	if uid <= 0 || !browserKeyPattern.MatchString(q.BrowserKey) {
		h.mu.Unlock()
		return nil, browserExpired
	}
	if h.polls[uid] != nil || len(h.polls) >= 48 {
		h.mu.Unlock()
		return nil, browserBusy
	}
	ch := make(chan struct{}, 1)
	h.polls[uid] = ch
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.polls, uid); h.mu.Unlock() }()
	deadline := time.NewTimer(browserClaimWait)
	defer deadline.Stop()
	for {
		h.mu.Lock()
		link := h.links[uid]
		if ctx.Err() != nil {
			h.mu.Unlock()
			return nil, browserExpired
		}
		if link == nil {
			if _, known := h.used[sha256.Sum256([]byte(q.BrowserKey))]; known {
				h.mu.Unlock()
				return nil, browserExpired
			}
		} else {
			if !link.matches(uid, q) || link.failed {
				h.mu.Unlock()
				return nil, browserExpired
			}
			if job := link.pending; job != nil {
				if job.claimed || job.ctx.Err() != nil {
					h.mu.Unlock()
					return nil, browserExpired
				}
				job.claimed = true
				result := job.task
				h.mu.Unlock()
				return &result, nil
			}
		}
		h.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, browserExpired
		case <-deadline.C:
			return &aidto.BrowserJobResp{}, nil
		}
	}
}

func (h *browserHub) submit(uid int64, req *aidto.BrowserResultReq) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	link := h.links[uid]
	if !link.matches(uid, req.BrowserClaimReq) || link.failed {
		return browserExpired
	}
	job := link.pending
	if job == nil || !job.claimed || job.task.Token != req.Token || job.ctx.Err() != nil {
		return browserExpired
	}
	if len(req.Result) > browserResultLimit || !link.render && len(req.Result) > 64<<10 {
		return documentTooLarge()
	}
	link.pending = nil
	if req.OK {
		job.reply <- req.Result
	} else {
		job.reply <- nil
	}
	return nil
}

func (s *Service) browserAccess(ctx context.Context, uid int64, q aidto.BrowserClaimReq, token string) error {
	h := &s.browser
	h.mu.Lock()
	l := h.links[uid]
	if !l.matches(uid, q) || l.pending == nil || !l.pending.claimed || l.pending.task.Token != token || l.pending.ctx.Err() != nil {
		h.mu.Unlock()
		return browserExpired
	}
	jobCtx := l.pending.ctx
	site := q.SiteID
	if site == "" {
		site = l.resolvedSite
	}
	h.mu.Unlock()
	scope, err := s.workbenchScope(ctx, uid, q.ProjectID, site, false)
	if err != nil {
		return err
	}
	if l.render {
		if !scope.ListSites || s.pages.CanAccess == nil {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
		ok, err := s.pages.CanAccess(ctx, uid, "/api/page/create", http.MethodPost)
		if err != nil {
			return err
		}
		if !ok {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
	}
	if jobCtx.Err() != nil || l.ctx.Err() != nil || ctx.Err() != nil {
		return browserExpired
	}
	return nil
}

func (s *Service) ClaimBrowser(ctx context.Context, uid int64, q *aidto.BrowserClaimReq) (*aidto.BrowserJobResp, error) {
	task, err := s.browser.claim(ctx, uid, *q)
	if err != nil {
		return nil, err
	}
	if task.Token != "" {
		if err = s.browserAccess(ctx, uid, *q, task.Token); err != nil {
			_ = s.browser.submit(uid, &aidto.BrowserResultReq{BrowserClaimReq: *q, Token: task.Token})
			return nil, err
		}
	}
	return task, nil
}

// 在解析较大的截图之前，仅对已领取任务的本人开放一次上传。小型观察结果的上限更低。
func (s *Service) BrowserReplySlot(uid int64) (int64, func(), error) {
	h := &s.browser
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.links[uid]
	if l == nil || l.ctx.Err() != nil || l.pending == nil || !l.pending.claimed || l.pending.ctx.Err() != nil {
		return 0, nil, browserExpired
	}
	if l.uploading {
		return 0, nil, browserBusy
	}
	l.uploading = true
	limit := int64(64 << 10)
	if l.render {
		limit = browserResultLimit
	}
	return limit, func() { h.mu.Lock(); l.uploading = false; h.mu.Unlock() }, nil
}

func (s *Service) SubmitBrowser(ctx context.Context, uid int64, req *aidto.BrowserResultReq) (*aidto.BrowserAcceptedResp, error) {
	h := &s.browser
	if err := s.browserAccess(ctx, uid, req.BrowserClaimReq, req.Token); err != nil {
		_ = h.submit(uid, &aidto.BrowserResultReq{BrowserClaimReq: req.BrowserClaimReq, Token: req.Token})
		return nil, err
	}
	if err := h.submit(uid, req); err != nil {
		return nil, err
	}
	return &aidto.BrowserAcceptedResp{Accepted: true}, nil
}
