package inventorydto

// SettingsPreview 是仓库设置「试算预览」：按当前设置给一个示例日均出库算出补货点与建议量。
// 只做演示：日均取 10 件/天，让运营直观看到窗口/提前期/安全天数/补货周期如何影响结果。
type SettingsPreview struct {
	SampleDaily        int
	LeadDays           int
	SafetyDays         int
	ReplenishDays      int
	ReorderPoint       int
	SuggestWithTransit int
}

// BuildSettingsPreview 按当前设置（提前期 / 安全天数 / 补货周期）算示例补货点。
func BuildSettingsPreview(lead, safety, replenish int) *SettingsPreview {
	const sampleDaily = 10
	return &SettingsPreview{
		SampleDaily: sampleDaily, LeadDays: lead, SafetyDays: safety, ReplenishDays: replenish,
		ReorderPoint:       sampleDaily * (lead + safety),
		SuggestWithTransit: sampleDaily * (lead + safety + replenish),
	}
}
