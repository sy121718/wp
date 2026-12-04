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
)

func Err(key string) error { return facing.New(key) }
