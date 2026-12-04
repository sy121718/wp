package presentationenums

import (
	"fmt"
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	ErrActionTargetInUse = "ErrPresTgtInUse"
	MsgCreateSuccess     = "MsgCreateSuccess"
	MsgRebuildSuccess    = "MsgRebuildOk"
	MsgListSuccess       = "MsgListSuccess"
	MsgDetailSuccess     = "MsgDetailSuccess"
	MsgDeleteSuccess     = "MsgDeleteSuccess"

	MsgPreviewSuccess = "MsgPrevSuccess"

	MsgUpdateURLSuccess = "MsgUpdateURLOk"

	ErrInvalidParam  = "ErrInvalidParam"
	ErrNotFound      = "ErrNotFound"
	ErrNoTemplate    = "ErrNoTemplate"
	ErrEntityMissing = "ErrEntityMiss"
	ErrBuildFailed   = "ErrBuildFailed"

	ErrSiteFormRateLimited   = "presentation.err.siteFormRateLimited"
	ErrSiteFormStale         = "siteFormStale"
	ErrSiteFormFieldRequired = "presentation.err.siteFormFieldRequired"
	ErrSiteFormOptionInvalid = "presentation.err.siteFormOptionInvalid"
	ErrSiteFormValueTooLong  = "presentation.err.siteFormValueTooLong"

	ErrProjectRequired = "ErrProjectRequired"

	ErrProjectNotFound = "ErrProjectNotFound"

	ErrRegistryMissing = "ErrRegistryMiss"

	ErrTemplateTypeMismatch = "ErrTplTypeDiff"

	ErrInvalidPath = "ErrInvalidPath"

	ErrSamePath = "ErrSamePath"

	ErrPathOccupied = "ErrPathOccupied"

	ErrDetachConfirmRequired = "ErrPresDetachOK"

	ErrRollbackTargetMiss = "ErrUndoTgtMiss"

	ErrRollbackFailed = "ErrPresUndoFail"

	ErrSnapshotMismatch = "ErrPresSnapDiff"

	ErrInputMoved = "presentation.err.inputMoved"
)

func Err(key string) error {
	err := facing.New(key)
	if key == ErrNotFound {
		return facing.WithStatus(err, http.StatusNotFound)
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
	StatusActive = "active"

	StatusDraft = "draft"
)

func ActionTargetInUse() error { return facing.WithStatus(Err(ErrActionTargetInUse), 409) }

// 站点表单提交的错误事实：429 限流、409 表单已失效、400 字段校验失败。
// 常量是 key，函数是带状态的事实构造（与 ActionTargetInUse 同形态）。
func SiteFormRateLimited() error { return facing.WithStatus(Err(ErrSiteFormRateLimited), 429) }

// SiteFormStale 提示访客重新载入当前页面取得有效契约。
func SiteFormStale() error {
	return facing.WithStatus(Err(ErrSiteFormStale), http.StatusConflict)
}

func SiteFormFieldRequired(name string) error {
	return ErrDetail(ErrSiteFormFieldRequired, name)
}

func SiteFormOptionInvalid(name string) error {
	return ErrDetail(ErrSiteFormOptionInvalid, name)
}

func SiteFormValueTooLong(name string) error {
	return ErrDetail(ErrSiteFormValueTooLong, name)
}
