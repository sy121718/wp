package admindto

import "go_wp/pkg/pagination"

type RoleItem struct {
	ID        uint64 `json:"id"`
	RoleCode  string `json:"role_code"`
	RoleName  string `json:"role_name"`
	Status    int    `json:"status"`
	IsSystem  int    `json:"is_system"`
	SortOrder int    `json:"sort_order"`
	Remark    string `json:"remark"`
}

type RoleListResp struct {
	Pagination pagination.Page `json:"-"`
	Total      int64           `json:"total"`
	List       []RoleItem      `json:"list"`
}

type RoleDetailResp struct {
	ID        uint64 `json:"id"`
	RoleCode  string `json:"role_code"`
	RoleName  string `json:"role_name"`
	Status    int    `json:"status"`
	IsSystem  int    `json:"is_system"`
	SortOrder int    `json:"sort_order"`
	Remark    string `json:"remark"`
}

// RoleFormPageResp 是角色新建 / 编辑页的数据：Role 为 nil 表示新建。
type RoleFormPageResp struct {
	Role *RoleDetailResp
}

type RoleMenuListResp struct {
	MenuIDs []uint64 `json:"menu_ids"`
}

type RolePermissionTreeResp struct {
	RoleID   uint64         `json:"role_id"`
	RoleCode string         `json:"role_code"`
	RoleName string         `json:"role_name"`
	MenuIDs  []uint64       `json:"menu_ids"`
	Tree     []MenuTreeNode `json:"tree"`
}

type RoleMenuSaveResp struct {
	RoleID uint64 `json:"role_id"`
}

// RolePermissionsDrawerView 是角色权限抽屉的数据：角色权限树与扁平化后的勾选行。
type RolePermissionsDrawerView struct {
	Role *RolePermissionTreeResp
	Rows []PermTreeRow
}

// PermTreeRow 是扁平化后的权限树行，保留层级、父子关系与勾选事实。
type PermTreeRow struct {
	ID    uint64
	Title string
	Type  int
	Depth int

	ParentID uint64

	Method, Path string
	Grantable    bool
	Status       int
	Checked      bool
	HasChildren  bool
}

type RoleUserItem struct {
	ID       uint64 `json:"id"`
	Username string `json:"username,omitempty"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Status   int    `json:"status,omitempty"`
}

type RoleUserListResp struct {
	Total int64          `json:"total"`
	List  []RoleUserItem `json:"list"`
}

type RoleUserSaveResp struct {
	RoleID uint64 `json:"role_id"`
}
