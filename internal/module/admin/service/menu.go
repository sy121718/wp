package adminservice

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	admincontract "go_wp/internal/module/admin/contract"
	"go_wp/internal/module/admin/dto"
	"go_wp/internal/module/admin/enums"
	"go_wp/internal/module/admin/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/cache"
	"go_wp/pkg/casbin"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils/tree"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (s *Service) MenuPage(ctx context.Context, page, limit int, keyword string) (*admindto.MenuPageResp, error) {
	page, limit = pagination.NormalizePageParams(page, limit, 20, 100)
	keyword = strings.TrimSpace(keyword)
	resp := &admindto.MenuPageResp{FilterKeyword: keyword, SearchMode: keyword != "", Rows: []admindto.MenuPageRow{}}
	if keyword == "" {
		rows, total, err := s.mm.ListMenuRootsPage(ctx, pagination.ByPage(page, limit))
		if err != nil {
			return nil, err
		}
		resp.Total = total
		resp.Pagination = pagination.NewPage(total, page, limit)
		resp.Rows = flattenMenuPageRows(buildMenuPageForest(rows, nil))
		return resp, nil
	}
	rows, err := s.mm.ListMenuSearchForest(ctx, keyword)
	if err != nil {
		return nil, err
	}
	matched := make(map[uint64]bool, len(rows))
	for _, r := range rows {
		if r.Matched {
			matched[r.ID] = true
		}
	}
	roots := buildMenuPageForest(rows, matched)
	window := paginateMenuRoots(roots, page, limit)
	resp.Total = window.Total
	resp.Pagination = window.Paging()
	resp.Rows = flattenMenuPageRows(window.Items)
	return resp, nil
}

// 菜单分页以根节点为单位，展开子树不改变总页数。
func paginateMenuRoots(roots []*menuPageNode, page, limit int) pagination.Result[*menuPageNode] {
	window := pagination.NewResult(roots, int64(len(roots)), page, limit)
	if window.Total > 0 {
		window.Items = roots[window.Start-1 : window.End]
	}
	return window
}

func buildMenuParentChoices(parents []adminmodel.MenuParentOption, disabled map[uint64]bool) []admindto.MenuParentChoice {
	byID := make(map[uint64]adminmodel.MenuParentOption, len(parents))
	for _, p := range parents {
		byID[p.ID] = p
	}
	out := make([]admindto.MenuParentChoice, 0, len(parents))
	for _, p := range parents {
		depth := 0
		seen := map[uint64]bool{p.ID: true}

		for id := p.ParentID; id != 0 && depth < menuParentMaxDepth; {
			parent, ok := byID[id]
			if !ok || seen[id] {
				break
			}
			seen[id] = true
			depth++
			id = parent.ParentID
		}
		out = append(out, admindto.MenuParentChoice{
			ID: p.ID, Title: p.Title, Type: p.Type, Indent: strings.Repeat("　", depth),
			Disabled: disabled[p.ID] || (p.Type == adminmodel.MenuTypeExternal && p.ExternalURL != "") || depth >= maxNavDepth,
		})
	}
	return out
}

func (s *Service) MenuParentOptions(ctx context.Context, excludeID uint64) ([]admindto.MenuParentChoice, error) {
	parents, err := s.mm.ListParentOptions(ctx)
	if err != nil {
		return nil, err
	}
	disabled, err := s.mm.ListSubtreeIDs(ctx, excludeID)
	if err != nil {
		return nil, err
	}
	return buildMenuParentChoices(parents, disabled), nil
}

const menuParentMaxDepth = 8

type menuPageNode struct {
	row      adminmodel.MenuPageRow
	children []tree.Node[uint64]

	matched        bool
	subtreeMatched bool
}

func (n *menuPageNode) TreeID() uint64                        { return n.row.ID }
func (n *menuPageNode) TreeParentID() uint64                  { return n.row.ParentID }
func (n *menuPageNode) SetTreeChildren(c []tree.Node[uint64]) { n.children = c }

