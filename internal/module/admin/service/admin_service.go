package adminservice

import (
	"slices"

	admincontract "go_wp/internal/module/admin/contract"
	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/datarule"

	"gorm.io/gorm"
)

var _ datarule.RuleProvider = (*Service)(nil)

var (
	_ admincontract.AdminService = (*Service)(nil)
	_ admincontract.RoleService  = (*Service)(nil)
	_ admincontract.PermService  = (*Service)(nil)
	_ admincontract.MenuService  = (*Service)(nil)
	_ admincontract.RuleService  = (*Service)(nil)

	_ admincontract.AuthzContextService = (*Service)(nil)
)

type Service struct {
	am   *adminmodel.AdminModel
	rm   *adminmodel.RoleModel
	pm   *adminmodel.PermissionModel
	mm   *adminmodel.MenuModel
	drm  *adminmodel.SysRuleModel
	dram *adminmodel.SysRuleAssignmentModel
	st   *adminmodel.SideEffectTaskModel

	ruleSnapshot *dataruleSnapshotStore

	ruleSnapshotLoader dataRuleSnapshotLoader

	// menuCache 缓存启用菜单：TTL 到期后仍有 stale 宽限期，DB 抖动时先返旧菜单。
	// 单实例挂载（不使用包级全局变量），裸 struct 构造的单元测试里为 nil 时走直连。
	menuCache *cache.LocalCache[string, []adminmodel.MenuEntity]

	roleCache   *cache.LocalCache[string, []adminmodel.RoleEntity]
	treeCache   *cache.LocalCache[string, []admindto.MenuTreeNode]
	buttonCache *cache.LocalCache[string, []string]
}

// menuCacheKey 是启用菜单快照的缓存键。
const menuCacheKey = "enabled"

func NewService(db *gorm.DB) *Service {
	s := &Service{
		am:           adminmodel.NewAdminModel(db),
		rm:           adminmodel.NewRoleModel(db),
		pm:           adminmodel.NewPermissionModel(db),
		mm:           adminmodel.NewMenuModel(db),
		drm:          adminmodel.NewSysRuleModel(db),
		dram:         adminmodel.NewSysRuleAssignmentModel(db),
		st:           adminmodel.NewSideEffectTaskModel(db),
		ruleSnapshot: &dataruleSnapshotStore{},
	}
	s.menuCache = newMenuCache()
	s.roleCache = cache.NewLocalCache(cache.LocalOptions[string, []adminmodel.RoleEntity]{
		Capacity: 2, Shards: 1, TTL: menuCacheTTL, Stale: menuCacheTTL,
		RevalidateErrorPolicy: cache.KeepOnError,
		CopyOnRead:            func(in []adminmodel.RoleEntity) []adminmodel.RoleEntity { return slices.Clone(in) },
		CopyOnWrite:           func(in []adminmodel.RoleEntity) []adminmodel.RoleEntity { return slices.Clone(in) },
	})
	s.treeCache = cache.NewLocalCache(cache.LocalOptions[string, []admindto.MenuTreeNode]{
		Capacity: 64, Shards: 1, TTL: menuCacheTTL, Stale: menuCacheTTL,
		RevalidateErrorPolicy: cache.KeepOnError,
	})
	s.buttonCache = cache.NewLocalCache(cache.LocalOptions[string, []string]{
		Capacity: 64, Shards: 1, TTL: menuCacheTTL, Stale: menuCacheTTL,
		RevalidateErrorPolicy: cache.KeepOnError,
		CopyOnRead:            func(in []string) []string { return slices.Clone(in) },
		CopyOnWrite:           func(in []string) []string { return slices.Clone(in) },
	})
	return s
}

// newMenuCache 构造启用菜单缓存：容量 2（只需"enabled"一个键，留一点余量）。
//
// CopyOnRead/CopyOnWrite 都克隆切片：调用方改写拿到的菜单列表不会污染缓存，
// 缓存内的列表也不会被调用方后续修改带偏。
func newMenuCache() *cache.LocalCache[string, []adminmodel.MenuEntity] {
	return cache.NewLocalCache(cache.LocalOptions[string, []adminmodel.MenuEntity]{
		Capacity:              4,
		Shards:                1,
		TTL:                   menuCacheTTL,
		Stale:                 menuCacheTTL,
		RevalidateErrorPolicy: cache.KeepOnError,
		CopyOnRead:            slicesCloneMenus,
		CopyOnWrite:           slicesCloneMenus,
	})
}

func slicesCloneMenus(in []adminmodel.MenuEntity) []adminmodel.MenuEntity {
	if in == nil {
		return nil
	}
	return slices.Clone(in)
}
