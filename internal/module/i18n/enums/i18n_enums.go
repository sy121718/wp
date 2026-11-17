package i18nenums

import (
	"errors"
	"net/http"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

const (
	MsgBadRequest = enums.ErrInvalidParams

	ErrI18nKeyEmpty   = "admin.err.i18nKeyEmpty"
	ErrI18nLangEmpty  = "admin.err.i18nLangEmpty"
	ErrI18nValueEmpty = "admin.err.i18nValueEmpty"

	// ErrI18nSelectionEmpty 是「批量删除一条都没选」。
	ErrI18nSelectionEmpty = "admin.err.i18nSelectionEmpty"

	// ErrI18nEntryMissing 是「要删的词条不存在」——整批拒绝时的主 key。
	ErrI18nEntryMissing = "admin.err.i18nEntryMissing"
)

const (
	BulkI18nNoneSelected = "admin.i18nBulk.noneSelected"
	BulkI18nAllDeleted   = "admin.i18nBulk.allDeleted"
	BulkI18nAllSkipped   = "admin.i18nBulk.allSkipped"
	BulkI18nPartial      = "admin.i18nBulk.partial"
)

func Err(key string) error {
	err := facing.New(key)
	if status := StatusOf(key); status != 0 {
		return facing.WithStatus(err, status)
	}
	return err
}

// BadRequest 是「请求参数不合法」的错误声明：key + 状态码只在这里给。
func BadRequest() error {
	return facing.WithStatus(facing.New(MsgBadRequest), http.StatusBadRequest)
}

// StatusOf 给出词条域业务 key 的错误声明状态码；0 表示这个 key 没声明状态。
func StatusOf(key string) int {
	switch key {
	case ErrI18nEntryMissing:
		return http.StatusNotFound
	case ErrI18nKeyEmpty, ErrI18nLangEmpty, ErrI18nValueEmpty, ErrI18nSelectionEmpty:
		return http.StatusBadRequest
	default:
		return 0
	}
}

// i18nMissingEntriesError 携带「哪几条词条不存在」，并实现 facing.BlockedError，
// 让统一出口把明细放进 data.items。
type i18nMissingEntriesError struct {
	items []facing.BlockedItem
}

func (e *i18nMissingEntriesError) Error() string { return "批量删除的词条不存在" }

func (e *i18nMissingEntriesError) BlockedItems() []facing.BlockedItem { return e.items }

// I18nEntryRef 是 controller 交给本函数的最小事实：哪条词条没找到。
type I18nEntryRef struct {
	Key  string
	Lang string
}

// MissingI18nEntries 声明「批量删除里有词条不存在」：主 key + 404，明细进 data.items。
//
// 为什么不是 409：用户下一步是改选（刷新列表看现在还有什么），与「对象存在但
// 当前状态不允许删」是两种处置。整批不删，所以状态取最该先说的那一条。
func MissingI18nEntries(missing []I18nEntryRef) error {
	items := make([]facing.BlockedItem, 0, len(missing))
	for _, m := range missing {
		name := m.Key
		if m.Lang != "" {
			name = m.Key + "|" + m.Lang
		}
		items = append(items, facing.BlockedItem{
			ID:        name,
			Name:      name,
			ReasonKey: ErrI18nEntryMissing,
		})
	}
	base := facing.WithStatus(facing.New(ErrI18nEntryMissing), http.StatusNotFound)
	return errors.Join(base, &i18nMissingEntriesError{items: items})
}