func buildMenuPageForest(rows []adminmodel.MenuPageRow, matched map[uint64]bool) []*menuPageNode {
	sorted := make([]adminmodel.MenuPageRow, len(rows))
	copy(sorted, rows)
	slices.SortStableFunc(sorted, func(a, b adminmodel.MenuPageRow) int {
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.ID, b.ID))
	})
	items := make([]*menuPageNode, 0, len(sorted))
	for _, r := range sorted {
		items = append(items, &menuPageNode{row: r, matched: matched != nil && matched[r.ID]})
	}
	roots := tree.Build(items)
	var mark func(n *menuPageNode) bool
	mark = func(n *menuPageNode) bool {
		hit := n.matched
		for _, c := range n.children {
			if mark(c.(*menuPageNode)) {
				hit = true
			}
		}
		n.subtreeMatched = hit
		return hit
	}
	for _, r := range roots {
		mark(r)
	}
	return roots
}

func flattenMenuPageRows(roots []*menuPageNode) []admindto.MenuPageRow {
	out := make([]admindto.MenuPageRow, 0, len(roots))
	var walk func(nodes []*menuPageNode, depth int, hiddenByAncestor bool)
	walk = func(nodes []*menuPageNode, depth int, hiddenByAncestor bool) {
		for _, n := range nodes {
			hasChildren := len(n.children) > 0
			expanded := hasChildren && n.subtreeMatched
			out = append(out, menuPageRowDTO(n.row, depth, hasChildren, hiddenByAncestor, expanded, n.matched))
			if hasChildren {
				kids := make([]*menuPageNode, 0, len(n.children))
				for _, c := range n.children {
					kids = append(kids, c.(*menuPageNode))
				}
				walk(kids, depth+1, hiddenByAncestor || !expanded)
			}
		}
	}
	walk(roots, 0, false)
	return out
}

func menuPageRowDTO(r adminmodel.MenuPageRow, depth int, hasChildren, hidden, expanded, matched bool) admindto.MenuPageRow {
	remark := ""
	if r.Remark != nil {
		remark = *r.Remark
	}
	return admindto.MenuPageRow{
		ID: r.ID, ParentID: r.ParentID, Title: r.Title, Path: r.Path, Type: r.Type,
		Status: r.Status, SortOrder: r.SortOrder, Remark: remark, Icon: r.Icon,
		Method: r.Method, ExternalURL: r.ExternalURL, IsHidden: r.IsHidden,
		Depth: depth, HasChildren: hasChildren, Hidden: hidden,
		Expanded: expanded, Matched: matched,
	}
}

func (s *Service) MenuDetail(ctx context.Context, req *admindto.MenuDetailReq) (res *admindto.MenuDetailResp, err error) {
	entity, err := s.mm.GetByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrMenuNotFound)
	}

	return menuEntityToDetailResp(entity), nil
}

// SetResourceRoutes 在路由注册完成后、对外服务前装载只读路由快照。
func (s *Service) SetResourceRoutes(routes []admindto.ResourceRoute) {
	s.routes = slices.Clone(routes)
	// 索引只指向服务自身的不可变快照，不持有传入切片。
	s.routeIndex = make(map[string]*admindto.ResourceRoute, len(s.routes))
	for i := range s.routes {
		r := &s.routes[i]
		s.routeIndex[r.Method+" "+r.Path] = r
	}
}

func (s *Service) ResourceRoutes() []admindto.ResourceRoute { return slices.Clone(s.routes) }

func (s *Service) MenuFormData(ctx context.Context, id uint64) (*admindto.MenuFormData, error) {
	parents, err := s.MenuParentOptions(ctx, id)
	if err != nil {
		return nil, err
	}
	data := &admindto.MenuFormData{Routes: s.ResourceRoutes(), Parents: parents}
	if id != 0 {
		data.Detail, err = s.MenuDetail(ctx, &admindto.MenuDetailReq{ID: id})
		if err != nil {
			return nil, err
		}
		if m := data.Detail; m.Type == adminmodel.MenuTypeMenu && m.Path != "" {
			_, ok := s.routeIndex[m.Method+" "+m.Path]
			data.RouteMissing = !ok
		}
	}
	return data, nil
}

func validExternalURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "\\ \t\n\r")
}

