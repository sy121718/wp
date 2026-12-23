package buildenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrInvalidParam    = "ErrInvalidParam"
	ErrJobNotFound     = "ErrJobNotFound"
	ErrJobPending      = "ErrJobPending"
	ErrExecutorMissing = "ErrExecutorMiss"
	ErrInvalidSource   = "ErrInvalidSrc"
	ErrInvalidMenuKind = "ErrBadMenuKind"
)

const (
	MsgQueueFound = "MsgQueueFound"
	MsgJobRetried = "MsgJobRetried"
)

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrJobNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrJobPending:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrInvalidParam, ErrInvalidSource, ErrInvalidMenuKind:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrExecutorMissing:
		return facing.WithStatus(err, http.StatusInternalServerError)
	}
	return err
}
