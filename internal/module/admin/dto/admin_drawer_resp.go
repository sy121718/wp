package admindto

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
	Groups  []MenuGrantGroup
}

// AdminRoleChoice 是角色分配候选：缺失标记表示绑定了不存在的角色。
type AdminRoleChoice struct {
	Code   string
	Name   string
	Status int

	Missing bool

	Checked bool
}

// MenuGrantGroup 按实际授权树的根资源分组，Rows 包含根及其全部后代。
type MenuGrantGroup struct {
	ID    uint64
	Title string
	Rows  []PermTreeRow
}

type PermTreeRow struct {
	ID       uint64
	Title    string
	Type     int
	Depth    int
	ParentID uint64

	Checked bool

	Inherited    bool
	HasChildren  bool
	Method, Path string
	Grantable    bool
}

// DataruleEditPageResp 是数据规则新建 / 编辑页的数据。
type DataruleEditPageResp struct {
	Detail  *RuleDetailResp
	Domains []RuleDomainItem
	Editor  *RuleDomainDetail
}

type LoginPageResp struct {
	TurnstileSiteKey  string
	TurnstileAdaptive bool
	OTPRequired       bool
	CaptchaID         string `view:"captcha_id"`
	CaptchaImage      string `view:"captcha_image"`
	// JSVer 是静态脚本版本号，模板拼 ?v= 查询串做缓存失效。
	JSVer string `view:"jsVer"`

	DevLogin bool `view:"DevLogin"`
}
