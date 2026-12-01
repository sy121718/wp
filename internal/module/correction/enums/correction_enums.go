package correctionenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

// 业务错误 key：扁平 ASCII、首字符字母、1–15 字符；中英成对归词库。
const (
	ErrReasonRequired   = "ErrCorrReason"
	ErrFieldNotAllowed  = "ErrCorrField"
	ErrDocFrozen        = "ErrCorrFrozen"
	ErrNotFound         = "ErrCorrNone"
	ErrVersionConflict  = "ErrCorrVersion"
	ErrDocNotFound      = "ErrCorrDoc"
	ErrAttachmentAbsent = "ErrCorrAttach"
)

var errStatuses = map[string]int{
	ErrReasonRequired:   http.StatusUnprocessableEntity, // 422
	ErrFieldNotAllowed:  http.StatusUnprocessableEntity, // 422
	ErrDocFrozen:        http.StatusConflict,            // 409
	ErrNotFound:         http.StatusNotFound,            // 404
	ErrVersionConflict:  http.StatusConflict,            // 409
	ErrDocNotFound:      http.StatusNotFound,            // 404
	ErrAttachmentAbsent: http.StatusUnprocessableEntity, // 422
}

// Err 按声明处给 key + 状态码；文案归词库。
func Err(key string) error {
	return facing.WithStatus(facing.New(key), errStatuses[key])
}
