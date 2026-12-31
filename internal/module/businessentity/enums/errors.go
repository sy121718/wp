package businessentityenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const (
	ErrInput       = "ErrEntityInput"
	ErrIdentity    = "ErrEntityActor"
	ErrForbidden   = "ErrEntityDeny"
	ErrNotFound    = "ErrEntityAbsent"
	ErrConflict    = "ErrEntityStale"
	ErrUnavailable = "ErrEntityDown"
)

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case ErrIdentity:
		status = 401
	case ErrForbidden:
		status = 403
	case ErrNotFound:
		status = 404
	case ErrConflict:
		status = 409
	case ErrUnavailable:
		status = 503
	}
	return facing.WithStatus(facing.New(key), status)
}
