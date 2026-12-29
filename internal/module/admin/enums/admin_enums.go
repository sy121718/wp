package adminenums

import (
	"net/http"
	"time"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

const (
	MsgSuccess      = enums.MsgOperationSuccess
	MsgBadRequest   = enums.ErrInvalidParams
	MsgUnauthorized = "ErrUnauthorized"

	ErrInternal = "ErrInternal"
)

const (
	ErrStepUp           = "secStepUp"
	ErrCaptchaExpired   = "ErrCaptExpired"
	ErrBadCredentials   = "ErrBadPassword"
	ErrAccountLocked    = "ErrAccountLock"
	ErrAccountDisabled  = "ErrAdminOff"
	ErrAdminNotFound    = "ErrAdminMissing"
	ErrSuperAdminExists = "ErrRootAdmDup"
	ErrFieldProtected   = "ErrFieldLocked"
	ErrEmailExists      = "ErrAdmMailDup"
	ErrUsernameExists   = "ErrAdmUserDup"
	ErrPhoneExists      = "ErrAdmPhoneDup"
	ErrUserNotFound     = "ErrUserNotFound"
	ErrDeleteSelf       = "ErrAdminDelSelf"
	ErrDeleteSuperAdmin = "ErrDelRootAdmin"
	ErrSuperAdminOnly   = "ErrRootAdmOnly"
	MsgLogoutSuccess    = "MsgAdmLogoutOk"
	MsgWrongUserType    = "ErrAdmIDType"
)

// 自助改密：key 同时是词条 key，按仓内短 key 约定命名。
const (
	ErrOldPasswordWrong = "pwdOldWrong"
	ErrPasswordMismatch = "pwdMismatch"
	ErrPasswordSame     = "pwdSame"
	MsgPasswordUpdated  = "pwdUpdated"
)

const (
	ErrRoleNotFound    = "ErrRoleNotFound"
	ErrRoleCodeExists  = "ErrRoleCodeDup"
	ErrRoleIsSystem    = "ErrRoleIsSystem"
	ErrRoleCodeNumeric = "ErrRoleCodeNum"
)

// ErrBulkDeleteEmpty 是「批量删除时一个有效 id 都没有」的拒绝 key。
// 声明归 enums（业务错误只在这里声明 key），文案由词库在 JSON 出口取词。
const ErrBulkDeleteEmpty = "ErrBulkEmptySel"

// ErrBulkDeleteInvalidID 是「批量删除的 ids 里有不能当主键解析的原始值」的拒绝 key。
//
// 每个非法原始值都会作为一个明细项出现（见 service.InvalidIDsError），
// 出口把它翻成 data.items，让前端能点名「哪一个不对」，而不是静默丢掉。
const ErrBulkDeleteInvalidID = "ErrBulkBadSel"

const (
	ErrMenuNotFound        = "ErrMenuNotFound"
	ErrMenuHasChildren     = "ErrMenuHasKids"
	ErrMenuIsSystem        = "ErrMenuIsSystem"
	ErrMenuCircle          = "ErrMenuCircle"
	ErrMenuParentNotFound  = "ErrMenuNoParent"
	ErrMenuParentMustBeDir = "ErrMenuNeedDir"
	ErrMenuDepthExceeded   = "ErrMenuDepthHit"
	ErrCodeNotBindable     = "ErrCodeNotBind"
	ErrCodeRequired        = "ErrCodeRequired"
	ErrCodeNotEnabled      = "ErrCodeNotOn"
)

const (
	ErrPermissionNotFound = "ErrPermMissing"
	ErrCodeExists         = "ErrCodeExists"
	ErrCodeImmutable      = "ErrCodeFixed"
	ErrInvalidMethod      = "ErrBadMethod"
	ErrPermissionAssigned = "ErrPermAssigned"
	ErrMenuReferenced     = "ErrMenuInUse"
)

const (
	ErrRuleNotFound        = "ErrRuleNotFound"
	ErrInvalidDomain       = "ErrBadDomain"
	ErrInvalidAssignment   = "ErrBadAssign"
	ErrRuleConfigInvalid   = "ErrRuleCfgBad"
	ErrRuleFieldNotAllowed = "ErrRuleBadField"
	ErrRuleOpNotAllowed    = "ErrRuleOpNotOK"
	ErrRuleLogicNotAllowed = "ErrRuleBadLogic"
)

const (
	ErrSortFieldInvalid     = "ErrSortFieldBad"
	ErrSortDirectionInvalid = "ErrSortDirBad"
)

const (
	BulkDoneKey = "admBulkDone"

	BulkPartialKey = "admBulkPartial"
)

const (
	BulkNounAdmin      = "admNounAdmin"
	BulkNounRole       = "admBulkNounRole"
	BulkNounPermission = "admBulkNounPerm"
	BulkNounMenu       = "admBulkNounMenu"
	BulkNounDatarule   = "admBulkNounRule"
)

const (
	DatarulesEditorFieldPlaceholder = "ruleEdFieldHint"
	DatarulesEditorFieldRequired    = "ruleEdFieldNeed"

	DatarulesBackToEdit = "ruleBackToEdit"

	ShellLoginTitle = "loginTitle"

	DevLoginLoopbackOnly  = "devLoopbackOnly"
	DevLoginDisabled      = "devDisabled"
	DevLoginFailed        = "devFailed"
	DevLoginSessionFailed = "devSessionFail"
	DevLoginCSRFFailed    = "devCsrfFailed"
)

// AccountLocked 把剩余时间作为消息参数交给统一出口，保留账号锁定的错误身份。
func AccountLocked(remaining time.Duration) error {
	return facing.WithStatus(facing.New(ErrAccountLocked+"|"+remaining.String()), http.StatusLocked)
}

func Err(key string) error {
	err := facing.New(key)
	if status := StatusOf(key); status != 0 {
		return facing.WithStatus(err, status)
	}
	return err
}

// BadRequest 是「请求参数不合法」的错误声明：key + 状态码只在这里给。
//
// 状态码是错误事实的一部分，不写在调用点 —— 之前各 handler 用
// response.ErrorWithMessage(c, 400, ...) 把状态码钉在参数校验分支上，
// 声明里的说法反而管不了它。现在调用点只写 enums.BadRequest()，出口按声明出状态。
func BadRequest() error {
	return facing.WithStatus(facing.New(MsgBadRequest), http.StatusBadRequest)
}

// i18nMissingEntriesError 携带「哪几条词条不存在」，并实现 facing.BlockedError，
// 让统一出口把明细放进 data.items。
// StatusOf 给出业务 key 的错误声明状态码；0 表示这个 key 没声明状态。
//
// 批量删除要知道「这批里最该先说的那条是什么状态」，靠的不是比较字符串，
// 而是每个 key 自己声明的状态（与 product/enums 同一套做法）。
// 没声明的 key 返回 0，调用方按冲突处理。
func StatusOf(key string) int {
	switch key {
	// 参数/输入口径错：用户修正输入即可。
	case ErrStepUp:
		return http.StatusPreconditionRequired
	case MsgUnauthorized:
		return http.StatusUnauthorized
	case MsgWrongUserType:
		return http.StatusInternalServerError
	case ErrBulkDeleteEmpty, ErrInvalidDomain, ErrOldPasswordWrong, ErrPasswordMismatch, ErrPasswordSame:
		return http.StatusBadRequest

	// 查无此对象：用户下一步是改选，先说这个。
	case ErrAdminNotFound, ErrRoleNotFound, ErrPermissionNotFound,
		ErrMenuNotFound, ErrRuleNotFound:
		return http.StatusNotFound

	// 存在但当前状态不允许删：用户下一步是先去解除引用/关系，再回来删。
	case ErrRoleIsSystem, ErrMenuIsSystem, ErrMenuHasChildren,
		ErrDeleteSelf, ErrDeleteSuperAdmin,
		ErrPermissionAssigned, ErrMenuReferenced:
		return http.StatusConflict
	}
	return 0
}