// 入口与授权目标均来自已注册路由，客户端不能指定授权目标。
func (s *Service) resolveResource(e *adminmodel.MenuEntity, route string) error {
	invalid := adminenums.Err(adminenums.MsgBadRequest)
	switch e.Type {
	case adminmodel.MenuTypeDirectory:
		if route != "" || e.ExternalURL != "" {
			return invalid
		}
	case adminmodel.MenuTypeExternal:
		if route != "" || (e.ExternalURL != "" && !validExternalURL(e.ExternalURL)) {
			return invalid
		}
	case adminmodel.MenuTypeMenu:
		if e.ExternalURL != "" {
			return invalid
		}
		if route == "" {
			return nil
		}
		r, ok := s.routeIndex[route]
		if !ok || r.Path == "" || r.Method == "" || (r.APIPath == "") != (r.APIMethod == "") {
			return invalid
		}
		e.Path, e.Method, e.APIPath, e.APIMethod = r.Path, r.Method, r.APIPath, r.APIMethod
		if r.APIPath == "" {
			e.IsPublic = 1
		}
		if !r.Navigable || r.Method != "GET" {
			e.IsHidden = 1
		}
	default:
		return invalid
	}
	return nil
}

func (s *Service) MenuCreate(ctx context.Context, req *admindto.MenuCreateReq) error {
	entity := adminmodel.MenuEntity{Title: req.Title, ParentID: req.ParentID, Type: req.Type, ExternalURL: strings.TrimSpace(req.ExternalURL), Icon: req.Icon, Status: menuDefaultStatus(req.Status), IsHidden: req.IsHidden, SortOrder: req.SortOrder}
	if req.Remark != "" {
		entity.Remark = &req.Remark
	}
	return s.saveResource(ctx, &entity, req.Route)
}

func (s *Service) MenuUpdate(ctx context.Context, req *admindto.MenuUpdateReq) error {
	if req.ID == 0 {
		return adminenums.Err(adminenums.ErrMenuNotFound)
	}
	entity := adminmodel.MenuEntity{ID: req.ID, Title: req.Title, ParentID: req.ParentID, Type: req.Type, ExternalURL: strings.TrimSpace(req.ExternalURL), Icon: req.Icon, Status: req.Status, IsHidden: req.IsHidden, SortOrder: req.SortOrder}
	if req.Remark != "" {
		entity.Remark = &req.Remark
	}
	return s.saveResource(ctx, &entity, req.Route)
}

func (s *Service) saveResource(ctx context.Context, e *adminmodel.MenuEntity, route string) error {
	if err := s.resolveResource(e, route); err != nil {
		return err
	}
	err := s.mm.Transaction(ctx, func(tx *gorm.DB) error {
		rows, err := s.mm.LockResourcesTx(ctx, tx)
		if err != nil {
			return err
		}
		byID := make(map[uint64]adminmodel.MenuEntity, len(rows))
		for _, r := range rows {
			byID[r.ID] = r
		}
		old, exists := byID[e.ID]
		if e.ID != 0 && !exists {
			return adminenums.Err(adminenums.ErrMenuNotFound)
		}
		if err := validateResourcePlacement(byID, *e); err != nil {
			return err
		}
		changed := old.Type != e.Type || old.Path != e.Path || old.Method != e.Method || old.APIPath != e.APIPath || old.APIMethod != e.APIMethod
		if old.IsSystem == 1 && changed {
			return adminenums.Err(adminenums.ErrMenuIsSystem)
		}
		if old.PermissionCode != nil && (changed || e.Status == adminmodel.MenuStatusDisabled) {
			for _, other := range rows {
				if other.ID != e.ID && other.APIPath == old.APIPath && other.APIMethod == old.APIMethod && other.PermissionCode == nil {
					return adminenums.Err(adminenums.ErrMenuReferenced)
				}
			}
			assigned, err := casbin.HasPermissionPoliciesTx(ctx, tx, *old.PermissionCode)
			if err != nil {
				return err
			}
			if assigned {
				return adminenums.Err(adminenums.ErrPermissionAssigned)
			}
		}
		if old.Title == e.Title {
			e.TitleKey = old.TitleKey
		}
		if !changed {
			e.PermissionCode, e.Module, e.IsPublic = old.PermissionCode, old.Module, old.IsPublic
		} else if e.Type == adminmodel.MenuTypeMenu && e.Path != "" {
			// 多个页面可以复用同一个授权目标，只给该目标创建一个可授予资源。
			shared := false
			for _, r := range rows {
				if r.ID == e.ID {
					continue
				}
				if r.Method == e.Method && r.Path == e.Path {
					return adminenums.Err(adminenums.ErrCodeExists)
				}
				if r.APIPath == e.APIPath && r.APIMethod == e.APIMethod && r.PermissionCode != nil {
					if r.Status != adminmodel.MenuStatusEnabled {
						return adminenums.Err(adminenums.ErrPermissionNotFound)
					}
					shared = true
				}
			}
			if !shared && e.APIPath != "" {
				code := "resource:" + uuid.NewString()
				e.PermissionCode = &code
			}
		}
		if e.ID == 0 {
			return s.mm.CreateTx(ctx, tx, e)
		}
		return s.mm.ReplaceTx(ctx, tx, e)
	})
	if err == nil {
		s.invalidateMenuCache()
	}
	return err
}

