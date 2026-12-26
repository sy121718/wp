package pubenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrRouteOccupied  = "ErrRouteTaken"
	ErrRouteNotFound  = "ErrRouteMissing"
	ErrReceiptPending = "ErrRcptPending"

	ErrInvalidParam = "ErrInvalidParam"

	ErrProjectRequired = "ErrProjRequired"

	ErrRouteActiveRename = "ErrLiveRouteRen"

	ErrInternal = "ErrInternal"
)

const (
	MsgPublished   = "MsgPublished"
	MsgRolledBack  = "MsgRolledBack"
	MsgDeactivated = "MsgDeactivated"
)

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrInvalidParam, ErrProjectRequired:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrInternal:
		return facing.WithStatus(err, http.StatusInternalServerError)
	}
	return err
}

func ErrProjectMissing() error {
	return Err(ErrProjectRequired)
}
