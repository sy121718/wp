package artifactenums

import "go_wp/pkg/facing"

const (
	ErrArtifactNotFound = "ErrArtifactMiss"
	ErrArtifactMismatch = "ErrArtfMismatch"
	ErrInvalidArtifact  = "ErrBadArtifact"

	ErrInvalidParam = "ErrInvalidParam"

	ErrContentRefQueryFailed = "ErrCntRefQuery"

	ErrContentObjectDeleteNotApplied = "ErrObjDelNoop"
)

const (
	MsgArtifactSaved = "MsgArtfSaved"
	MsgArtifactFound = "MsgArtifactSeen"
)

func Err(key string) error { return facing.New(key) }
