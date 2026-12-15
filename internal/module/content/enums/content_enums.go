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

	// 文章分类的层级约束：上级必须已存在、不能指回自身或后代，含子分类或仍被文章引用的分类不能直接删除。
	ErrCatParent = "ErrCatParent"
	ErrCatCycle  = "ErrCatCycle"
	ErrCatChild  = "ErrCatChild"
	ErrCatInUse  = "ErrCatInUse"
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