const maxNavDepth = 3

func validateResourcePlacement(byID map[uint64]adminmodel.MenuEntity, e adminmodel.MenuEntity) error {
	depth := 1
	seen := map[uint64]bool{e.ID: true}
	for id := e.ParentID; id != 0; {
		if seen[id] {
			return adminenums.Err(adminenums.ErrMenuCircle)
		}
		seen[id] = true
		parent, ok := byID[id]
		if !ok {
			return adminenums.Err(adminenums.ErrMenuParentNotFound)
		}
		if parent.Type == adminmodel.MenuTypeExternal && parent.ExternalURL != "" {
			return adminenums.Err(adminenums.ErrMenuParentMustBeDir)
		}
		id = parent.ParentID
		depth++
	}
	if depth > maxNavDepth+1 || depth > maxNavDepth && e.IsHidden == 0 {
		return adminenums.Err(adminenums.ErrMenuDepthExceeded)
	}
	if e.ID == 0 {
		return nil
	}
	for _, row := range byID {
		if row.ParentID == e.ID && e.Type == adminmodel.MenuTypeExternal && e.ExternalURL != "" {
			return adminenums.Err(adminenums.ErrMenuHasChildren)
		}
		id := row.ParentID
		for extra := 1; id != 0 && extra <= menuParentMaxDepth; extra++ {
			if id == e.ID && (depth+extra > maxNavDepth+1 || depth+extra > maxNavDepth && row.IsHidden == 0) {
				return adminenums.Err(adminenums.ErrMenuDepthExceeded)
			}
			id = byID[id].ParentID
		}
	}
	return nil
}

func menuDefaultStatus(status *int) int {
	if status == nil {
		return adminmodel.MenuStatusEnabled
	}
	return *status
}

func menuEntityToDetailResp(e *adminmodel.MenuEntity) *admindto.MenuDetailResp {
	remark := ""
	if e.Remark != nil {
		remark = *e.Remark
	}
	return &admindto.MenuDetailResp{
		ID:          e.ID,
		Method:      e.Method,
		Title:       e.Title,
		TitleKey:    e.TitleKey,
		ParentID:    e.ParentID,
		Type:        e.Type,
		Path:        e.Path,
		ExternalURL: e.ExternalURL,
		Icon:        e.Icon,
		Status:      e.Status,
		IsHidden:    e.IsHidden,
		IsPublic:    e.IsPublic,
		IsSystem:    e.IsSystem,
		SortOrder:   e.SortOrder,
		Remark:      remark,
	}
}

func (s *Service) MenuTree(ctx context.Context, req *admindto.MenuTreeReq) ([]admindto.MenuTreeNode, error) {
	all, err := s.mm.ListAll(ctx)
	if err != nil {
		return nil, err
	}

	filtered := make([]adminmodel.MenuEntity, 0, len(all))
	for _, m := range all {
		if req.Status != nil && m.Status != *req.Status {
			continue
		}
		if req.Type != nil && m.Type != *req.Type {
			continue
		}
		if req.Search != "" {
			if !strings.Contains(m.Title, req.Search) {
				continue
			}
		}
		filtered = append(filtered, m)
	}

	return buildMenuTree(filtered), nil
}

