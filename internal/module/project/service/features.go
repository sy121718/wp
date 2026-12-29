package projectservice

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectmodel "go_wp/internal/module/project/model"
	"gorm.io/gorm"
)

type featureSet = projectcontract.FeatureSet

const projectOnly = projectcontract.FeatureProjectOnly

var _ projectcontract.FeatureReader = (*Service)(nil)

type projectFeatures struct {
	mask, running featureSet
	sites, active map[string]featureSet
}

func resolveFeatures(row projectmodel.FeatureProject, sites []projectmodel.FeatureSite) projectFeatures {
	p := projectFeatures{mask: featureSet(row.FeatureMask) & projectcontract.FeatureAll, sites: make(map[string]featureSet), active: make(map[string]featureSet)}
	p.running = p.mask & projectOnly
	for _, site := range sites {
		effective := featureSet(site.FeatureMask) & p.mask &^ projectOnly
		if effective == 0 || site.Status == projectdto.SiteStatusDisabled {
			continue
		}
		p.sites[site.ID] = effective
		if site.Status == projectdto.SiteStatusActive {
			p.active[site.ID] = effective
			p.running |= effective
		}
	}
	return p
}

type featureSnapshot struct {
	projects map[string]projectFeatures
	running  featureSet
}

type featureRegistry struct {
	current     atomic.Pointer[featureSnapshot]
	write       sync.Mutex
	subscribers map[*featureSubscription]struct{}
}

type featureSubscription struct {
	mask    featureSet
	notify  func(bool)
	mu      sync.Mutex
	running bool
	closed  bool
	last    *bool
}

func (s *Service) Features(project, site string) featureSet {
	snap := s.features.current.Load()
	if snap == nil {
		return 0
	}
	p := snap.projects[project]
	if site == "" {
		return p.mask
	}
	return p.sites[site]
}

// ActiveFeatures 返回任意运行作用域已启用的功能并集，供全局管理导航使用。
func (s *Service) ActiveFeatures() featureSet {
	if snap := s.features.current.Load(); snap != nil {
		return snap.running
	}
	return 0
}

