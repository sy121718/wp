package admindto

import "go_wp/pkg/pagination"

// AdministratorRolesDrawerView 是管理员角色分配抽屉的数据。
type AdministratorRolesDrawerView struct {
	Account *AdminDetailResp
	Rows    []AdminRoleChoice
}

// AdministratorMenusDrawerView 是管理员菜单授权抽屉的数据。
type AdministratorMenusDrawerView struct {
	Account *AdminDetailResp
	Rows    []AdminMenuTreeRow
}

// AdminRoleChoice 是角色分配候选：缺失标记表示绑定了不存在的角色。
type AdminRoleChoice struct {
	Code   string
	Name   string
	Status int

	Missing bool

	Checked bool
}

// AdminMenuTreeRow 是管理员菜单授权树的扁平行，含继承事实。
type AdminMenuTreeRow struct {
	ID       uint64
	Title    string
	Type     int
	Depth    int
	ParentID uint64

	Checked bool

	Inherited       bool
	HasChildren     bool
	PermissionCodes []string
}

type AdminListPageResp struct {
	Menu        string `view:"menu"`
	Rows        any
	Total       int64
	FilterName  string
	FilterEmail string

	Pagination pagination.Page
}

type RuleListPageResp struct {
	Menu         string `view:"menu"`
	Rows         any
	Total        int64
	Domains      any
	FilterDomain string

	Pagination pagination.Page
}

type DepartmentListPageResp struct {
	Menu          string `view:"menu"`
	Rows          any
	Parents       any
	Total         int64
	FilterKeyword string

	Pagination pagination.Page
}

type MenuListPageResp struct {
	Menu          string `view:"menu"`
	Rows          any
	Parents       any
	Total         int64
	FilterKeyword string

	SearchMode bool

	PermChoices any

	Pagination pagination.Page
}

type RoleListPageResp struct {
	Menu          string `view:"menu"`
	Rows          any
	Total         int64
	FilterKeyword string

	Pagination pagination.Page
}

type DataruleEditPageResp struct {
	Menu    string `view:"menu"`
	Detail  *RuleDetailResp
	Domains []RuleDomainItem
	Editor  *RuleDomainDetail
}

type LoginPageResp struct {
	Title        string `view:"title"`
	CaptchaID    string `view:"captcha_id"`
	CaptchaImage string `view:"captcha_image"`

	DevLogin bool `view:"DevLogin"`
}

type PermListPageResp struct {
	Menu string

	Rows  any
	Total int64

	FilterCode   string
	FilterModule string

	Pagination pagination.Page
}
