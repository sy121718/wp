package admincontract

import (
	"context"

	admindto "go_wp/internal/module/admin/dto"
	"gorm.io/gorm"
)

// 装配层只认契约：菜单树形状由契约重导出，routers 不需要 import admin/dto。
type ResourceLabel struct{ Title, TitleKey, Icon string }
type ResourceKey struct{ Method, Path string }

type MenuTreeNode = admindto.MenuTreeNode
type AdminBasic = admindto.AdminBasic

type GovernanceAudit = admindto.GovernanceAudit

// GovernancePort 为主体治理提供同事务身份核验与强审计。
type GovernancePort interface {
	RequireActiveSuperAdminTx(ctx context.Context, tx *gorm.DB) error
	RecordGovernanceTx(ctx context.Context, tx *gorm.DB, input GovernanceAudit) error
}

// AdminBasicReader 为上层模块提供按主键批量读取管理员展示名的只读窄契约。
type AdminBasicReader interface {
	AdminsByIDs(ctx context.Context, ids []uint64) (map[uint64]AdminBasic, error)
	ListActiveAdminsBasic(ctx context.Context) ([]AdminBasic, error)
}

// AdminStatusReader 为鉴权入口（如 MCP 外部令牌）提供管理员账号是否仍可用的只读判定。
type AdminStatusReader interface {
	AdminActive(ctx context.Context, id uint64) (bool, error)
}

// HomePref 是账号级首页双标签偏好与按工作范围隔离的「记住上次」状态。
type HomePref struct {
	Pref        string            // system | overview | ai | last
	LastByScope map[string]string // scopeKey("project:site") -> overview | ai
}

// HomePrefPort 供首页/工作台读写登录人自己的首页默认偏好（存储在 sys_admin.metadata）。
type HomePrefPort interface {
	GetHomeTabPref(ctx context.Context, userID uint64) (HomePref, error)
	SaveHomeTabPref(ctx context.Context, userID uint64, pref, projectID, siteID, lastTab string) error
}

// RoleMemberReader 供业务模块按角色码查询当前启用中的管理员 ID 列表。
type RoleMemberReader interface {
	ActiveAdminIDsByRoleCode(ctx context.Context, roleCode string) ([]uint64, error)
}

type ResourceRoute = admindto.ResourceRoute

type AuthzContextService interface {
	IsSuperAdmin(ctx context.Context, userID uint64) (bool, error)

	GetRoleCodesByUserID(ctx context.Context, userID uint64) ([]string, error)

	ListEnabledPermissions(ctx context.Context) ([]admindto.PermBrief, error)

	ExistsEnabledCode(ctx context.Context, code string) (bool, error)

	EffectivePermissionCodes(ctx context.Context, userID uint64) ([]string, error)
}
type NavigationService interface {
	ResourceLabels(context.Context) (map[ResourceKey]ResourceLabel, error)
	BuildAuthorizedTree(ctx context.Context, canAccess func(string, string) bool) ([]admindto.MenuTreeNode, error)
}
