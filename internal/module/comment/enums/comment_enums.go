package commentenums

import (
	"fmt"
	"strings"

	"go_wp/pkg/facing"
)

const (
	StatusPending = "pending"

	StatusApproved = "approved"

	StatusRejected = "rejected"

	StatusSpam = "spam"
)

func Statuses() []string {
	return []string{StatusPending, StatusApproved, StatusRejected, StatusSpam}
}

func IsValidStatus(status string) bool {
	switch status {
	case StatusPending, StatusApproved, StatusRejected, StatusSpam:
		return true
	default:
		return false
	}
}

func IsReviewableStatus(status string) bool {
	switch status {
	case StatusApproved, StatusRejected, StatusSpam:
		return true
	default:
		return false
	}
}

const (
	MaxBodyLen = 2000

	MinBodyLen = 1

	MaxEntityTypeLen = 40

	MaxEntityIDLen = 64

	MaxKeywordLen = 64

	MaxAuthorIPHashLen = 64
)

const (
	DefaultPageSize = 20

	MaxPageSize = 50

	MaxReviewIDs = 200
)

const (
	ErrInvalidParam = "ErrCmtBadParam"

	ErrProjectRequired = "ErrCmtNeedProj"

	ErrEntityTypeUnknown = "ErrCmtEntTypUnk"

	ErrEntityIDInvalid = "ErrCmtBadEntID"

	ErrBodyRequired = "ErrCmtBodyNeed"

	ErrBodyTooLong = "ErrCmtLongBody"

	ErrRateLimited = "ErrCmtRateLimit"

	ErrNotAllowed = "ErrCmtDenied"

	ErrLoginRequired = "ErrCmtLoginNeed"

	ErrCSRFRequired = "ErrCmtCsrfNeed"

	ErrUnavailable = "ErrCmtUnavail"

	ErrNothingSelected = "ErrCmtNoneSel"

	ErrParentInvalid = "ErrCmtParentBad"

	ErrCommentsClosed = "ErrCmtClosed"

	ErrRatingInvalid = "ErrCmtBadRate"
)

const (
	MsgSubmitPending = "MsgCmtSendPend"

	MsgReviewApproved = "MsgCmtApproved"

	MsgReviewRejected = "MsgCmtRejected"
)

func ErrDetail(key, detail string) error {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return Err(key)
	}
	return fmt.Errorf("%w: %s", Err(key), detail)
}

func Err(key string) error {
	return facing.New(key)
}

type LabelPair struct {
	Key      string
	Fallback string
}

const (
	LabelKeyStatusPending  = "cmtStatusPend"
	LabelKeyStatusApproved = "cmtStApproved"
	LabelKeyStatusRejected = "cmtStRejected"
	LabelKeyStatusSpam     = "cmtStatusSpam"

	LabelStatusPending  = "待审核"
	LabelStatusApproved = "已通过"
	LabelStatusRejected = "已驳回"
	LabelStatusSpam     = "垃圾"
)

func StatusLabel(status string) LabelPair {
	switch status {
	case StatusPending:
		return LabelPair{LabelKeyStatusPending, LabelStatusPending}
	case StatusApproved:
		return LabelPair{LabelKeyStatusApproved, LabelStatusApproved}
	case StatusRejected:
		return LabelPair{LabelKeyStatusRejected, LabelStatusRejected}
	case StatusSpam:
		return LabelPair{LabelKeyStatusSpam, LabelStatusSpam}
	default:
		return LabelPair{"", status}
	}
}

const (
	MsgPageTitle = "cmtMenu"

	LabelKeyColBody     = "cmtColBody"
	LabelKeyColEntity   = "cmtColEntity"
	LabelKeyColEntityID = "cmtColEntityId"
	LabelKeyColAuthor   = "cmtColAuthor"
	LabelKeyColStatus   = "cmtColStatus"
	LabelKeyColTime     = "cmtColTime"
	LabelKeyColActions  = "cmtColActions"

	LabelKeyFilterStatus     = "cmtFilterStatus"
	LabelKeyFilterEntityType = "cmtEntityType"
	LabelKeyFilterKeyword    = "cmtFilterKeyw"
	LabelKeyFilterAll        = "cmtFilterAll"
	LabelKeyFilterSearch     = "cmtFilterSearch"
	LabelKeyFilterReset      = "cmtFilterReset"

	LabelKeyActionApprove = "cmtApprove"
	LabelKeyActionReject  = "cmtActionReject"

	LabelKeyEmpty     = "cmtNoComments"
	LabelKeyEmptyHint = "cmtEmptyHint"
	LabelKeyHint      = "cmtHint"

	LabelKeyDoneApproved = "cmtDoneApprove"
	LabelKeyDoneRejected = "cmtDoneReject"

	LabelKeyErrNothingSelected = "ErrCmtNoPick"
	LabelKeyProjectRequired    = "cmtProjectNeed"
	LabelKeyNoProject          = "cmtNoProject"
	LabelKeyLoadFailed         = "cmtLoadFailed"
)

var PageTitle = LabelPair{MsgPageTitle, "评论审核"}

const (
	LabelColBody     = "内容"
	LabelColEntity   = "评论对象"
	LabelColEntityID = "对象 id"
	LabelColAuthor   = "评论人"
	LabelColStatus   = "状态"
	LabelColTime     = "提交时间"
	LabelColActions  = "操作"

	LabelFilterStatus     = "状态"
	LabelFilterEntityType = "实体类型"
	LabelFilterKeyword    = "关键词"
	LabelFilterAll        = "全部"
	LabelFilterSearch     = "筛选"
	LabelFilterReset      = "重置"

	LabelActionApprove = "通过"
	LabelActionReject  = "驳回"

	LabelEmpty     = "没有符合条件的评论。"
	LabelEmptyHint = "换一个筛选条件，或等访客提交新的评论。"
	LabelHint      = "评论按「站点工程 + 实体」隔离；只有「已通过」的评论会出现在公开页面上。"

	LabelErrNothingSelected = "没有选择任何评论。"
	LabelProjectRequired    = "请先选择站点工程：评论按工程隔离。"
	LabelNoProject          = "还没有站点工程：评论按工程隔离，先建一个工程再看这一页。"
	LabelLoadFailed         = "评论列表暂时读不出来 —— 稍后重试。"
)
