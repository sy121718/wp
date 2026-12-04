package l10nenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

// 翻译中心的对外错误：只给 key 与状态码，文案归词库。
const (
	ErrInvalidParam = "l10nBadParam"
	ErrNoEntity     = "l10nNoEntity"
	ErrNotFound     = "l10nNotFound"
	ErrConflict     = "l10nConflict"
	ErrWriteFail    = "l10nWriteFail"
	ErrImportFail   = "l10nImportFail"
)

// Err 只声明 key 与状态码；文案由词库在出口统一取词。
func Err(key string) error {
	return facing.WithStatus(facing.New(key), StatusFor(key))
}

// StatusFor 给错误 key 的真实语义状态码。
func StatusFor(key string) int {
	switch key {
	case ErrInvalidParam, ErrImportFail:
		return http.StatusBadRequest
	case ErrNoEntity, ErrNotFound:
		return http.StatusNotFound
	case ErrConflict:
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

// BadRequest 是参数错误事实。
func BadRequest() error { return Err(ErrInvalidParam) }
