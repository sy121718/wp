package projectdto

import (
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/facing"
)

// URLPatternRowResp 是站点设置页里一条 URL 规则的回显行。
type URLPatternRowResp struct {
	Kind    string
	Label   string
	Value   string
	Default string
	// Field 是该种类在表单里的静态控件名。
	Field string
}

// LocaleRowResp 是站点设置页语言清单里的一行。
type LocaleRowResp struct {
	Lang      string
	IsDefault bool
	Enabled   bool
}

// SiteSettingsPageResp 是站点设置页的渲染数据。
type SiteSettingsPageResp struct {
	Title        string
	Menu         string
	Projects     []ProjectResp
	Selected     string
	Name         string
	SiteName     string
	SiteDesc     string
	ContactEmail string

	GA4MeasurementID string

	SearchConsoleVerification string

	HeadScripts string

	BodyScripts string

	HeadScriptsError string
	BodyScriptsError string

	NotFoundHTML string

	ShippingBaseFeeYuan       string
	ShippingFreeThresholdYuan string

	URLPatterns []URLPatternRowResp

	Locales []LocaleRowResp

	LocaleError string

	IndexNowKey string

	LangURLOffWarning bool

	LangURLMode string

	Err facing.Msg

	LangOptions []sysconfigcontract.DictOption
}
