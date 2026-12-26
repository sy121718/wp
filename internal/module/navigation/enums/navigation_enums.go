package navigationenums

import (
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
)

const (
	ErrInvalidParam = "ErrInvalidParam"
	ErrNotFound     = "ErrNotFound"
	ErrInvalidKind  = "ErrInvalidKind"
	ErrPathTaken    = "ErrPathTaken"

	ErrInvalidSource = "ErrInvalidSrc"

	ErrInvalidTarget = "ErrInvalidTgt"

	ErrInvalidParent = "ErrBadParent"

	ErrProjectRequired = "ErrProjRequired"

	ErrStaleVersion = "ErrStaleVersion"

	ErrSortTied = "ErrSortTied"

	// ErrBatchReject 是多项批量写被整体拒绝时的公共主消息；单条请求仍给该条的具体原因。
	ErrBatchReject = "navBatchReject"
)

// StatusFor 只声明拒绝原因对应的 HTTP 状态；文案由词库统一取词。
// 未登记的 key 按内部错误处理，不把未知业务形状静默降成 400。
func StatusFor(key string) int {
	// 带参消息事实的 key 形如 `ErrX|参数`：状态只看 key 本体。
	if base, _, found := strings.Cut(key, "|"); found {
		key = base
	}
	switch key {
	case ErrNotFound, MsgNavMissing:
		return http.StatusNotFound
	case ErrPathTaken, ErrStaleVersion:
		return http.StatusConflict
	case MsgNavBadParam, ErrInvalidParam, ErrInvalidKind, ErrInvalidSource, ErrInvalidTarget,
		ErrInvalidParent, ErrProjectRequired, ErrSortTied, ErrBatchReject, NoPublicPath:
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// Err 在声明处同时给出业务状态：调用方不再各写一份 key→状态 switch。
func Err(key string) error { return facing.WithStatus(facing.New(key), StatusFor(key)) }

func ErrDetail(key, detail string) error {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return Err(key)
	}
	return facing.WithBlockedItems(Err(key), []facing.BlockedItem{{Name: detail, ReasonKey: key}})
}

const (
	TranslationHeading = "navTrHeading"

	ErrRowCountMismatch   = "ErrRowCountDiff"
	ErrStorageUnavailable = "ErrStoreUnavail"
	ErrContextInvalid     = "ErrContextBad"
	ErrSourceChanged      = "ErrSrcChanged"
	ErrNotTranslatable    = "ErrNavTrBlocked"
	ErrSaveFailed         = "ErrSaveFailed"
	ErrProjectListFailed  = "ErrProjListFail"

	Heading      = "navHeading"
	ActionDone   = "navActionDone"
	NoPublicPath = "navNoPublicPath"

	InternalKey = "ErrNavInternal"

	KindFooter       = "navKindFooter"
	KindFooterMobile = "navMobFooter"
	KindHeader       = "navKindHeader"
	KindHeaderMobile = "navMobHeader"

	PanelBlockNameMenu         = "navBlockMenu"
	PanelBlockNameHeader       = "navBlockHeader"
	PanelBlockNameHeaderMobile = "navBlkMobHead"
	PanelBlockNameFooter       = "navBlockFooter"
	PanelBlockNameFooterMobile = "navBlkMobFoot"
	PanelBlockNamePanel        = "navBlockPanel"

	SourcePage     = "navSourcePage"
	SourceArticle  = "navSrcArticle"
	SourceProduct  = "navSourceProd"
	SourceCategory = "navSrcCategory"
)

// MsgNavMissing 是页面使用的消息词条。
const MsgNavMissing = "MsgNavMissing"

// MsgNavBadParam 是页面使用的消息词条。
const MsgNavBadParam = "MsgNavBadParam"