func buildMenuTree(list []adminmodel.MenuEntity) []admindto.MenuTreeNode {
	ptrs := make([]*admindto.MenuTreeNode, 0, len(list))
	for _, m := range list {
		n := menuEntityToNode(m)
		ptrs = append(ptrs, &n)
	}
	roots := tree.Build(ptrs)
	out := make([]admindto.MenuTreeNode, 0, len(roots))
	for _, r := range roots {
		out = append(out, *r)
	}
	return out
}

// 仅完整的空白记录可以跳过路由鉴权。已失效或残留授权目标的资源不会被降级为占位项。
func resourcePlaceholder(r adminmodel.MenuEntity) bool {
	return (r.Type == adminmodel.MenuTypeMenu || r.Type == adminmodel.MenuTypeExternal) &&
		r.Path == "" && r.Method == "" && r.ExternalURL == "" && r.APIPath == "" && r.APIMethod == "" && r.PermissionCode == nil && r.IsPublic == 0
}

func menuEntityToNode(m adminmodel.MenuEntity) admindto.MenuTreeNode {
	remark := ""
	if m.Remark != nil {
		remark = *m.Remark
	}
	titleKey := ""
	if m.TitleKey != nil {
		titleKey = *m.TitleKey
	}
	return admindto.MenuTreeNode{
		Placeholder: resourcePlaceholder(m),
		ID:          m.ID,
		Method:      m.Method,
		Grantable:   m.Type == adminmodel.MenuTypeMenu && m.PermissionCode != nil && m.Status == adminmodel.MenuStatusEnabled,
		Title:       m.Title,
		TitleKey:    titleKey,
		ParentID:    m.ParentID,
		Type:        m.Type,
		Path:        m.Path,
		ExternalURL: m.ExternalURL,
		Icon:        m.Icon,
		Status:      m.Status,
		IsHidden:    m.IsHidden,
		IsPublic:    m.IsPublic,
		IsSystem:    m.IsSystem,
		SortOrder:   m.SortOrder,
		Remark:      remark,
	}
}

func buildPermissionTree(all []adminmodel.MenuEntity, checkedIDs []uint64) []admindto.MenuTreeNode {
	byID := make(map[uint64]adminmodel.MenuEntity, len(all))
	for _, m := range all {
		byID[m.ID] = m
	}

	keep := make(map[uint64]struct{}, len(all))
	for _, m := range all {
		if m.Status == adminmodel.MenuStatusEnabled {
			keep[m.ID] = struct{}{}
		}
	}
	for _, id := range checkedIDs {
		keep[id] = struct{}{}
	}

	queue := make([]uint64, 0, len(keep))
	for id := range keep {
		queue = append(queue, id)
	}
	for i := 0; i < len(queue); i++ {
		m, ok := byID[queue[i]]
		if !ok || m.ParentID == 0 {
			continue
		}
		if _, exists := keep[m.ParentID]; exists {
			continue
		}
		keep[m.ParentID] = struct{}{}
		queue = append(queue, m.ParentID)
	}

	filtered := make([]adminmodel.MenuEntity, 0, len(keep))
	for _, m := range all {
		if _, ok := keep[m.ID]; ok {
			filtered = append(filtered, m)
		}
	}
	return buildMenuTree(filtered)
}

// ResourceLabels 使用已启用资源快照，包含隐藏操作。按排序和 ID 取首项，精确入口优先于共用授权目标。
func (s *Service) ResourceLabels(ctx context.Context) (map[admincontract.ResourceKey]admincontract.ResourceLabel, error) {
	rows, err := s.listEnabledMenusCached(ctx)
	if err != nil {
		return nil, err
	}
	return s.indexLabels(rows), nil
}

