package projectservice

import (
	"context"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	projectdto "go_wp/internal/module/project/dto"
)

type hostSnapshot struct {
	gen      uint64
	bindings map[string]projectdto.HostBinding
}

// HostRegistry 是访客入口的无锁只读域名映射快照。
//
// 不变量：
//   - 仅存放已启用、已验证且就绪的访客域名；未知/停用/未验证 Host 一律返回 false，绝不回落默认站。
//   - 撤销、停用与域名转移先调用 Revoke 建立实时拒绝屏障，再执行 DB/网关变更；旧代次快照禁止覆盖新代次。
type HostRegistry struct {
	snap atomic.Pointer[hostSnapshot]

	reloadMu sync.Mutex
	mu       sync.Mutex
	gen      uint64
	// 事务内按次数持有屏障；提交后必须等到晚于提交的完整快照才能解除。
	revokedSet  map[string]int
	awaitReload map[string]uint64
	commitSeq   uint64
	// revokedSnapshot 用 atomic.Pointer 存储只读集合，保证 ResolveHost 无锁热路径零竞态。
	revokedSnapshot atomic.Pointer[map[string]struct{}]
}

func NewHostRegistry() *HostRegistry {
	r := &HostRegistry{
		revokedSet:  make(map[string]int),
		awaitReload: make(map[string]uint64),
	}
	emptyMap := make(map[string]projectdto.HostBinding)
	r.snap.Store(&hostSnapshot{gen: 0, bindings: emptyMap})
	emptyRevoked := make(map[string]struct{})
	r.revokedSnapshot.Store(&emptyRevoked)
	return r
}

// ResolveHost 无锁解析请求 Host：先规范化、再查实时撤销屏障、最后查不可变快照。
func (r *HostRegistry) ResolveHost(rawHost string) (projectdto.HostBinding, bool) {
	if r == nil {
		return projectdto.HostBinding{}, false
	}
	host, err := projectdto.NormalizeDomain(rawHost)
	if err != nil {
		return projectdto.HostBinding{}, false
	}
	if rev := r.revokedSnapshot.Load(); rev != nil {
		if _, blocked := (*rev)[host]; blocked {
			return projectdto.HostBinding{}, false
		}
	}
	s := r.snap.Load()
	if s == nil {
		return projectdto.HostBinding{}, false
	}
	b, ok := s.bindings[host]
	b.SiteName = "" // 不向访客侧返回后台站点名称。
	return b, ok
}

// Revoke 立即封禁指定域名，防止在 DB/Caddy 刷新完成前继续服务旧站。
func (r *HostRegistry) Revoke(rawHosts ...string) {
	if r == nil || len(rawHosts) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, raw := range rawHosts {
		if h, err := projectdto.NormalizeDomain(raw); err == nil {
			r.revokedSet[h]++
		}
	}
	r.storeRevokedSnapshotLocked()
}

// Unrevoke 事务回滚时只释放本次操作持有的屏障。
func (r *HostRegistry) Unrevoke(rawHosts ...string) {
	r.finishRevocation(false, rawHosts...)
}

func (r *HostRegistry) finishRevocation(committed bool, hosts ...string) {
	if r == nil || len(hosts) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if committed {
		r.commitSeq++
	}
	for _, raw := range hosts {
		h, err := projectdto.NormalizeDomain(raw)
		if err != nil || r.revokedSet[h] == 0 {
			continue
		}
		r.revokedSet[h]--
		if r.revokedSet[h] == 0 {
			delete(r.revokedSet, h)
		}
		if committed {
			r.awaitReload[h] = r.commitSeq
		}
	}
	r.storeRevokedSnapshotLocked()
}

func (r *HostRegistry) storeRevokedSnapshotLocked() {
	cp := make(map[string]struct{}, len(r.revokedSet))
	for k := range r.revokedSet {
		cp[k] = struct{}{}
	}
	for k := range r.awaitReload {
		cp[k] = struct{}{}
	}
	r.revokedSnapshot.Store(&cp)
}

