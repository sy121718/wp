package mailenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	MsgSendSuccess       = "mail.msg.sendSuccess"
	MsgSaveSuccess       = "mail.msg.saveSuccess"
	MsgDeleteSuccess     = "mail.msg.deleteSuccess"
	MsgImportSuccess     = "mail.msg.importSuccess"
	MsgTestSent          = "mail.msg.testSent"
	MsgCampaignStarted   = "mail.msg.campaignStarted"
	MsgAutomationStarted = "mail.msg.automationStarted"
)

const (
	ErrInvalidParam       = "mail.err.invalidParam"
	ErrAccountNotFound    = "mail.err.accountNotFound"
	ErrTemplateNotFound   = "mail.err.templateNotFound"
	ErrContactNotFound    = "mail.err.contactNotFound"
	ErrCampaignNotFound   = "mail.err.campaignNotFound"
	ErrAccountDisabled    = "mail.err.accountDisabled"
	ErrAccountIncomplete  = "mail.err.accountIncomplete"
	ErrSuppressed         = "mail.err.suppressed"
	ErrEmailRequired      = "mail.err.emailRequired"
	ErrEmailInvalid       = "mail.err.emailInvalid"
	ErrContactEmailExists = "mail.err.contactEmailExists"
	ErrContactTagEmpty    = "mail.err.contactTagEmpty"

	ErrConsentSourceRequired    = "mail.err.consentSourceRequired"
	ErrImportEmpty              = "mail.err.importEmpty"
	ErrImportTooLarge           = "mail.err.importTooLarge"
	ErrImportCsvBad             = "mailCsvBad"
	ErrCampaignNotDraft         = "mail.err.campaignNotDraft"
	ErrCampaignNoRecipient      = "mail.err.campaignNoRecipient"
	ErrCipherSecretMissing      = "mail.err.cipherSecretMissing"
	ErrCipherUnavailable        = "mail.err.cipherUnavailable"
	ErrTemplateSyntax           = "mail.err.templateSyntax"
	ErrCampaignSending          = "mail.err.campaignSending"
	ErrAutomationNotFound       = "mail.err.automationNotFound"
	ErrAutomationTriggerInvalid = "mail.err.automationTriggerInvalid"
	ErrAutomationGraphInvalid   = "mail.err.automationGraphInvalid"
	ErrAutomationRunExists      = "mail.err.automationRunExists"
	ErrAutomationRunNotFound    = "mail.err.automationRunNotFound"

	ErrTrackLinkInvalid       = "mail.err.trackLinkInvalid"
	ErrUnsubscribeLinkInvalid = "mail.err.unsubscribeLinkInvalid"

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

	MsgUnsubscribeDoneTitle = "mail.msg.unsubscribeDoneTitle"
	MsgUnsubscribeDoneBody  = "mail.msg.unsubscribeDoneBody"
	MsgUnsubscribeDoneNote  = "mail.msg.unsubscribeDoneNote"

	ErrBatchReject = "mailBatchReject"

	ErrInternal = "mail.err.internal"
)

const (
	NoticeBulkAllDone    = "mail.bulk.allDone"
	NoticeBulkAllSkipped = "mail.bulk.allSkipped"
	NoticeBulkPartial    = "mail.bulk.partial"

	NoticeAutomationTick = "mail.msg.automationTick"

	NoticeTemplateListFailed = "mail.page.templateListFailed"

	NoticeContactStatusBad = "mail.page.contactStatusBad"

	NoticeCampaignIDRequired = "mail.page.campaignIDRequired"
	NoticeRunIDRequired      = "mail.page.runIDRequired"
)

const (
	TestMailSubject = "mail.test.mailSubject"
	TestMailText    = "mail.test.mailText"
)

// errStatuses 是业务错误的 HTTP 语义声明：缺失 404、冲突 409、参数 400、内部 500。
// 未登记的 key 按参数错误处理（与共享出口的默认档一致）。
var errStatuses = map[string]int{
	ErrAccountNotFound:       http.StatusNotFound,
	ErrTemplateNotFound:      http.StatusNotFound,
	ErrContactNotFound:       http.StatusNotFound,
	ErrCampaignNotFound:      http.StatusNotFound,
	ErrAutomationNotFound:    http.StatusNotFound,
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
