package sysconfigenums

import "go_wp/pkg/facing"

const (
	MsgGroupSaved = "MsgGroupSaved"

	MsgListSuccess = "MsgListSuccess"

	MsgDetailSuccess = "MsgDetailOk"
)

const (
	ErrInvalidParam = "ErrInvalidParam"

	ErrVersionRequired = "ErrVerRequired"

	ErrGroupNotFound = "ErrGroupMissing"

	ErrVersionConflict = "ErrVersionClash"

	ErrDiagSuperOnly = "ErrDiagSuper"

	ErrDiagDisabled = "ErrDiagOff"

	ErrDiagCooldown = "ErrDiagCool"

	ErrDiagFailed = "ErrDiagFail"
)

const (
	AdminSystemTitle = "sysTitle"
)

const (
	AdminSystemSaved = "sysSaved"

	AdminSystemGroupMissing = "sysGroupMissing"

	AdminSystemErrLangUnknown = "ErrSysLangUnk"

	AdminSystemErrCurrencyUnknown = "ErrSysCurrUnk"

	AdminSystemErrCountryUnknown = "ErrCountryUnk"
)

func Err(key string) error {
	return facing.New(key)
}
