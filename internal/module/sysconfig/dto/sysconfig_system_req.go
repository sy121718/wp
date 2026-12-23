package sysconfigdto

type SystemSaveReq struct {
	DefaultLang       string `json:"defaultLang" form:"defaultLang" binding:"required"`
	SiteLangURLMode   string `json:"siteLangURLMode" form:"siteLangURLMode" binding:"required"`
	DefaultCountry    string `json:"defaultCountry" form:"defaultCountry" binding:"required"`
	DefaultCurrency   string `json:"defaultCurrency" form:"defaultCurrency" binding:"required"`
	I18NVersion       int64  `json:"i18nVersion" form:"i18nVersion" binding:"required,gt=0"`
	TradeVersion      int64  `json:"tradeVersion" form:"tradeVersion" binding:"required,gt=0"`
	AppearanceVersion int64  `json:"appearanceVersion" form:"appearanceVersion"`
	ThemeMode         string `json:"themeMode" form:"themeMode"`
	ThemePalette      string `json:"themePalette" form:"themePalette"`
	CustomPrimary     string `json:"customPrimary" form:"customPrimary"`
	LoginPreset       string `json:"loginPreset" form:"loginPreset"`
	LoginStyle        string `json:"loginStyle" form:"loginStyle"`
	BrandDomain       string `json:"brandDomain" form:"brandDomain"`
	CDNVersion        int64  `json:"cdnVersion" form:"cdnVersion"`
	CDNEdgeMaxAge     string `json:"cdnEdgeMaxAge" form:"cdnEdgeMaxAge"`
	CDNCFEnabled      string `json:"cdnCfEnabled" form:"cdnCfEnabled"`
	CDNCFAPIToken     string `json:"cdnCfApiToken" form:"cdnCfApiToken"`
	CDNCFClearToken   string `json:"cdnCfClearToken" form:"cdnCfClearToken"`
	CDNCFZoneID       string `json:"cdnCfZoneId" form:"cdnCfZoneId"`
	CDNCFZoneMap      string `json:"cdnCfZoneMap" form:"cdnCfZoneMap"`
	CDNCFScheme       string `json:"cdnCfScheme" form:"cdnCfScheme"`
	CDNCFDebounce     string `json:"cdnCfDebounce" form:"cdnCfDebounce"`
}