func (s *Service) FeatureProjects(mask featureSet) []string {
	snap := s.features.current.Load()
	if snap == nil || !snap.running.Has(mask) {
		return nil
	}
	var ids []string
	for id, p := range snap.projects {
		if p.running.Has(mask) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s *Service) FeatureSites(project string, mask featureSet) []string {
	snap := s.features.current.Load()
	if snap == nil || !snap.running.Has(mask) {
		return nil
	}
	var ids []string
	for id, set := range snap.projects[project].active {
		if set.Has(mask) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// deliver 只在状态改变时通知。回调期间不持有注册表或订阅锁；重入写入合并到下一轮。
func (sub *featureSubscription) deliver(r *featureRegistry) {
	sub.mu.Lock()
	if sub.running {
		sub.mu.Unlock()
		return
	}
	sub.running = true
	defer func() { sub.running = false; sub.mu.Unlock() }()
	for !sub.closed {
		snap := r.current.Load()
		on := snap != nil && snap.running.Has(sub.mask)
		if sub.last != nil && *sub.last == on {
			return
		}
		sub.last = &on
		sub.mu.Unlock()
		func() { defer sub.mu.Lock(); sub.notify(on) }()
	}
}

func (s *Service) WatchFeatures(mask featureSet, notify func(bool)) func() {
	if notify == nil {
		return func() {}
	}
	r := &s.features
	sub := &featureSubscription{mask: mask, notify: notify}
	r.write.Lock()
	if r.subscribers == nil {
		r.subscribers = make(map[*featureSubscription]struct{})
	}
	r.subscribers[sub] = struct{}{}
	r.write.Unlock()
	sub.deliver(r)
	return func() {
		sub.mu.Lock()
		sub.closed = true
		sub.mu.Unlock()
		r.write.Lock()
		delete(r.subscribers, sub)
		r.write.Unlock()
	}
}

// update 串行化装载与提交，在数据库提交完成后一次替换整份快照。
func (r *featureRegistry) update(fn func(map[string]projectFeatures) (map[string]projectFeatures, error)) error {
	var callbacks []*featureSubscription
	err := func() error {
		r.write.Lock()
		defer r.write.Unlock()
		var old map[string]projectFeatures
		if cur := r.current.Load(); cur != nil {
			old = cur.projects
		}
		next, err := fn(old)
		if err != nil {
			return err
		}
		snap := &featureSnapshot{projects: next}
		for _, p := range next {
			snap.running |= p.running
		}
		r.current.Store(snap)
		callbacks = slices.Collect(maps.Keys(r.subscribers))
		return nil
	}()
	for _, sub := range callbacks {
		sub.deliver(r)
	}
	return err
}

// ReloadFeatures 仅在启动及控制面显式重载时读取非空配置，按工程进入 RLS。
func (s *Service) ReloadFeatures(ctx context.Context) error {
	var loadErr error
	// 重载失败时关闭扩展，避免继续使用已撤销的授权。下次显式重载恢复。
	err := s.features.update(func(_ map[string]projectFeatures) (map[string]projectFeatures, error) {
		var next map[string]projectFeatures
		next, loadErr = s.loadFeatureProjects(ctx)
		return next, nil
	})
	return errors.Join(err, loadErr)
}

func (s *Service) loadFeatureProjects(ctx context.Context) (map[string]projectFeatures, error) {
	rows, err := s.model.FeatureProjects(ctx, true)
	if err != nil {
		return nil, err
	}
	next := make(map[string]projectFeatures, len(rows))
	for _, row := range rows {
		if featureSet(row.FeatureMask)&^projectOnly == 0 {
			next[row.ID] = resolveFeatures(row, nil)
			continue
		}
		sites, e := s.model.FeatureSites(ctx, row.ID)
		if e != nil {
			return nil, e
		}
		next[row.ID] = resolveFeatures(row, sites)
	}
	return next, nil
}

type FeatureOption struct {
	Bit                                   featureSet
	Project, Site, Effective, ProjectOnly bool
}

type FeatureSettings struct {
	Options                          []FeatureOption
	Projects                         []projectmodel.FeatureProject
	Sites                            []projectmodel.FeatureSite
	ProjectID, SiteID                string
	Revision                         int64
	ProjectMask, SiteMask, Effective featureSet
}

func (s *Service) FeatureSettings(ctx context.Context, req *projectdto.FeatureQueryReq) (*FeatureSettings, error) {
	if req == nil {
		return nil, projectenums.Err(projectenums.ErrInvalidParam)
	}
	rows, err := s.model.FeatureProjects(ctx, false)
	if err != nil {
		return nil, err
	}
	result := &FeatureSettings{Projects: rows, ProjectID: req.ProjectID, SiteID: req.SiteID}
	if result.ProjectID == "" {
		if req.SiteID != "" {
			return nil, projectenums.Err(projectenums.ErrProjectRequired)
		}
		if len(rows) == 0 {
			return result, nil
		}
		result.ProjectID = rows[0].ID
	}
	for _, p := range rows {
		if p.ID == result.ProjectID {
			result.Revision = p.FeatureRevision
			result.ProjectMask = featureSet(p.FeatureMask)
			break
		}
	}
	if result.Revision == 0 {
		return nil, projectenums.Err(projectenums.ErrProjectNotFound)
	}
	sites, err := s.model.FeatureSites(ctx, result.ProjectID)
	if err != nil {
		return nil, err
	}
	result.Sites = sites
	if result.SiteID == "" && len(sites) > 0 {
		result.SiteID = sites[0].ID
	}
	found := result.SiteID == ""
	for _, site := range sites {
		if site.ID == result.SiteID {
			found = true
			result.SiteMask = featureSet(site.FeatureMask) &^ projectOnly
			break
		}
	}
	if !found {
		return nil, projectenums.Err(projectenums.ErrProjectNotFound)
	}
	result.Effective = resolveFeatures(projectmodel.FeatureProject{FeatureMask: uint64(result.ProjectMask)}, sites).sites[result.SiteID] | (result.ProjectMask & projectOnly)
	for bit := featureSet(1); bit <= projectcontract.FeatureAll; bit <<= 1 {
		result.Options = append(result.Options, FeatureOption{Bit: bit, Project: result.ProjectMask.Has(bit), Site: result.SiteMask.Has(bit), Effective: result.Effective.Has(bit), ProjectOnly: projectOnly.Has(bit)})
	}
	return result, nil
}

func parseFeatures(bits []uint64, allowed featureSet) (featureSet, error) {
	var set featureSet
	for _, b := range bits {
		bit := featureSet(b)
		if b == 0 || b&(b-1) != 0 || !allowed.Has(bit) || set.Has(bit) {
			return 0, projectenums.Err(projectenums.ErrInvalidParam)
		}
		set |= bit
	}
	return set, nil
}

func (s *Service) SaveFeatures(ctx context.Context, req *projectdto.FeatureSaveReq) error {
	if req == nil || req.ProjectID == "" || req.Revision < 1 {
		return projectenums.Err(projectenums.ErrInvalidParam)
	}
	project, err := parseFeatures(req.ProjectBits, projectcontract.FeatureAll)
	if err != nil {
		return err
	}
	local, err := parseFeatures(req.SiteBits, projectcontract.FeatureAll&^projectOnly)
	if err != nil {
		return err
	}
	err = s.features.update(func(old map[string]projectFeatures) (map[string]projectFeatures, error) {
		var updated projectFeatures
		err := s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
			row, err := s.model.LockFeaturesTx(tx, req.ProjectID)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return projectenums.Err(projectenums.ErrProjectNotFound)
			}
			if err != nil {
				return err
			}
			if row.FeatureRevision != req.Revision {
				return projectenums.Err(projectenums.ErrSiteStale)
			}
			sites, err := s.model.FeatureSitesTx(tx, req.ProjectID, true)
			if err != nil {
				return err
			}
			var changedSites, affected []string
			found := req.SiteID == "" && len(sites) == 0 && local == 0
			for i, site := range sites {
				previous := featureSet(site.FeatureMask)
				if site.ID == req.SiteID {
					if local&^(previous|project) != 0 {
						return projectenums.Err(projectenums.ErrInvalidParam)
					}
					sites[i].FeatureMask = uint64(local)
					found = true
				}
				// 工程关闭时仍可清除保留的站点选择，生效范围未变不触发重建。
				before := previous & featureSet(row.FeatureMask) &^ projectOnly
				after := featureSet(sites[i].FeatureMask) & project &^ projectOnly
				if before != after || sites[i].FeatureMask != site.FeatureMask {
					changedSites = append(changedSites, site.ID)
				}
				if before != after {
					affected = append(affected, site.ID)
				}
			}
			if !found {
				return projectenums.Err(projectenums.ErrProjectNotFound)
			}
			changed := row.FeatureMask != uint64(project) || len(changedSites) > 0
			row.FeatureMask = uint64(project)
			updated = resolveFeatures(row, sites)
			if !changed {
				return nil
			}
			now := time.Now().UTC()
			if err = s.model.UpdateFeaturesTx(tx, req.ProjectID, row.FeatureMask, now); err != nil {
				return err
			}
			if err := s.model.UpdateSiteFeaturesTx(tx, req.ProjectID, req.SiteID, uint64(local), changedSites, now); err != nil {
				return err
			}
			if s.onFeaturesChanged != nil && len(affected) > 0 {
				return s.onFeaturesChanged(tx.Statement.Context, req.ProjectID, affected)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		next := maps.Clone(old)
		if next == nil {
			next = make(map[string]projectFeatures)
		}
		if project == 0 {
			delete(next, req.ProjectID)
		} else {
			next[req.ProjectID] = updated
		}
		return next, nil
	})
	if err != nil {
		return err
	}
	s.invalidateProjectCache(req.ProjectID)
	return nil
}

// SiteRefresher 在调用方工程事务内标记并入队指定站点的已发布内容。
type SiteRefresher interface {
	RefreshSites(context.Context, string, []string) error
}

func SiteRefresh(pages, instances SiteRefresher) func(context.Context, string, []string) error {
	return func(ctx context.Context, projectID string, sites []string) error {
		if err := pages.RefreshSites(ctx, projectID, sites); err != nil {
			return err
		}
		return instances.RefreshSites(ctx, projectID, sites)
	}
}
