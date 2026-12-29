package admindto

type AdminPageReq struct {
	Page  int `form:"page" json:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Limit int `form:"limit" json:"limit" binding:"omitempty,gte=1,lte=100" validate:"omitempty,gte=1,lte=100"`
}

type AdminListReq struct {
	AdminPageReq
	Email     string `form:"email" json:"email" binding:"omitempty,email_strict,max=100" validate:"omitempty,email_strict,max=100"`
	Name      string `form:"name" json:"name" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Phone     string `form:"phone" json:"phone" binding:"omitempty,max=20" validate:"omitempty,max=20"`
	Status    *int   `form:"status" json:"status"`
	SortField string `form:"sort_field" json:"sort_field" binding:"omitempty,oneof=id name email phone status create_time" validate:"omitempty,oneof=id name email phone status create_time"`
	SortOrder string `form:"sort_order" json:"sort_order" binding:"omitempty,oneof=asc desc" validate:"omitempty,oneof=asc desc"`
}

type AdminCreateReq struct {
	Avatar   string `json:"avatar" form:"avatar" binding:"omitempty,max=255" validate:"omitempty,max=255"`
	Email    string `json:"email" form:"email"  binding:"required,email_strict,max=100" validate:"required,email_strict,max=100"`
	Username string `json:"username" form:"username" binding:"required,max=50" validate:"required,max=50"`
	// Name 是显示名：留空时沿用用户名（新建表单里它不再被硬编码成 username）。
	Name     string `json:"name" form:"name" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Phone    string `json:"phone" form:"phone" binding:"omitempty,max=20" validate:"omitempty,max=20"`
	Password string `json:"password" form:"password" binding:"required,min=6,max=100" validate:"required,min=6,max=100"`
	Remark   string `from:"remark" json:"remark" form:"remark"`

	// RoleCodes 是创建时一并绑定的角色；与「分配角色」抽屉同一张绑定表、同一套锁。
	RoleCodes []string `json:"role_codes" form:"role_codes"`
	// OperatorID 是操作人（服务端注入，不接受客户端绑定）。
	OperatorID uint64 `json:"-" form:"-"`
}

type AdminLoginReq struct {
	ChallengeToken string `json:"challenge_token,omitempty" form:"-" validate:"max=2048"`
	OTP            string `json:"otp,omitempty" form:"-" validate:"max=6"`
	Username       string `json:"username" form:"username" binding:"required" validate:"required"`
	Password       string `json:"password" form:"password" binding:"required" validate:"required"`
	CaptchaID      string `json:"captcha_id" form:"captcha_id" binding:"required" validate:"required"`
	Captcha        string `json:"captcha" form:"captcha" binding:"required" validate:"required"`
	RememberMe     bool   `json:"remember_me" form:"remember_me"`
}

type AdminDetailReq struct {
	Id uint64 `json:"id" form:"id" binding:"required" validate:"required"`
}

type AdminEditReq struct {
	Id       uint64 `json:"id" form:"id" binding:"required" validate:"required"`
	Username string `json:"username" form:"username"`
	// Name 是显示名：留空时沿用用户名。
	Name   string `json:"name" form:"name" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Phone  string `json:"phone" form:"phone" binding:"omitempty,max=20" validate:"omitempty,max=20"`
	Email  string `form:"email" json:"email" binding:"omitempty,email_strict,max=100" validate:"omitempty,email_strict,max=100"`
	Remark string `from:"remark" json:"remark" form:"remark"`
	// OperatorID 是操作人（服务端注入，不接受客户端绑定）。
	OperatorID uint64 `json:"-" form:"-"`
}

// AdminProfileUpdateReq 只覆盖本人可编辑字段，不含账号、角色与状态。
type AdminProfileUpdateReq struct {
	Name   string `json:"name" form:"name" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Email  string `json:"email" form:"email" binding:"omitempty,email_strict,max=100" validate:"omitempty,email_strict,max=100"`
	Phone  string `json:"phone" form:"phone" binding:"omitempty,max=20" validate:"omitempty,max=20"`
	Avatar string `json:"avatar" form:"avatar" binding:"omitempty,max=255" validate:"omitempty,max=255"`
}

// HomePrefUpdateReq 更新当前登录人首页双标签偏好与按 (project,site) 隔离的上次选择。
type HomePrefUpdateReq struct {
	Pref      string `json:"pref" form:"pref"`
	ProjectID string `json:"projectId" form:"projectId"`
	SiteID    string `json:"siteId" form:"siteId"`
	LastTab   string `json:"lastTab" form:"lastTab"`
}

// MyPasswordPageReq 是改密页查询串输入；changed=1 表示刚提交成功。
type MyPasswordPageReq struct {
	Changed string `form:"changed"`
}

// AdminPasswordUpdateReq 是本人自助改密表单输入；只改当前登录人的密码。
// 旧密码长度不设下限（历史密码可能更短），新密码与管理员创建口径一致（≥6）。
type AdminPasswordUpdateReq struct {
	OldPassword     string `json:"old_password" form:"old_password" binding:"required,max=100" validate:"required,max=100"`
	NewPassword     string `json:"new_password" form:"new_password" binding:"required,min=6,max=100" validate:"required,min=6,max=100"`
	ConfirmPassword string `json:"confirm_password" form:"confirm_password" binding:"required,max=100" validate:"required,max=100"`
}

type AdminDeleteReq struct {
	ID         uint64   `json:"id" form:"id"`
	Id         []uint64 `json:"ids" form:"ids"`
	OperatorID uint64   `json:"-"`
}

// IDList 返回本次要处理的主键集合：单条传 id，批量传 ids，两者都传时以 ids 为准。
func (r *AdminDeleteReq) IDList() []uint64 {
	if len(r.Id) > 0 {
		return r.Id
	}
	if r.ID == 0 {
		return nil
	}
	return []uint64{r.ID}
}

// LangSwitchReq 是后台语言切换的查询串输入。
type LangSwitchReq struct {
	Lang     string `form:"lang"`
	Redirect string `form:"redirect"`
}

// DevLoginReq 是本机一键登录的查询串输入。
type DevLoginReq struct {
	User string `form:"user"`
	To   string `form:"to"`
}

// LoginPageQuery 是登录页的查询串输入。
type LoginPageQuery struct {
	Lang string `query:"lang,trim"`
}

type AdminRoleListReq struct {
	UserID uint64 `form:"user_id" json:"user_id" binding:"required" validate:"required"`
}

type AdminRoleSaveReq struct {
	UserID    uint64   `json:"user_id" form:"user_id" binding:"required" validate:"required"`
	RoleCodes []string `json:"role_codes" form:"role_codes"`

	OperatorID uint64 `json:"-" form:"-"`
}

type AdminMenuListReq struct {
	UserID uint64 `form:"user_id" json:"user_id" binding:"required" validate:"required"`
}

type AdminMenuSaveReq struct {
	UserID  uint64   `json:"user_id" form:"user_id" binding:"required" validate:"required"`
	MenuIDs []uint64 `json:"menu_ids" form:"menu_ids"`

	OperatorID uint64 `json:"-" form:"-"`
}
