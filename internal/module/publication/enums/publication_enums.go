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

func Err(key string) error { return facing.New(key) }

func ErrProjectMissing() error {
	return facing.WithStatus(Err(ErrProjectRequired), http.StatusBadRequest)
}
