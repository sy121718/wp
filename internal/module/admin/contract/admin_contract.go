package admincontract

import (
	"context"

	admindto "go_wp/internal/module/admin/dto"
)

// 装配层只认契约：菜单树形状由契约重导出，routers 不需要 import admin/dto。
type ResourceLabel struct{ Title, TitleKey, Icon string }
type ResourceKey struct{ Method, Path string }

type MenuTreeNode = admindto.MenuTreeNode
type AdminBasic = admindto.AdminBasic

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

type AdminService interface {
	AdminList(ctx context.Context, req *admindto.AdminListReq) (*admindto.AdminListResp, error)
	AdminLogin(ctx context.Context, req *admindto.AdminLoginReq, clientIP string) (*admindto.AdminLoginResp, error)

	DevLogin(ctx context.Context, username string) (*admindto.AdminLoginResp, error)
	AdminLogout(ctx context.Context, userID uint64) error
	AdminProfile(ctx context.Context, userID uint64) (*admindto.AdminProfileResp, error)
	AdminProfileForPage(ctx context.Context, userID uint64) (*admindto.AdminProfileResp, error)
	UpdateAdminProfile(ctx context.Context, userID uint64, req *admindto.AdminProfileUpdateReq) error
	UpdateAdminPassword(ctx context.Context, userID uint64, req *admindto.AdminPasswordUpdateReq) error
	AdminCreate(ctx context.Context, req *admindto.AdminCreateReq) (*admindto.AdminCreateResp, error)
	AdminEdit(ctx context.Context, req *admindto.AdminEditReq) (*admindto.AdminEditResp, error)
	AdminDetail(ctx context.Context, req *admindto.AdminDetailReq) (*admindto.AdminDetailResp, error)
	AdminDelete(ctx context.Context, req *admindto.AdminDeleteReq) (*admindto.AdminDeleteResp, error)
	AdminRoleList(ctx context.Context, req *admindto.AdminRoleListReq) (*admindto.AdminRoleListResp, error)
	AdminRoleSave(ctx context.Context, req *admindto.AdminRoleSaveReq) (*admindto.AdminRoleSaveResp, error)
	AdminMenuList(ctx context.Context, req *admindto.AdminMenuListReq) (*admindto.AdminMenuListResp, error)
	AdminMenuSave(ctx context.Context, req *admindto.AdminMenuSaveReq) (*admindto.AdminMenuSaveResp, error)
}

type RoleService interface {
	RoleChoices(ctx context.Context, bound []admindto.AdminRoleListItem) ([]admindto.AdminRoleChoice, error)
	RoleList(ctx context.Context, req *admindto.RoleListReq) (*admindto.RoleListResp, error)
	RoleDetail(ctx context.Context, req *admindto.RoleDetailReq) (*admindto.RoleDetailResp, error)
	RoleCreate(ctx context.Context, req *admindto.RoleCreateReq) error
	RoleUpdate(ctx context.Context, req *admindto.RoleUpdateReq) error
	RoleDelete(ctx context.Context, req *admindto.RoleDeleteReq) error
	RoleMenuList(ctx context.Context, req *admindto.RoleMenuListReq) (*admindto.RoleMenuListResp, error)

	RolePermissionTree(ctx context.Context, roleID uint64) (*admindto.RolePermissionTreeResp, error)
	RoleMenuSave(ctx context.Context, req *admindto.RoleMenuSaveReq) (*admindto.RoleMenuSaveResp, error)
	RoleUserList(ctx context.Context, req *admindto.RoleUserListReq) (*admindto.RoleUserListResp, error)
	RoleUserSave(ctx context.Context, req *admindto.RoleUserSaveReq) (*admindto.RoleUserSaveResp, error)
}

type ResourceRoute = admindto.ResourceRoute

type MenuService interface {
	ResourceRoutes() []admindto.ResourceRoute
	MenuFormData(ctx context.Context, id uint64) (*admindto.MenuFormData, error)
	MenuPage(ctx context.Context, page, limit int, keyword string) (*admindto.MenuPageResp, error)

	MenuParentOptions(ctx context.Context, excludeID uint64) ([]admindto.MenuParentChoice, error)
	MenuTree(ctx context.Context, req *admindto.MenuTreeReq) ([]admindto.MenuTreeNode, error)
	MenuDetail(ctx context.Context, req *admindto.MenuDetailReq) (*admindto.MenuDetailResp, error)
	MenuCreate(ctx context.Context, req *admindto.MenuCreateReq) error
	MenuUpdate(ctx context.Context, req *admindto.MenuUpdateReq) error
	MenuDelete(ctx context.Context, req *admindto.MenuDeleteReq) error
}

type AuthzContextService interface {
	IsSuperAdmin(ctx context.Context, userID uint64) (bool, error)

	GetRoleCodesByUserID(ctx context.Context, userID uint64) ([]string, error)

	ListByCodes(ctx context.Context, codes []string) ([]admindto.PermBrief, error)

	ListEnabledPermissions(ctx context.Context) ([]admindto.PermBrief, error)

	ExistsEnabledCode(ctx context.Context, code string) (bool, error)

	// ListByPathMethod 返回 api_path/api_method 命中的目录项（含被停用的）。
	ListByPathMethod(ctx context.Context, path, method string) ([]admindto.PermBrief, error)

	EffectivePermissionCodes(ctx context.Context, userID uint64) ([]string, error)
}
type NavigationService interface {
	ResourceLabels(context.Context) (map[ResourceKey]ResourceLabel, error)
	BuildAuthorizedTree(ctx context.Context, canAccess func(string, string) bool) ([]admindto.MenuTreeNode, error)
}

type RuleService interface {
	RuleList(ctx context.Context, req *admindto.RuleListReq) (*admindto.RuleListResp, error)
	RuleDetail(ctx context.Context, req *admindto.RuleDetailReq) (*admindto.RuleDetailResp, error)
	RuleCreate(ctx context.Context, req *admindto.RuleCreateReq) error
	RuleUpdate(ctx context.Context, req *admindto.RuleUpdateReq) error
	RuleDelete(ctx context.Context, req *admindto.RuleDeleteReq) error
	RuleSchemaList(ctx context.Context) ([]admindto.RuleDomainItem, error)
	RuleSchemaDetail(ctx context.Context, req *admindto.RuleSchemaDetailReq) (*admindto.RuleDomainDetail, error)
	RuleAssignmentList(ctx context.Context, req *admindto.RuleAssignmentListReq) (*admindto.RuleAssignmentListResp, error)
	RuleAssignmentSave(ctx context.Context, req *admindto.RuleAssignmentSaveReq) error
}
