package fxdto

// SettingsQuery 是「币种与汇率」设置页的查询参数。
type SettingsQuery struct {
	Project string `form:"project"`
	Base    string `form:"base"`
	Quote   string `form:"quote"`
}

// SaveSettingsForm 是卡片 1（同步参数）的保存表单。
type SaveSettingsForm struct {
	ProjectID             string `form:"projectId"`
	AutoSyncEnabled       string `form:"autoSyncEnabled"`
	Provider              string `form:"provider"`
	DeviationThresholdPct string `form:"deviationThresholdPct"`
	StaleAlertDays        string `form:"staleAlertDays"`
	BlockOnStale          string `form:"blockOnStale"`
}

// AddRateForm 是卡片 2「手工新增汇率」抽屉表单。
type AddRateForm struct {
	ProjectID   string `form:"projectId"`
	BaseCode    string `form:"baseCode"`
	QuoteCode   string `form:"quoteCode"`
	Rate        string `form:"rate"`
	EffectiveAt string `form:"effectiveAt"`
}

// ResolvePendingForm 是卡片 3 的确认 / 忽略表单。
type ResolvePendingForm struct {
	ProjectID string `form:"projectId"`
	LogID     string `form:"logId"`
	Approve   string `form:"approve"`
}
