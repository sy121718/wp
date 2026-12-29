package contentenums

import (
	"fmt"
	"net/http"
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
	ErrArticleDates = "ErrArtDates"

	ErrCollectionUnsupported = "ErrCollUnsup"

	// 文章分类的层级约束：上级必须已存在、不能指回自身或后代，含子分类或仍被文章引用的分类不能直接删除。
	ErrCatParent = "ErrCatParent"
	ErrCatCycle  = "ErrCatCycle"
	ErrCatChild  = "ErrCatChild"
	ErrCatInUse  = "ErrCatInUse"
)

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case PublishErrNoProject, PublishErrNoURLPath, ErrInvalidParam, ErrMissingID, ImportErrDepsMissing, ImportErrEmptyBody, PublishErrNewPathRequired, PublishErrUnavailable, ErrCollectionUnsupported, ErrArticleDates:
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return err
}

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

	ScoreSerpTitleEmpty = "artSerpNoTitle"
	ScoreSerpDescEmpty  = "artSerpNoDesc"
)

// SiteForbidden 拒绝超出站点授权范围的访客请求，沿用公开参数错误键，避免暴露工程归属。
func SiteForbidden() error {
	return facing.WithStatus(facing.New(ErrInvalidParam), http.StatusForbidden)
}
