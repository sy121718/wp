package securityenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const (
	ErrSuperOnly = "secSuperOnly"
	ErrConflict  = "secConflict"
	ErrConfig    = "secConfigBad"
	ErrNotReady  = "secNotReady"
	MsgSaved     = "secSaved"
)

func Err(key string) error {
	status := http.StatusInternalServerError
	switch key {
	case ErrSuperOnly:
		status = http.StatusForbidden
	case ErrConflict:
		status = http.StatusConflict
	case ErrConfig:
		status = http.StatusUnprocessableEntity
	case ErrNotReady:
		status = http.StatusServiceUnavailable
	}
	return facing.WithStatus(facing.New(key), status)
}
