package securityenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const (
	ErrFeedbackOff   = "secFeedbackOff"
	ErrEventStale    = "secEventStale"
	ErrVerdict       = "secBadVerdict"
	MsgFeedbackSaved = "secReviewSaved"
	ErrSuperOnly     = "secSuperOnly"
	ErrConflict      = "secConflict"
	ErrConfig        = "secConfigBad"
	ErrNotReady      = "secNotReady"
	MsgSaved         = "secSaved"
)

func Err(key string) error {
	status := http.StatusInternalServerError
	switch key {
	case ErrSuperOnly, ErrFeedbackOff:
		status = http.StatusForbidden
	case ErrConflict, ErrEventStale:
		status = http.StatusConflict
	case ErrConfig, ErrVerdict:
		status = http.StatusUnprocessableEntity
	case ErrNotReady:
		status = http.StatusServiceUnavailable
	}
	return facing.WithStatus(facing.New(key), status)
}
