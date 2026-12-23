package builtin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/bcrypt"

	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	localcache "go_wp/pkg/cache"
	"go_wp/pkg/web"
	"go_wp/pkg/web/sitehttps"
)

const AccessUnlockPath = "/access/unlock"

const (
	accessCookieName = "gw_access"

	accessCookieMaxAgeSeconds = 12 * 3600

	accessCookieVersion = 1

	maxAccessCookiePaths = 20

	maxAccessCookieBytes = 3500

	accessWrongPasswordStatus = http.StatusForbidden
)

var (
	accessProbeMu    sync.RWMutex
	accessLoginProbe func(*web.Ctx) bool
)

func SetAccessGuardLoginProbe(fn func(*web.Ctx) bool) {
	accessProbeMu.Lock()
	accessLoginProbe = fn
	accessProbeMu.Unlock()
}

func accessVisitorLoggedIn(c *web.Ctx) (loggedIn bool) {
	accessProbeMu.RLock()
	fn := accessLoginProbe
	accessProbeMu.RUnlock()
	if fn == nil {
		return false
	}

	defer func() {
		if r := recover(); r != nil {
			loggedIn = false
		}
	}()
	return fn(c)
}

type accessPayload struct {
	V int `json:"v"`

	T int64 `json:"t"`

	F string `json:"f"`

	P []string `json:"p"`
}

func sitePathOf(entry string) string {
	if entry == "" || entry == "index" {
		return "/"
	}
	return "/" + entry
}

func activeEntryDirAt(root, entry string) (dir string, ok bool) {
	if root == "" || entry == "" {
		return "", false
	}
	link := filepath.Join(root, filepath.FromSlash(entry))
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := os.Readlink(link)
	if err != nil {
		return "", false
	}
	// 站点空间使用绝对路径，传统入口和默认产物根可能是相对路径。
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	dir, err = filepath.Abs(target)
	if err != nil {
		return "", false
	}
	base, err := filepath.Abs(filepath.Join(publish.DefaultArtifactRoot(), "artifacts"))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	return dir, true
}

func isInternalArtifactRequest(clean string) bool {
	base := filepath.Base(filepath.FromSlash(clean))
	switch base {
	case publish.GuardMetaFileName, publish.GuardPageFileName, "manifest.json", "redirect.json":
		return true
	default:
		return false
	}
}

// guardMetaCacheCapacity 是守卫元数据缓存的条目上限（键为解析后的产物真实目录）。
const guardMetaCacheCapacity = 1024

// guardMetaEntry 区分「缓存未命中」与「目录内没有 guard.json」（公开页面）。
type guardMetaEntry struct {
	meta *publish.GuardMeta
}

// guardMetaCache 按产物真实目录缓存只读守卫元数据。
//
// 产物目录内容寻址且不可变（guard.json 计入产物 hash，激活软链换代即换目录），
// 因此不设 TTL 或 mtime 校验；错误不写缓存，保持 fail closed。
// 命中返回的 *publish.GuardMeta 是只读共享值，调用方不得修改其字段。
type guardMetaCache struct {
	entries *localcache.LocalCache[string, guardMetaEntry]
	load    func(string) (*publish.GuardMeta, error)
}

func newGuardMetaCache(capacity int, load func(string) (*publish.GuardMeta, error)) *guardMetaCache {
	if capacity < 1 {
		capacity = 1
	}
	if load == nil {
		load = publish.ReadGuardMeta
	}
	return &guardMetaCache{
		entries: localcache.NewLocalCache[string, guardMetaEntry](localcache.LocalOptions[string, guardMetaEntry]{
			Capacity: capacity,
			Shards:   16,
		}),
		load: load,
	}
}

func (g *guardMetaCache) read(dir string) (*publish.GuardMeta, error) {
	key := filepath.Clean(dir)
	if entry, ok := g.entries.Get(key); ok {
		return entry.meta, nil
	}
	meta, err := g.load(key)
	if err != nil {
		return nil, err
	}
	g.entries.Set(key, guardMetaEntry{meta: meta})
	return meta, nil
}