func (s *Service) indexLabels(rows []adminmodel.MenuEntity) map[admincontract.ResourceKey]admincontract.ResourceLabel {
	type key = admincontract.ResourceKey
	type label = admincontract.ResourceLabel
	targets := make(map[key]label)
	entries := make(map[key]label)
	for _, r := range rows {
		if r.Status != adminmodel.MenuStatusEnabled || r.Type != adminmodel.MenuTypeMenu || r.APIPath == "" || r.APIMethod == "" {
			continue
		}
		item := label{Title: r.Title, Icon: r.Icon}
		if r.TitleKey != nil {
			item.TitleKey = *r.TitleKey
		}
		target := key{Path: r.APIPath, Method: r.APIMethod}
		if r.PermissionCode != nil {
			targets[target] = item
			// 复合守卫不注册为单独的可授予入口。主权限与自身路径相同时，
			// 仍保留其资源名称，供视图在核验全部权限后使用。
			if r.Path == target.Path && r.Method == target.Method {
				if _, exists := entries[target]; !exists {
					entries[target] = item
				}
			}
		}
		route, ok := s.routeIndex[r.Method+" "+r.Path]
		if !ok || route.APIPath != r.APIPath || route.APIMethod != r.APIMethod {
			continue
		}
		k := key{Path: r.Path, Method: r.Method}
		if _, exists := entries[k]; !exists {
			entries[k] = item
		}
	}
	for _, r := range s.routes {
		k := key{Path: r.Path, Method: r.Method}
		if _, ok := entries[k]; ok {
			continue
		}
		if item, ok := targets[key{Path: r.APIPath, Method: r.APIMethod}]; ok {
			entries[k] = item
		}
	}
	return entries
}

// Link 接入工程模块的全局功能快照，不参与角色权限、资源配置或历史订单鉴权。
func (s *Service) Link(activeFeatures func() projectcontract.FeatureSet) {
	s.activeFeatures = activeFeatures
}

var menuFeatures = map[string]projectcontract.FeatureSet{
	"giftcard:view":      projectcontract.FeatureGiftCard,
	"membership:content": projectcontract.FeatureMemberContent,
	"loyalty:view":       projectcontract.FeatureLoyalty,
	"affiliate:view":     projectcontract.FeatureAffiliate,
	"subscription:view":  projectcontract.FeatureSubscription,
	"funnel:view":        projectcontract.FeatureFunnel,
	"coupon:batch_read":  projectcontract.FeatureCouponBatch,
	"order:tax_read":     projectcontract.FeatureTax,
}

func (s *Service) BuildAuthorizedTree(ctx context.Context, canAccess func(string, string) bool) ([]admindto.MenuTreeNode, error) {
	rows, err := s.listEnabledMenusCached(ctx)
	if err != nil {
		return nil, err
	}
	return s.buildAuthorizedTree(rows, canAccess), nil
}

// 从根向下过滤，避免隐藏、无权、失效或缺失父项的后代成为独立入口。
func (s *Service) buildAuthorizedTree(rows []adminmodel.MenuEntity, canAccess func(string, string) bool) []admindto.MenuTreeNode {
	var active projectcontract.FeatureSet
	if s.activeFeatures != nil {
		active = s.activeFeatures()
	}
	byParent := make(map[uint64][]adminmodel.MenuEntity)
	for _, r := range rows {
		if r.PermissionCode != nil {
			if mask := menuFeatures[*r.PermissionCode]; mask != 0 && !active.Has(mask) {
				continue
			}
		}
		if r.Status == adminmodel.MenuStatusEnabled && r.IsHidden == 0 {
			byParent[r.ParentID] = append(byParent[r.ParentID], r)
		}
	}
	var walk func(uint64) []admindto.MenuTreeNode
	walk = func(parent uint64) []admindto.MenuTreeNode {
		var out []admindto.MenuTreeNode
		for _, r := range byParent[parent] {
			switch r.Type {
			case adminmodel.MenuTypeDirectory:
			case adminmodel.MenuTypeMenu:
				// 显式留空的资源可作为分组或占位。失效路由必须继续按失效处理。
				if resourcePlaceholder(r) {
					break
				}
				entry, ok := s.routeIndex[r.Method+" "+r.Path]
				if !ok || !entry.Navigable || r.Method != "GET" {
					continue
				}
				if !(r.IsPublic == 1 && entry.APIPath == "") && (canAccess == nil || !canAccess(r.Path, r.Method)) {
					continue
				}
			case adminmodel.MenuTypeExternal:
				if !resourcePlaceholder(r) && !validExternalURL(r.ExternalURL) {
					continue
				}
				r.Path = r.ExternalURL
			default:
				continue
			}
			node := menuEntityToNode(r)
			node.Children = walk(r.ID)
			if r.Type == adminmodel.MenuTypeDirectory && len(node.Children) == 0 {
				continue
			}
			out = append(out, node)
		}
		return out
	}
	return walk(0)
}

