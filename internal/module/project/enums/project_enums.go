package projectenums

import (
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	ErrSiteCodeUsed = "ErrSiteCodeUsed"
	ErrDomainTaken  = "ErrDomainTaken"
	ErrSiteLang     = "ErrSiteLang"
	ErrSitePrimary  = "ErrSitePrimary"
	ErrSiteDefault  = "ErrSiteDefault"
	ErrSiteDraft    = "ErrSiteDraft"
	ErrSiteStale    = "ErrSiteStale"
	ErrDomainStale  = "ErrDomainStale"
	ErrDomainName   = "ErrDomainName"
	ErrDomainTXT    = "ErrDomainTXT"
)

const (
	ErrProjectNotFound = "ErrProjMissing"
	ErrInvalidSettings = "ErrBadSettings"
	ErrInvalidName     = "ErrInvalidName"

	ErrInvalidParam   = "ErrInvalidParam"
	ErrDomainConflict = "httpConflict"

	ErrProjectInternal = "ErrProjInternal"

	ErrProjectRequired = "ErrProjRequired"
)

const (
	ErrThemeNameRequired    = "ErrThemeNameReq"
	ErrThemeNotFound        = "ErrThemeMissing"
	ErrThemeIsActive        = "ErrThemeIsLive"
	ErrThemeDuplicateName   = "ErrThemeDupName"
	ErrThemeProjectIDEmpty  = "ErrThmProjIDNil"
	ErrInvalidThemeSettings = "ErrBadThemeCfg"

	ErrThemeInternal = "ErrThmInternal"
)

const ()

const (
	MsgProjectCreated = "projCreated"
	MsgProjectUpdated = "MsgProjUpdated"
)

const (
	ErrThemeIDRequired = "ErrThemeIDNeed"

	MsgThemeSettingsInvalid = "MsgThemeCfgBad"

	MsgThemeSettingsRefreshFailed = "MsgThmRegenFail"

	ErrSiteSettingsNameRequired = "ErrSiteNeedName"

	// URL 路径模式校验的失败分因：pkg/web/pathkit 返回哨兵错误，控制器按因映射成这里的键。
	ErrBadURLPattern = "ErrBadURLPat"
	ErrURLPatEmpty   = "ErrURLPatEmpty"
	ErrURLPatLong    = "ErrURLPatLong"
	ErrURLPatAbs     = "ErrURLPatAbs"
	ErrURLPatQuery   = "ErrURLPatQuery"
	ErrURLPatChar    = "ErrURLPatChar"
	ErrURLPatPlace   = "ErrURLPatPlace"
	ErrURLPatDup     = "ErrURLPatDup"

	ErrGA4IDInvalid           = "ErrGA4IDInvalid"
	ErrGSCVerificationInvalid = "ErrGSCVerifyBad"
	ErrNotFoundHTMLTooLong    = "ErrLong404HTML"
	ErrLangURLModeInvalid     = "ErrBadLangURL"
	ErrLocaleInvalid          = "ErrLocaleBad"
	ErrLocaleRetireNeeded     = "ErrRetireNeed"
	ErrLocaleRetireFailed     = "ErrRetireFail"

	ErrLocaleNoTranslations = "ErrLocaleNoTrs"

	ErrShippingBaseFeeInvalid       = "ErrBaseShipFee"
	ErrShippingFreeThresholdInvalid = "ErrFreeShipMin"

	MsgSiteSettingsSaved = "MsgSiteCfgSaved"
)

const (
	ThemeOKCreated   = "thmOkCreated"
	ThemeOKActivated = "thmOkActivated"
	ThemeOKDeleted   = "thmOkDeleted"
)

const (
	ErrPanelPassword        = "ErrPanelPwdLong"
	ThemeSettingsBlockUnset = "themeBlockUnset"

	SEOScoreIssueFormat    = "seoIssueFmt"
	SEOScoreSerpTitleEmpty = "seoSerpNoTitle"
	SEOScoreSerpDescEmpty  = "seoSerpNoDesc"

	ThemeSettingsOKSaved         = "themeOkSaved"
	ThemeSettingsErrFieldInvalid = "ErrFieldInvalid"

	SiteLocalesSaved = "cfgLocalesSaved"
)

func Err(key string) error {
	err := facing.New(key)
	base, _, _ := strings.Cut(key, "|")
	switch base {
	case ErrProjectInternal, ErrThemeInternal, ErrLocaleRetireFailed:
		return facing.WithStatus(err, http.StatusInternalServerError)
	case ErrInvalidName, ErrThemeNameRequired, ErrThemeDuplicateName,
		ErrLangURLModeInvalid, ErrLocaleNoTranslations, ErrLocaleInvalid, ErrProjectRequired, ErrInvalidParam, ErrThemeIDRequired, ErrThemeProjectIDEmpty, MsgThemeSettingsInvalid,
		ErrDomainName, ErrDomainTXT, ErrInvalidSettings, ErrInvalidThemeSettings, ErrPanelPassword,
		ErrSiteLang, ErrSitePrimary, SiteSettingsBodyScriptsInvalid, SiteSettingsHeadScriptsInvalid:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrThemeNotFound, ErrProjectNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrLocaleRetireNeeded, ErrDomainConflict, ErrDomainStale, ErrDomainTaken, ErrSiteCodeUsed, ErrSiteDefault, ErrSiteDraft, ErrSiteStale:
		return facing.WithStatus(err, http.StatusConflict)
	}
	return err
}

// LocaleStateConflict 与清单校验错误共用词条，但并发冲突需要刷新后重试。
func LocaleStateConflict() error {
	return facing.WithStatus(facing.New(ErrLocaleInvalid), http.StatusConflict)
}
