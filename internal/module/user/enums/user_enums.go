package userenums

import (
	"fmt"
	"go_wp/pkg/facing"
	"net/http"
)

const (
	MsgRegisterSuccess = "MsgUsrRegOk"
	MsgActivateSuccess = "MsgUsrActivated"
	MsgLoginSuccess    = "MsgUsrLoginOk"
	MsgLogoutSuccess   = "MsgUsrLogoutOk"
	MsgProfileSaved    = "MsgUsrProfileOk"
	MsgPreferenceSaved = "MsgUsrPrefSaved"
	MsgPasswordChanged = "MsgUsrPwdChg"
	MsgResetMailSent   = "MsgUsrResetSent"
)

const (
	ErrInvalidParam      = "ErrUsrBadParam"
	ErrUsernameRequired  = "ErrUsrUserNeed"
	ErrUsernameTooShort  = "ErrUsrShortName"
	ErrUsernameTooLong   = "ErrUsrLongName"
	ErrUsernameTaken     = "ErrUsrUserTaken"
	ErrEmailRequired     = "ErrUsrEmailNeed"
	ErrEmailInvalid      = "ErrUsrEmailBad"
	ErrEmailTaken        = "ErrUsrMailTaken"
	ErrPasswordTooShort  = "ErrUsrShortPwd"
	ErrUserNotFound      = "ErrUsrUserMiss"
	ErrActivationInvalid = "ErrUsrBadActv"
	ErrMailUnavailable   = "ErrUsrMailNA"
)

const (
	ErrLoginRequired = "ErrUsrLoginNeed"

	ErrBadCredentials = "ErrUsrBadCreds"

	ErrAccountLocked = "ErrUsrAccLocked"

	ErrAccountDisabled = "ErrUsrAccOff"

	ErrAccountPending = "ErrUsrAccPend"

	ErrPasswordLoginUnavailable = "ErrUsrPwdOff"
	ErrSessionNotFound          = "ErrUsrSessMiss"
	ErrSessionExpired           = "ErrUsrSessStale"
	ErrLogoutFailed             = "ErrUsrLogout"
	ErrOldPasswordWrong         = "ErrUsrBadOldPwd"
	ErrNewPasswordSame          = "ErrUsrSamePwd"
	ErrProfileVisibilityInvalid = "ErrUsrBadVis"
	ErrPageSizeInvalid          = "ErrUsrBadPgSize"
	ErrNotLoggedIn              = "ErrUsrNoSession"

	ErrInternal = "ErrUsrInternal"
)

const (
	MsgCustomerEnabled  = "MsgUsrEnabled"
	MsgCustomerDisabled = "MsgUsrCustOff"
	MsgCustomerUnlocked = "MsgUsrUnlocked"

	MsgCustomerNotLocked = "MsgUsrNotLocked"

	MsgCustomerFailuresCleared = "MsgUsrFailsClr"
	MsgCustomerBulkUnlock      = "MsgCustsUnlock"

	ErrCustomerStatusInvalid = "ErrUsrCustStBad"
)

const (
	StatusDisabled = 0

	StatusActive = 1

	StatusPending = 2

	StatusAll = -1
)

const (
	LabelKeyStatusAll      = "custBadgeAll"
	LabelKeyStatusActive   = "custBadgeActive"
	LabelKeyStatusDisabled = "custBadgeOff"
	LabelKeyStatusPending  = "custBadgePend"
	LabelKeyStatusLocked   = "custBadgeLocked"
	LabelKeyVerified       = "custBadgeVerif"
	LabelKeyUnverified     = "custBadgeUnver"

	LabelKeyPendingHint  = "custStHelpPend"
	LabelKeyLockedHint   = "custHelpLocked"
	LabelKeyFailuresHint = "custStHelpFails"
)

