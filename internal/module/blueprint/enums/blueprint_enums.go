package blueprintenums

import "go_wp/pkg/facing"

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

func Err(key string) error { return facing.New(key) }

func DraftVersionConflict() error {
	return facing.WithStatus(Err(ErrDraftClash), 409)
}
