package contentenums

import (
	"fmt"
	"strings"

	"go_wp/pkg/facing"
)

const (
	MsgCreateSuccess = "MsgCreateOk"
	MsgUpdateSuccess = "MsgUpdateOk"
	MsgListSuccess   = "MsgListSuccess"
	MsgDetailSuccess = "MsgDetailOk"
	MsgDeleteSuccess = "MsgDeleteOk"

	MsgCollectionsSuccess = "MsgCollListOk"

	ErrInvalidParam = "ErrInvalidParam"
	ErrNotFound     = "ErrNotFound"
	ErrInvalidType  = "ErrInvalidType"
	ErrInvalidField = "ErrInvalidField"
	ErrSlugTaken    = "ErrSlugTaken"
	ErrDataInvalid  = "ErrDataInvalid"

	ErrCollectionUnsupported = "ErrCollUnsup"
)

func Err(key string) error { return facing.New(key) }

func ErrDetail(key, detail string) error {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return Err(key)
	}
	return fmt.Errorf("%w: %s", Err(key), detail)
}

const (
	BulkArticleNoneSelected = "cntBulkNoneSel"
	BulkArticleAllDeleted   = "cntBulkDeleted"
	BulkArticleAllSkipped   = "cntBulkSkipped"
	BulkArticlePartial      = "cntBulkPartial"
)

const (
	StatePublished   = "artStatePub"
	StateUnpublished = "artStateUnpub"

	ImportHintSaveFirst = "artImpSaveFirst"
	ImportHintNoProject = "artImpHintNoPrj"

	ScoreSerpTitleEmpty = "artSerpNoTitle"
	ScoreSerpDescEmpty  = "artSerpNoDesc"
)
