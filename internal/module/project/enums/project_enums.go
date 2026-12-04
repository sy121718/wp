package projectenums

import "go_wp/pkg/facing"

const (
	ErrProjectNotFound = "ErrProjMissing"
	ErrInvalidSettings = "ErrBadSettings"
	ErrInvalidName     = "ErrInvalidName"

	ErrInvalidParam = "ErrInvalidParam"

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
	ErrGA4IDInvalid             = "ErrGA4IDInvalid"
	ErrGSCVerificationInvalid   = "ErrGSCVerifyBad"
	ErrNotFoundHTMLTooLong      = "ErrLong404HTML"
	ErrLangURLModeInvalid       = "ErrBadLangURL"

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
	ThemeSettingsStructureCurrent = "thmCurStruct"
	ThemeSettingsBlockUnset       = "themeBlockUnset"

	SEOScoreIssueFormat    = "admin.seo.score.issueFormat"
	SEOScoreSerpTitleEmpty = "admin.seo.score.serpTitleEmpty"
	SEOScoreSerpDescEmpty  = "admin.seo.score.serpDescEmpty"

	ThemeSettingsOKSaved         = "themeOkSaved"
	ThemeSettingsErrFieldInvalid = "ErrFieldInvalid"

	SiteLocalesSaved = "cfgLocalesSaved"
)

func Err(key string) error { return facing.New(key) }