const (
	KeyCustomerCohortTitle              = "custCohTitle"
	KeyCustomerCohortUnavailable        = "custCohUnavail"
	KeyCustomersHeading                 = "custHeading"
	KeyCustomerDetailHeading            = "custDtlHeading"
	KeyCustomerActionDisable            = "custActionOff"
	KeyCustomerActionEnable             = "custActionOn"
	KeyCustomerCapabilityMissing        = "custListNoCap"
	KeyCustomerFormInvalidID            = "custFormBadId"
	KeyCustomerOrdersUnavailable        = "custOrdUnavail"
	KeyCustomerBulkNoneSelected         = "custBulkNoneSel"
	KeyCustomerFilterRfmUnavailable     = "custFiltRfmNA"
	KeyCustomerFilterSegmentUnavailable = "custFiltSegNA"
	KeyCustomerFilterActUnavailable     = "custFiltActNA"
	KeyCustomerFilterTierTruncated      = "custFiltTierCut"
	KeyCustomerFilterTierUnavailable    = "custFiltTierNA"
	KeyCustomerOverviewTitle            = "custOvTitle"
	KeyCustomerActivityTitle            = "custActTitle"
	KeyCustomerRfmTitle                 = "custRfmTitle"
	KeyCustomerRfmTabAll                = "custRfmTabAll"
	KeyCustomerRfmSegmentVip            = "custRfmSegVip"
	KeyCustomerRfmSegmentPotential      = "custRfmPossible"
	KeyCustomerRfmSegmentLowValue       = "custRfmLowValue"
	KeyCustomerRfmUnavailable           = "custRfmUnavail"
	KeyCustomerMembershipUnavailable    = "custMbrUnavail"
	KeyCustomerMembershipNoProject      = "custMbrNoProj"
	KeyCustomerMembershipFailed         = "custMbrFailed"
	KeyCustomerProjectInvalid           = "custProjBad"
)

const (
	LabelStatusAll      = "全部"
	LabelStatusActive   = "正常"
	LabelStatusDisabled = "已停用"
	LabelStatusPending  = "待激活"
	LabelStatusLocked   = "已锁定"
	LabelVerified       = "邮箱已验证"
	LabelUnverified     = "邮箱未验证"

	LabelPendingHint = "待激活：客户还没完成邮箱验证。这类账号本来就登不上去，" +
		"客户验证完邮箱后状态会变成「正常」，那时再决定是否停用。"
	LabelLockedHint = "该账号因连续登录失败被临时锁定（到点会自动解除），客户目前登不上去 —— " +
		"如果确认是本人操作，点「解除锁定」让他不用等。"
	LabelFailuresHint = "该账号有未清零的登录失败次数：再失败几次就会进入锁定。"
)

const LabelEmptyField = "—"

func StatusLabel(status int) (key, fallback string) {
	switch status {
	case StatusActive:
		return LabelKeyStatusActive, LabelStatusActive
	case StatusDisabled:
		return LabelKeyStatusDisabled, LabelStatusDisabled
	case StatusPending:
		return LabelKeyStatusPending, LabelStatusPending
	case StatusAll:
		return LabelKeyStatusAll, LabelStatusAll
	default:
		return "", fmt.Sprintf("未知状态(%d)", status)
	}
}

func EmailVerifiedLabel(verified bool) (key, fallback string) {
	if verified {
		return LabelKeyVerified, LabelVerified
	}
	return LabelKeyUnverified, LabelUnverified
}

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case ErrNotLoggedIn, ErrBadCredentials, ErrSessionExpired:
		status = http.StatusUnauthorized
	case KeyCustomerCapabilityMissing, KeyCustomerCohortUnavailable, KeyCustomerRfmUnavailable, KeyCustomerFilterActUnavailable, KeyCustomerFilterSegmentUnavailable, KeyCustomerFilterRfmUnavailable, KeyCustomerFilterTierUnavailable:
		status = http.StatusServiceUnavailable
	case KeyCustomerFilterTierTruncated:
		status = http.StatusUnprocessableEntity
	case KeyCustomerProjectInvalid, ErrAccountLocked, ErrAccountDisabled, ErrAccountPending, ErrPasswordLoginUnavailable:
		status = http.StatusForbidden
	case ErrUserNotFound, ErrSessionNotFound:
		status = http.StatusNotFound
	case ErrUsernameTaken, ErrEmailTaken:
		status = http.StatusConflict
	case ErrInternal, ErrMailUnavailable, ErrLogoutFailed:
		status = http.StatusInternalServerError
	}
	return facing.WithStatus(facing.New(key), status)
}

// MsgUserMissing 是页面使用的消息词条。
const MsgUserMissing = "MsgUserMissing"
