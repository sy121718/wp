package commentenums

import (
	"fmt"
	"net/http"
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
	err := facing.New(key)
	switch key {
	case ErrUnavailable:
		return facing.WithStatus(err, http.StatusServiceUnavailable)
	case ErrRateLimited:
		return facing.WithStatus(err, http.StatusTooManyRequests)
	case ErrInvalidParam:
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return err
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
	LabelKeyFilterAll    = "cmtFilterAll"
	LabelKeyDoneApproved = "cmtDoneApprove"
	LabelKeyDoneRejected = "cmtDoneReject"

	LabelFilterAll = "全部"
)

// SiteForbidden 拒绝超出站点授权范围的访客请求，沿用公开参数错误键，避免暴露工程归属。
func SiteForbidden() error {
	return facing.WithStatus(facing.New(ErrInvalidParam), http.StatusForbidden)
}
