package mailenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	MsgSendSuccess       = "MsgMlSendOk"
	MsgSaveSuccess       = "MsgMlSaveOk"
	MsgDeleteSuccess     = "MsgMlDeleteOk"
	MsgImportSuccess     = "MsgMlImpSuccess"
	MsgTestSent          = "MsgMlTestSent"
	MsgCampaignStarted   = "MsgMlCampStart"
	MsgAutomationStarted = "MsgMlAutoStart"
)

const (
	ErrTestLog          = "ErrMlTestLog"
	ErrInvalidParam     = "ErrMlBadParam"
	ErrAccountNotFound  = "ErrMlAccMissing"
	ErrTemplateNotFound = "ErrMlTplMissing"
	// ErrTemplateSystem 是预置模板不可删除（注册验证 / 找回密码 / 订单通知等链路挂在这些模板上）。
	ErrTemplateSystem     = "ErrMlTplSystem"
	ErrContactNotFound    = "ErrMlCtMissing"
	ErrCampaignNotFound   = "ErrMlCampMiss"
	ErrAccountDisabled    = "ErrMlAccountOff"
	ErrAccountIncomplete  = "ErrMlAccPartial"
	ErrSuppressed         = "ErrMlSuppressed"
	ErrEmailRequired      = "ErrMlEmailNeed"
	ErrEmailInvalid       = "ErrMlEmailBad"
	ErrContactEmailExists = "ErrMlCtMailUsed"
	ErrContactTagEmpty    = "ErrMlCtTagEmpty"

	ErrConsentSourceRequired    = "ErrMlNeedCons"
	ErrImportEmpty              = "ErrMlImpEmpty"
	ErrImportTooLarge           = "ErrMlImportSize"
	ErrImportCsvBad             = "mailCsvBad"
	ErrCampaignNotDraft         = "ErrMlCampLocked"
	ErrCampaignNoRecipient      = "ErrMlCampNoRcpt"
	ErrCipherSecretMissing      = "ErrMlNoCryptKey"
	ErrCipherUnavailable        = "ErrMlCipherNA"
	ErrTemplateSyntax           = "ErrMlTplSyntax"
	ErrCampaignSending          = "ErrMlCampSends"
	ErrAutomationNotFound       = "ErrMlAutoMiss"
	ErrAutomationActive         = "mailAutoActive"
	ErrAutomationTriggerInvalid = "ErrMlBadTrigger"
	ErrAutomationGraphInvalid   = "ErrMlBadGraph"
	ErrAutomationRunExists      = "ErrMlRunExists"
	ErrAutomationRunNotFound    = "ErrMlRunMissing"

	ErrTrackLinkInvalid       = "ErrMlBadTrkLink"
	ErrUnsubscribeLinkInvalid = "ErrMlBadUnsub"

	// ErrNoSiteBaseURL 是营销发送缺少进程级站点基址（WP_SITE_BASE_URL）的业务错误。
	ErrNoSiteBaseURL = "mailNoBaseURL"

	// ErrUnsubscribeOneClickMissing 是 One-Click 退订缺少 RFC 8058 请求体参数的业务错误。
	ErrUnsubscribeOneClickMissing = "mail1ClickMiss"

	// ErrTemplateVersionConflict 是模板乐观锁冲突（编辑基线版本落后）。
	ErrTemplateVersionConflict = "mailTplConflict"
	// ErrSegmentCondInvalid 是分群条件树非法（字段/操作符/深度/值越界）。
	ErrSegmentCondInvalid = "mailSegCondBad"
	// ErrSegmentNotFound 是分群不存在。
	ErrSegmentNotFound = "mailSegNotFound"
	// ErrListNotFound 是列表不存在。
	ErrListNotFound = "mailListGone"
	// ErrDoubleOptInPending 是订阅需确认（double opt-in）的受控业务事实。
	ErrDoubleOptInPending = "mailOptInPend"
	// ErrCaptchaInvalid 是公共订阅验证码错误或已过期。
	ErrCaptchaInvalid = "mailCaptchaBad"

	MsgUnsubscribeDoneTitle = "MsgMlUnsubTitle"
	MsgUnsubscribeDoneBody  = "MsgMlUnsubBody"
	MsgUnsubscribeDoneNote  = "MsgMlUnsubNote"

	ErrBatchReject = "mailBatchReject"

	ErrInternal = "ErrMlInternal"
)