const menuCacheTTL = 30 * time.Second

// listEnabledMenusCached 读启用菜单：命中缓存直返，未命中按 key 合并回源。
//
// 走 cache.LocalCache 的三条收益：过期瞬间只触发一次 DB 回源（防击穿）、
// 过期后仍有 stale 宽限期先返旧菜单并在后台刷新（DB 抖动不报错）、
// 缓存实例挂在 Service 上而不是包级全局变量（测试之间不串味）。
func (s *Service) listEnabledMenusCached(ctx context.Context) ([]adminmodel.MenuEntity, error) {
	if s.menuCache == nil {
		return s.mm.ListEnabled(ctx)
	}
	return cacheEnabledMenus(ctx, s.menuCache, s.mm.ListEnabled)
}

// cacheEnabledMenus 把「启用菜单回源」包进进程内热缓存。回源函数以参数传入，
// 让单元测试可以注入计数的替身而不必起 PG。
func cacheEnabledMenus(
	ctx context.Context,
	c *cache.LocalCache[string, []adminmodel.MenuEntity],
	load func(context.Context) ([]adminmodel.MenuEntity, error),
) ([]adminmodel.MenuEntity, error) {
	return c.Remember(ctx, menuCacheKey, func(loadCtx context.Context) ([]adminmodel.MenuEntity, error) {
		all, err := load(loadCtx)
		if err != nil {
			return nil, err
		}
		if all == nil {
			// 空结果也要占住缓存槽位：nil 切片与"没加载过"必须区分开。
			return []adminmodel.MenuEntity{}, nil
		}
		return all, nil
	})
}

// invalidateMenuCache 让启用资源与角色缓存一并失效（写路径事务提交后调用）。
func (s *Service) invalidateMenuCache() {
	if s.menuCache != nil {
		s.menuCache.Delete(menuCacheKey)
	}
	if s.roleCache != nil {
		s.roleCache.Clear()
	}
}

// MenuGrantGroups 保留菜单树顺序。直接授权与角色授权重叠时仍可撤销直接授权。
func MenuGrantGroups(roots []admindto.MenuTreeNode, directIDs, effectiveIDs []uint64) []admindto.MenuGrantGroup {
	direct, effective := make(map[uint64]bool, len(directIDs)), make(map[uint64]bool, len(effectiveIDs))
	for _, id := range directIDs {
		direct[id] = true
	}
	for _, id := range effectiveIDs {
		effective[id] = true
	}
	var visit func(*admindto.MenuGrantGroup, *admindto.MenuTreeNode, int)
	visit = func(group *admindto.MenuGrantGroup, n *admindto.MenuTreeNode, depth int) {
		group.Rows = append(group.Rows, admindto.PermTreeRow{
			ID: n.ID, Title: n.Title, Type: n.Type, Depth: depth, ParentID: n.ParentID,
			Checked: direct[n.ID] || effective[n.ID], Inherited: !direct[n.ID] && effective[n.ID],
			HasChildren: len(n.Children) > 0, Method: n.Method, Path: n.Path, Grantable: n.Grantable,
		})
		for i := range n.Children {
			visit(group, &n.Children[i], depth+1)
		}
	}
	groups := make([]admindto.MenuGrantGroup, len(roots))
	for i := range roots {
		groups[i] = admindto.MenuGrantGroup{ID: roots[i].ID, Title: roots[i].Title}
		visit(&groups[i], &roots[i], 1)
	}
	return groups
}