func AccessGuardMiddleware(prefix string) web.Middleware {
	guards := newGuardMetaCache(guardMetaCacheCapacity, publish.ReadGuardMeta)
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			c.Next()
			return
		}
		raw, inFace := SiteFaceRel(prefix, c.Request().URL.Path)
		if !inFace {
			c.Next()
			return
		}
		clean, ok := publish.CleanSiteRel(raw)
		if !ok {
			c.Next()
			return
		}

		clean = stripContentEncodingSuffix(clean)
		if isInternalArtifactRequest(clean) {
			c.SetHeader("Cache-Control", "private, no-store")
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		target := requestTarget(c, prefix)
		entry, dir := target.entry, target.dir
		if target.blocked {
			// 产物目录内非公开白名单文件：不暴露是否存在，统一 404 且禁止缓存。
			c.SetHeader("Cache-Control", "private, no-store")
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		if dir == "" {
			c.Next()
			return
		}
		sitePath := sitePathOf(entry)
		guard, gerr := guards.read(dir)
		if gerr != nil {

			serveGuardDenied(c, nil, dir, sitePath, accessWrongPasswordStatus)
			return
		}
		if guard == nil {
			c.Next()
			return
		}
		if GuardAllows(c, guard, entry) {
			// 受保护页面即使放行也不得进入 CDN / 共享缓存，避免私密内容泄漏给未登录访客。
			c.SetHeader("Cache-Control", "private, no-store")
			c.SetHeader("Vary", "Cookie")
			c.Next()
			return
		}
		serveGuardDenied(c, guard, dir, sitePath, accessWrongPasswordStatus)
	}
}

// GuardAllows 按激活入口核对本次访客的会员或密码凭据，不写会话、不查控制面。
func GuardAllows(c *web.Ctx, guard *publish.GuardMeta, entry string) bool {
	switch guard.Type {
	case builder.AccessMembers:
		return accessVisitorLoggedIn(c)
	case builder.AccessPassword:
		p, ok := decodeAccessCookie(c, guard.Fingerprint)
		return ok && p.hasEntry(entry)
	default:
		return false
	}
}

func serveGuardDenied(c *web.Ctx, guard *publish.GuardMeta, dir, sitePath string, status int) {
	meta := publish.GuardMeta{Type: builder.AccessPassword}
	if guard != nil {
		meta = *guard
	}
	c.SetHeader("Cache-Control", "private, no-store")
	if dir != "" {
		if body, ok := publish.GuardPageBody(dir); ok {

			c.Bytes(status, "text/html; charset=utf-8", publish.GuardPageWithPath(body, sitePath))
			c.Abort()
			return
		}
	}
	c.Bytes(status, "text/html; charset=utf-8", publish.RenderGuardPage(meta, sitePath, false))
	c.Abort()
}

type accessCodec struct {
	secret []byte
}

func accessCookieCodec() (accessCodec, bool) {
	secret := strings.TrimSpace(auth.SessionSecret())
	if secret == "" {
		return accessCodec{}, false
	}
	return accessCodec{secret: []byte(secret)}, true
}