const (
	NoticeBulkAllDone    = "MsgMlAllDone"
	NoticeBulkAllSkipped = "MsgMlAllSkipped"
	NoticeBulkPartial    = "MsgMlPartial"

	NoticeAutomationTick = "MsgMlAutoTick"

	NoticeTemplateListFailed = "MsgMlTplFailed"

	NoticeContactStatusBad = "MsgMlCtStBad"

	NoticeCampaignIDRequired = "MsgMlCampIDNeed"
	NoticeRunIDRequired      = "MsgMlRunIDNeed"
)

// errStatuses 是业务错误的 HTTP 语义声明：缺失 404、冲突 409、参数 400、内部 500。
// 未登记的 key 按参数错误处理（与共享出口的默认档一致）。
var errStatuses = map[string]int{
	ErrAccountNotFound:       http.StatusNotFound,
	ErrTemplateNotFound:      http.StatusNotFound,
	ErrTemplateSystem:        http.StatusConflict,
	ErrContactNotFound:       http.StatusNotFound,
	ErrCampaignNotFound:      http.StatusNotFound,
	ErrAutomationNotFound:    http.StatusNotFound,
	ErrAutomationActive:      http.StatusConflict,
	ErrAutomationRunNotFound: http.StatusNotFound,

	ErrAccountDisabled:     http.StatusForbidden,
	ErrContactEmailExists:  http.StatusConflict,
	ErrCampaignNotDraft:    http.StatusConflict,
	ErrCampaignNoRecipient: http.StatusConflict,
	ErrCampaignSending:     http.StatusConflict,
	ErrAutomationRunExists: http.StatusConflict,
	ErrSuppressed:          http.StatusConflict,

	ErrImportTooLarge: http.StatusRequestEntityTooLarge,

	ErrCipherSecretMissing: http.StatusInternalServerError,
	ErrCipherUnavailable:   http.StatusInternalServerError,
	ErrInternal:            http.StatusInternalServerError,
	ErrTestLog:             http.StatusInternalServerError,

	ErrNoSiteBaseURL:              http.StatusConflict,
	ErrUnsubscribeOneClickMissing: http.StatusBadRequest,
	ErrTemplateVersionConflict:    http.StatusConflict,
	ErrSegmentCondInvalid:         http.StatusBadRequest,
	ErrSegmentNotFound:            http.StatusNotFound,
	ErrListNotFound:               http.StatusNotFound,
	ErrDoubleOptInPending:         http.StatusAccepted,
	ErrCaptchaInvalid:             http.StatusBadRequest,
}

// StatusFor 返回业务错误声明的 HTTP 状态；未登记按参数错误处理。
func StatusFor(key string) int {
	if status, ok := errStatuses[key]; ok {
		return status
	}
	return http.StatusBadRequest
}

// Err 只声明 key 与状态码；文案由词库统一取词。
func Err(key string) error { return facing.WithStatus(facing.New(key), StatusFor(key)) }

// BlockedCampaignKeys 是活动阻断原因 key 到业务错误 key 的映射（错误 key 走词库取词）。
var blockedCampaignErrors = map[string]string{
	"mailBlockNoTpl": ErrTemplateNotFound,
	"mailBlockNoAud": ErrCampaignNoRecipient,
	"mailBlockAcct":  ErrAccountDisabled,
	"mailBlockBase":  ErrNoSiteBaseURL,
}

// BlockerErr 把活动阻断原因 key 转成对应业务错误。
func BlockerErr(blocker string) error {
	if key, ok := blockedCampaignErrors[blocker]; ok {
		return Err(key)
	}
	return Err(ErrInvalidParam)
}

// MsgMailFailed 是页面使用的消息词条。
const MsgMailFailed = "MsgMailFailed"
