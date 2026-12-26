package sysconfigenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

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
	err := facing.New(key)
	switch key {
	case ErrInvalidParam, ErrVersionRequired:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrVersionConflict:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrGroupNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrDiagSuperOnly:
		return facing.WithStatus(err, http.StatusForbidden)
	case ErrDiagDisabled:
		return facing.WithStatus(err, http.StatusServiceUnavailable)
	case ErrDiagCooldown:
		return facing.WithStatus(err, http.StatusTooManyRequests)
	case AdminSystemGroupMissing, ErrDiagFailed:
		return facing.WithStatus(err, http.StatusInternalServerError)
	}
	return err
}
