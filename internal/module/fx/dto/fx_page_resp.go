package fxdto

import (
	fxcontract "go_wp/internal/module/fx/contract"
	projectcontract "go_wp/internal/module/project/contract"
)

// SettingsPageResp 是「币种与汇率」设置页的渲染数据（由 service 聚合，控制器只渲染）。
type SettingsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	BaseCurrency    string
	QuoteCurrency   string
	// Currencies 是币对切换器的候选（来自系统字典，不在模板里硬编码）。
	Currencies []string
	Settings        *fxcontract.Settings
	Rates           []*fxcontract.Rate
	SyncLogs        []*fxcontract.SyncLog
	Audits          []*fxcontract.SettingAudit
}

// RateFormResp 是「手工新增汇率」抽屉的渲染数据。
type RateFormResp struct {
	Project string
	Base    string
	Quote   string
}
