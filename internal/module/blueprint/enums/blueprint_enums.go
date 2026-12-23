package blueprintenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	MsgCreateSuccess  = "MsgCreateOk"
	MsgUpdateSuccess  = "MsgUpdateOk"
	MsgPublishSuccess = "MsgPubSuccess"
	MsgListSuccess    = "MsgListSuccess"
	MsgDetailSuccess  = "MsgDetailOk"
	MsgDeleteSuccess  = "MsgDeleteOk"

	ErrInvalidParam = "ErrInvalidParam"
	ErrNotFound     = "ErrNotFound"
	ErrInvalidKind  = "ErrInvalidKind"
	ErrDataInvalid  = "ErrDataInvalid"
	ErrDraftClash   = "ErrDraftClash"
)

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrDraftClash:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrInvalidParam, ErrInvalidKind, ErrDataInvalid:
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return err
}

func DraftVersionConflict() error {
	return facing.WithStatus(Err(ErrDraftClash), http.StatusConflict)
}
