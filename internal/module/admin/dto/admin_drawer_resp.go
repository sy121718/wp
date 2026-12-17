package admindto

import "go_wp/pkg/pagination"

// AdministratorFormPageResp 是管理员新建 / 编辑整页的渲染数据：编辑页带账号事实，新建页为空。
type AdministratorFormPageResp struct {
	Account *AdminDetailResp
	// Roles 是新建表单里的角色候选（编辑页的角色走「分配角色」抽屉，避免两处各写一遍）。
	Roles []AdminRoleChoice
}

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
	Rows        any
	Total       int64
	FilterName  string
	FilterEmail string

	Pagination pagination.Page
}

type RuleListPageResp struct {
	Rows         any
	Total        int64
	Domains      any
	FilterDomain string

	Pagination pagination.Page
}

type MenuListPageResp struct {
	Rows          any
	Parents       any
	Total         int64
	FilterKeyword string

	SearchMode bool

	PermChoices any

	Pagination pagination.Page
}

type RoleListPageResp struct {
	Rows          any
	Total         int64
	FilterKeyword string

	Pagination pagination.Page
}

// DataruleEditPageResp 是数据规则新建 / 编辑页的数据。
type DataruleEditPageResp struct {
	Detail  *RuleDetailResp
	Domains []RuleDomainItem
	Editor  *RuleDomainDetail
}

type LoginPageResp struct {
	Title        string `view:"title"`
	CaptchaID    string `view:"captcha_id"`
	CaptchaImage string `view:"captcha_image"`
	// JSVer 是静态脚本版本号，模板拼 ?v= 查询串做缓存失效。
	JSVer string `view:"jsVer"`

	DevLogin bool `view:"DevLogin"`
}

type PermListPageResp struct {
	Rows  any
	Total int64

	FilterCode   string
	FilterModule string

	Pagination pagination.Page
}
