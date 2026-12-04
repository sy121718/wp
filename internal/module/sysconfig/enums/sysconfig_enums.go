package sysconfigenums

import "go_wp/pkg/facing"

const (
	MsgGroupSaved = "MsgGroupSaved"

	MsgListSuccess = "MsgListSuccess"

	MsgDetailSuccess = "MsgDetailSuccess"
)

const (
	ErrInvalidParam = "ErrInvalidParam"

	ErrVersionRequired = "ErrVerRequired"

	ErrGroupNotFound = "ErrGroupMissing"

	ErrVersionConflict = "ErrVersionClash"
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
