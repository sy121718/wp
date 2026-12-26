package artifactenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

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

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrInvalidParam:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrArtifactNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	}
	return err
}
