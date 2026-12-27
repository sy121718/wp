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

	ErrBadEntity   = "l10nBadEntity"
	ErrBadSlug     = "l10nBadSlug"
	ErrSlugDefLang = "l10nSlugDefLang"
	ErrNoMemory    = "l10nNoMemory"
	ErrNoAI        = "l10nNoAI"
	ErrRoleOutput  = "trRoleOutput"
	ErrBatchScope  = "l10nBatchScope"
	ErrSetConflict = "l10nSetConflict"

	ErrImpEmpty  = "l10nImpEmpty"
	ErrImpNoSlot = "l10nImpNoSlot"
	ErrSlotEmpty = "l10nSlotEmpty"
	ErrCsvRow    = "l10nCsvRow"
	ErrCsvSlot   = "l10nCsvSlot"
	ErrCsvQuote  = "l10nCsvQuote"

	// DetailBatchRow 是批量写入定位明细的 key（第几条 / 槽位 / 语种）。
	DetailBatchRow = "l10nBadRow"
)

// Err 只声明 key 与状态码；文案由词库在出口统一取词。
func Err(key string) error {
	return facing.WithStatus(facing.New(key), StatusFor(key))
}

// StatusFor 给错误 key 的真实语义状态码。
func StatusFor(key string) int {
	switch key {
	case ErrRoleOutput:
		return http.StatusBadGateway
	case ErrInvalidParam, ErrImportFail, ErrBadEntity, ErrBadSlug, ErrSlugDefLang, ErrBatchScope,
		ErrImpEmpty, ErrImpNoSlot, ErrSlotEmpty, ErrCsvRow, ErrCsvSlot, ErrCsvQuote:
		return http.StatusBadRequest
	case ErrNoEntity, ErrNotFound, ErrNoMemory:
		return http.StatusNotFound
	case ErrConflict, ErrSetConflict:
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

// BadRequest 是参数错误事实。
func BadRequest() error { return Err(ErrInvalidParam) }