// Replace 原子替换完整快照；拒绝旧代次（gen <= current）覆盖新代次。
func (r *HostRegistry) Replace(gen uint64, bindings map[string]projectdto.HostBinding) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if gen > 0 && gen < r.gen {
		return false
	}
	if gen == 0 {
		r.gen++
		gen = r.gen
	} else {
		r.gen = gen
	}
	cp := make(map[string]projectdto.HostBinding, len(bindings))
	for rawHost, b := range bindings {
		h, err := projectdto.NormalizeDomain(rawHost)
		if err != nil {
			continue
		}
		cp[h] = b
	}
	r.snap.Store(&hostSnapshot{gen: gen, bindings: cp})
	return true
}

// Reload 通过专用装载函数串行重建完整快照；失败时保留上一份已验证快照并原样返回错误。
func (r *HostRegistry) Reload(ctx context.Context, loader func(ctx context.Context) (map[string]projectdto.HostBinding, error)) error {
	if r == nil || loader == nil {
		return nil
	}
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()
	r.mu.Lock()
	through := r.commitSeq
	r.mu.Unlock()
	bindings, err := loader(ctx)
	if err != nil {
		return err
	}
	r.Replace(0, bindings)
	r.mu.Lock()
	defer r.mu.Unlock()
	for h, seq := range r.awaitReload {
		if seq <= through {
			delete(r.awaitReload, h)
		}
	}
	r.storeRevokedSnapshotLocked()
	return nil
}

// Generation 返回当前生效快照代次。
func (r *HostRegistry) Generation() uint64 {
	if r == nil {
		return 0
	}
	s := r.snap.Load()
	if s == nil {
		return 0
	}
	return s.gen
}

// ManagedDomains 返回当前快照中全部规范化域名（用于内嵌 Caddy 证书授权集合同步）。
func (r *HostRegistry) ManagedDomains() []string {
	if r == nil {
		return nil
	}
	s := r.snap.Load()
	if s == nil || len(s.bindings) == 0 {
		return nil
	}
	out := make([]string, 0, len(s.bindings))
	for host := range s.bindings {
		out = append(out, host)
	}
	return out
}

// DomainsForSpace 无锁返回指定发布空间（PublicationSpace / SiteID）下全部未撤销的访客域名，供边缘 CDN 精准刷新。
func (r *HostRegistry) DomainsForSpace(spaceID string) []string {
	if r == nil {
		return nil
	}
	space := strings.TrimSpace(spaceID)
	if space == "" {
		return nil
	}
	s := r.snap.Load()
	if s == nil || len(s.bindings) == 0 {
		return nil
	}
	rev := r.revokedSnapshot.Load()
	out := make([]string, 0, 2)
	for host, b := range s.bindings {
		if b.PublicationSpace != space && b.SiteID != space {
			continue
		}
		if rev != nil {
			if _, blocked := (*rev)[host]; blocked {
				continue
			}
		}
		out = append(out, host)
	}
	sort.Strings(out)
	return out
}

// ActiveSiteNames 仅投影已授权工程中仍有有效主域名的站点，避免逐工程扫描数据库。
func (r *HostRegistry) ActiveSiteNames(projectIDs []string) []projectdto.ActiveSiteName {
	if r == nil || len(projectIDs) == 0 {
		return nil
	}
	s := r.snap.Load()
	if s == nil {
		return nil
	}
	rev := r.revokedSnapshot.Load()
	visible := make(map[string]bool, len(projectIDs))
	for _, id := range projectIDs {
		if id != "" {
			visible[id] = true
		}
	}
	var names []projectdto.ActiveSiteName
	for host, b := range s.bindings {
		if !visible[b.ProjectID] || b.SiteID == "" || b.SiteName == "" || host != b.PrimaryHost {
			continue
		}
		if rev != nil {
			if _, blocked := (*rev)[host]; blocked {
				continue
			}
		}
		names = append(names, projectdto.ActiveSiteName{ProjectID: b.ProjectID, ID: b.SiteID, Name: b.SiteName})
	}
	return names
}
