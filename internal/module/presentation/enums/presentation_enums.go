package presentationenums

import (
	"fmt"
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	ErrActionTargetInUse = "presentation.err.actionTargetInUse"
	MsgCreateSuccess     = "MsgCreateSuccess"
	MsgRebuildSuccess    = "MsgRebuildSuccess"
	MsgListSuccess       = "MsgListSuccess"
	MsgDetailSuccess     = "MsgDetailSuccess"
	MsgDeleteSuccess     = "MsgDeleteSuccess"

	MsgPreviewSuccess = "MsgPreviewSuccess"

	MsgUpdateURLSuccess = "MsgUpdateURLSuccess"

	ErrInvalidParam  = "ErrInvalidParam"
	ErrNotFound      = "ErrNotFound"
	ErrNoTemplate    = "ErrNoTemplate"
	ErrEntityMissing = "ErrEntityMissing"
	ErrBuildFailed   = "ErrBuildFailed"

	ErrSiteFormRateLimited   = "presentation.err.siteFormRateLimited"
	ErrSiteFormDeclMissing   = "presentation.err.siteFormDeclMissing"
	ErrSiteFormFieldRequired = "presentation.err.siteFormFieldRequired"
	ErrSiteFormOptionInvalid = "presentation.err.siteFormOptionInvalid"
	ErrSiteFormValueTooLong  = "presentation.err.siteFormValueTooLong"

	ErrProjectRequired = "ErrProjectRequired"

	ErrProjectNotFound = "ErrProjectNotFound"

	ErrRegistryMissing = "ErrRegistryMissing"

	ErrTemplateTypeMismatch = "ErrTemplateTypeMismatch"

	ErrInvalidPath = "ErrInvalidPath"

	ErrSamePath = "ErrSamePath"

	ErrPathOccupied = "ErrPathOccupied"

	ErrDetachConfirmRequired = "presentation.err.detachConfirmRequired"

	ErrRollbackTargetMiss = "presentation.err.rollbackTargetMiss"

	ErrRollbackFailed = "presentation.err.rollbackFailed"

	ErrSnapshotMismatch = "presentation.err.snapshotMismatch"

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

// 站点表单提交（core.form 收件）的错误事实：429 限流、404 无声明、400 字段级拒绝。
// 常量是 key，函数是带状态的事实构造（与 ActionTargetInUse 同形态）。
func SiteFormRateLimited() error { return facing.WithStatus(Err(ErrSiteFormRateLimited), 429) }

func SiteFormDeclMissing() error {
	return facing.WithStatus(Err(ErrSiteFormDeclMissing), http.StatusNotFound)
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