func (c accessCodec) encode(p accessPayload) (string, error) {
	if p.V == 0 {
		p.V = accessCookieVersion
	}
	if p.T == 0 {
		p.T = time.Now().Unix()
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(b)
	return body + "." + c.sign(body), nil
}

func (c accessCodec) sign(body string) string {
	m := hmac.New(sha256.New, c.secret)
	m.Write([]byte(body))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

func (c accessCodec) decode(raw string) (p accessPayload, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxAccessCookieBytes {
		return accessPayload{}, false
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return accessPayload{}, false
	}

	if !hmac.Equal([]byte(parts[1]), []byte(c.sign(parts[0]))) {
		return accessPayload{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return accessPayload{}, false
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return accessPayload{}, false
	}
	if p.V != accessCookieVersion {
		return accessPayload{}, false
	}
	if p.T <= 0 || time.Now().Unix()-p.T > accessCookieMaxAgeSeconds {
		return accessPayload{}, false
	}
	if len(p.P) > maxAccessCookiePaths {
		return accessPayload{}, false
	}
	return p, true
}

func (p accessPayload) hasEntry(entry string) bool {
	for _, x := range p.P {
		if x == entry {
			return true
		}
	}
	return false
}

func (p accessPayload) withEntry(entry string) accessPayload {
	if p.hasEntry(entry) {
		return p
	}
	out := append([]string(nil), p.P...)
	out = append(out, entry)
	if len(out) > maxAccessCookiePaths {
		out = out[len(out)-maxAccessCookiePaths:]
	}
	p.P = out
	return p
}

func decodeAccessCookie(c *web.Ctx, fingerprint string) (accessPayload, bool) {
	codec, ok := accessCookieCodec()
	if !ok {
		return accessPayload{}, false
	}
	raw, err := c.Cookie(accessCookieName)
	if err != nil || strings.TrimSpace(raw) == "" {
		return accessPayload{}, false
	}
	p, ok := codec.decode(raw)
	if !ok {
		return accessPayload{}, false
	}
	if fingerprint == "" || p.F != fingerprint {
		return accessPayload{}, false
	}
	return p, true
}

func writeAccessCookie(c *web.Ctx, p accessPayload) error {
	codec, ok := accessCookieCodec()
	if !ok {
		return errors.New("会话签名密钥未就绪")
	}
	value, err := codec.encode(p)
	if err != nil {
		return err
	}
	secure := sitehttps.Enabled() || (c.Request() != nil && c.Request().TLS != nil)
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(accessCookieName, value, accessCookieMaxAgeSeconds, "/", "", secure, true)
	return nil
}

// accessUnlockForm 是访问密码解锁表单的形状。
//
// 密码页由 pkg/publish 的受控模板渲染，固定提交 path + password 两个字段；
// 声明成 DTO 后写端点契约能对账线上控件名，不再逐字段手工读表单。
type accessUnlockForm struct {
	Path     string `form:"path"`
	Password string `form:"password"`
}

func AccessUnlockHandler() web.Middleware {
	return accessUnlockHandler
}

// accessUnlockHandler 是具名函数而不是闭包：写端点契约生成器按函数身份扫描，
// 闭包体拿不到 DTO 字段表。
func accessUnlockHandler(c *web.Ctx) {
	// 解锁页是标准表单；绑定失败与「路径不合法」走同一条受控失败渲染，
	// 不改成 JSON 400。
	form, err := binding.ParseForm[accessUnlockForm](c)
	if err != nil {
		serveUnlockFailure(c, nil, "/", false)
		return
	}

	clean, ok := publish.CleanSiteRel(strings.TrimSpace(form.Path))
	if !ok {
		serveUnlockFailure(c, nil, "/", false)
		return
	}
	root := activeRootForRequest(c)
	entry, isEntry := publish.ResolveActiveEntry(root, clean)
	if !isEntry {
		serveUnlockFailure(c, nil, "/", false)
		return
	}

	back := sitePathOf(entry)

	dir, hasDir := activeEntryDirAt(root, entry)
	if !hasDir {
		serveUnlockFailure(c, nil, back, false)
		return
	}
	guard, gerr := publish.ReadGuardMeta(dir)
	if gerr != nil || guard == nil {

		serveUnlockFailure(c, nil, back, false)
		return
	}
	if guard.Type != builder.AccessPassword {

		serveUnlockFailure(c, guard, back, false)
		return
	}
	password := form.Password
	if password == "" || len(password) > builder.MaxAccessPasswordBytes {

		serveUnlockFailure(c, guard, back, true)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(guard.PasswordHash), []byte(password)) != nil {
		serveUnlockFailure(c, guard, back, true)
		return
	}

	payload := accessPayload{V: accessCookieVersion, T: time.Now().Unix(), F: guard.Fingerprint}
	if existing, ok := decodeAccessCookie(c, guard.Fingerprint); ok {
		payload.P = existing.P
	}
	if err := writeAccessCookie(c, payload.withEntry(entry)); err != nil {
		serveUnlockFailure(c, guard, back, true)
		return
	}
	c.Redirect(http.StatusFound, back)
}

func serveUnlockFailure(c *web.Ctx, guard *publish.GuardMeta, back string, showError bool) {
	meta := publish.GuardMeta{Type: builder.AccessPassword}
	if guard != nil {
		meta = *guard
	}
	c.SetHeader("Cache-Control", "private, no-store")
	c.Bytes(accessWrongPasswordStatus, "text/html; charset=utf-8",
		publish.RenderGuardPage(meta, back, showError))
	c.Abort()
}

var contentEncodingSuffixes = []string{publish.PrecompressedSuffix, ".br"}

func stripContentEncodingSuffix(clean string) string {
	for _, suffix := range contentEncodingSuffixes {
		if trimmed, ok := strings.CutSuffix(clean, suffix); ok && trimmed != "" {
			return trimmed
		}
	}
	return clean
}

// activeEntryCacheTTL 是 active 目录项索引快照的有效期：目录变更在此窗口内允许短暂陈旧。
const activeEntryCacheTTL = 750 * time.Millisecond

// activeEntrySnapshot 是 active 目录项的一次性不可变索引。
// folded 把小写名称映射到原始目录项名，用于 O(1) 定位大小写折叠匹配的候选。
type activeEntrySnapshot struct {
	root   string
	at     time.Time
	folded map[string][]string
}

func newActiveEntrySnapshot(root string, at time.Time, entries []os.DirEntry) *activeEntrySnapshot {
	folded := make(map[string][]string, len(entries))
	for _, e := range entries {
		key := strings.ToLower(e.Name())
		folded[key] = append(folded[key], e.Name())
	}
	return &activeEntrySnapshot{root: root, at: at, folded: folded}
}

const activeEntryCacheMaxRoots = 256

var (
	activeEntryIndex     atomic.Pointer[map[string]*activeEntrySnapshot]
	activeEntryRebuildMu sync.Mutex
)

// cachedActiveEntrySnapshot 返回 root 当前的目录项索引快照。
// 多站点按 root 分键存进不可变 copy-on-write map 快照：读路径纯原子零锁，不阻塞于重建锁。
func cachedActiveEntrySnapshot(root string) (*activeEntrySnapshot, error) {
	now := time.Now()
	if cur := activeEntryIndex.Load(); cur != nil {
		if snap := (*cur)[root]; snap != nil && now.Sub(snap.at) < activeEntryCacheTTL {
			return snap, nil
		}
	}
	activeEntryRebuildMu.Lock()
	defer activeEntryRebuildMu.Unlock()
	now = time.Now()
	var oldMap map[string]*activeEntrySnapshot
	if cur := activeEntryIndex.Load(); cur != nil {
		oldMap = *cur
		if snap := oldMap[root]; snap != nil && now.Sub(snap.at) < activeEntryCacheTTL {
			return snap, nil
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	snap := newActiveEntrySnapshot(root, now, entries)
	nextMap := make(map[string]*activeEntrySnapshot, min(len(oldMap)+1, activeEntryCacheMaxRoots))
	if len(oldMap) < activeEntryCacheMaxRoots {
		for k, v := range oldMap {
			if now.Sub(v.at) < activeEntryCacheTTL {
				nextMap[k] = v
			}
		}
	}
	nextMap[root] = snap
	activeEntryIndex.Store(&nextMap)
	return snap, nil
}

// foldedCandidates 返回大小写折叠后能命中 clean 的原始目录项名。
// 匹配条件与旧全遍历相同：lowered == name || strings.HasPrefix(lowered, name+"/")。
// 目录项名不含 "/"，所以候选只能来自 lowered 的首个路径段。
func (s *activeEntrySnapshot) foldedCandidates(clean string) []string {
	lowered := strings.ToLower(clean)
	key := lowered
	if i := strings.IndexByte(lowered, '/'); i >= 0 {
		key = lowered[:i]
	}
	return s.folded[key]
}

func resolveEntryFolded(root, clean string) (string, bool) {
	snap, err := cachedActiveEntrySnapshot(root)
	if err != nil {
		return "", false
	}
	_, rest, hasSlash := strings.Cut(clean, "/")
	var hit string
	matches := 0
	for _, name := range snap.foldedCandidates(clean) {
		candidate := name
		if hasSlash {
			candidate = name + "/" + rest
		}
		if resolved, ok := publish.ResolveActiveEntry(root, candidate); ok {
			hit = resolved
			matches++
		}
	}
	if matches == 1 {
		return hit, true
	}
	return "", false
}
