package fxenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

// 业务错误 key：扁平 ASCII、首字符字母、1–15 字符；中英成对归词库。
const (
	ErrRateNotFound   = "ErrFxRateNone"
	ErrRateStale      = "ErrFxRateStale"
	ErrCodeInvalid    = "ErrFxCodeBad"
	ErrRateInvalid    = "ErrFxRateBad"
	ErrProviderFailed = "ErrFxProvFail"
	ErrSyncFailed     = "ErrFxSyncFail"
)

const (
	SourceManual = "manual"
	SourceAuto   = "auto"
)

const (
	SyncStatusOK            = "ok"
	SyncStatusFailed        = "failed"
	SyncStatusPendingReview = "pending_review"
	SyncStatusApproved      = "approved"
	SyncStatusIgnored       = "ignored"
)

var errStatuses = map[string]int{
	ErrRateNotFound:   http.StatusUnprocessableEntity,
	ErrRateStale:      http.StatusUnprocessableEntity,
	ErrCodeInvalid:    http.StatusBadRequest,
	ErrRateInvalid:    http.StatusBadRequest,
	ErrProviderFailed: http.StatusBadGateway,
	ErrSyncFailed:     http.StatusInternalServerError,
}

// Err 按声明处给 key + 状态码；文案归词库。
func Err(key string) error {
	return facing.WithStatus(facing.New(key), errStatuses[key])
}
