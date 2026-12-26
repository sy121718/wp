package workbenchenums

import (
	"net/http"

	"go_wp/pkg/facing"
	"go_wp/pkg/response"
)

const MsgDashboardTitle = "MsgDashTitle"

const MsgInternalError = response.InternalKey

const MsgCompileFailed = "MsgCompileFail"

const ErrStructureTemplateFieldBinding = "ErrStructBind"

const ErrPreviewFieldBindingUnsupported = "ErrPrevBindNA"

const ErrPreviewActionTargetUnavailable = "ErrPrevTgtGone"

const ErrPreviewDocumentInvalid = "ErrWbPrevDocBad"

const ErrTemplateEntityTypeMismatch = "ErrTplEntityDif"

const ErrTemplateFieldBindingInvalid = "ErrTplBindBad"

const ErrTemplateProjectScope = "ErrTplProjScope"

const ErrInstanceNoDocument = "ErrInstDocGone"

const ErrInstanceSaveRejected = "ErrInstSaveDeny"

const ErrMissingPageID = "ErrWbMissPageId"

const ErrPageNotFound = "ErrWbPgMissing"

const ErrMissingBlockID = "ErrMissBlockId"

const ErrBlockNotFound = "ErrWbBlockMiss"

const ErrTemplateNotFound = "ErrWbTplMissing"

const ErrTemplateParamRequired = "ErrTplParamNeed"

const ErrPreviewParamsRequired = "ErrPrevArgsNeed"

const ErrPreviewParamsIncomplete = "ErrPrevArgsMiss"

const ErrPreviewEntityIDRequired = "ErrPrevEntityID"

const ErrDraftDecodeFailed = "ErrDraftDecFail"

const ErrDraftVersionStale = "ErrWbDraftStale"

const ErrTemplateDocumentEmpty = "ErrWbTplDocNil"

const ErrInstanceNotFound = "ErrInstanceMiss"

const ErrInstanceEditNotAssembled = "ErrInstEditNA"

const ErrContentTemplateEditNotAssembled = "ErrCntTplEditNA"

const ErrContentTemplatePreviewNotAssembled = "ErrCntTplPrevNA"

const ErrStructureTemplatePreviewNotAssembled = "ErrStructPrevNA"

const ErrDraftEncodeFailed = "ErrDraftEncFail"

const ErrBlockEncodeFailed = "ErrBlockEncFail"

const ErrTemplateEncodeFailed = "ErrWbTplEncFail"

const ErrEditorMetaEncodeFailed = "ErrWbMetaEncode"

const ErrComponentSchemaBuildFailed = "ErrCompScBuild"

const ErrComponentSchemaEncodeFailed = "ErrCompScEncode"

const ErrSaveParamsIncomplete = "ErrSaveArgsMiss"

const ErrDetachConfirmRequired = "ErrWbDetachOK"

const ErrDraftDocumentEmpty = "ErrDraftDocNil"

const TitleEditor = "wbTitleEditor"

const TitleEditorPrefix = "wbEditorPrefix"

const TitleBlockPrefix = "wbBlockPrefix"

const TitleTemplatePrefix = "wbTplPrefix"

const TitleInstance = "wbTitleInstance"

const ModeFollowTemplate = "wbModeFollowTpl"

const ModeDocument = "wbModeDocument"

// StatusOf 声明每个业务错误 key 的真实 HTTP 状态码：出口只调
// response.ErrorStatusAuto，由声明处决定状态，handler 不再逐处硬写。
// 未登记的 key 返回 0，走出口第 ②③ 档（业务事实 400 / 其余 500）。
func StatusOf(key string) int {
	switch key {
	case ErrMissingPageID, ErrMissingBlockID, ErrTemplateParamRequired,
		ErrPreviewParamsRequired, ErrPreviewParamsIncomplete, ErrPreviewEntityIDRequired,
		ErrDraftDecodeFailed, ErrDraftDocumentEmpty, ErrTemplateDocumentEmpty,
		ErrSaveParamsIncomplete:
		return http.StatusBadRequest
	case ErrPageNotFound, ErrBlockNotFound, ErrTemplateNotFound, ErrInstanceNotFound:
		return http.StatusNotFound
	case ErrDraftVersionStale, ErrDetachConfirmRequired:
		return http.StatusConflict
	case ErrInstanceEditNotAssembled, ErrContentTemplateEditNotAssembled,
		ErrContentTemplatePreviewNotAssembled, ErrStructureTemplatePreviewNotAssembled:
		return http.StatusServiceUnavailable
	case ErrInstanceNoDocument, ErrInstanceSaveRejected, ErrPreviewDocumentInvalid, MsgCompileFailed,
		ErrPreviewActionTargetUnavailable, ErrStructureTemplateFieldBinding, ErrPreviewFieldBindingUnsupported,
		ErrTemplateProjectScope, ErrTemplateEntityTypeMismatch, ErrTemplateFieldBindingInvalid:
		return http.StatusUnprocessableEntity
	case ErrDraftEncodeFailed, ErrBlockEncodeFailed, ErrTemplateEncodeFailed,
		ErrEditorMetaEncodeFailed, ErrComponentSchemaBuildFailed, ErrComponentSchemaEncodeFailed:
		return http.StatusInternalServerError
	}
	return 0
}

func Err(key string) error {
	err := facing.New(key)
	if status := StatusOf(key); status != 0 {
		return facing.WithStatus(err, status)
	}
	return err
}

// PreviewProblem 保留编译器允许公开的诊断，文本已按请求语言取词。
func PreviewProblem(message string) error {
	return facing.WithStatus(facing.NewText(message), StatusOf(MsgCompileFailed))
}

// MissingPreviewEntity 的实体类型由调用方按请求语言填入提示。
func MissingPreviewEntity(message string) error {
	return facing.WithStatus(facing.NewText(message), StatusOf(ErrPreviewEntityIDRequired))
}
