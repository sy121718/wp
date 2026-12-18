package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:templates
var templatesFS embed.FS

// SelectTemplate 等是公共 Jet 原子控件在后台及组件模板集中的唯一逻辑键。
const (
	SelectTemplate        = "ui/select.jet"
	HoldButtonTemplate    = "ui/hold_button.jet"
	StepperTemplate       = "ui/stepper.jet"
	VernierRangeTemplate  = "ui/vernier_range.jet"
	SegmentedTemplate     = "ui/segmented.jet"
	ResetDotTemplate      = "ui/reset_dot.jet"
	GuardedSwitchTemplate = "ui/guarded_switch.jet"
	CountRingTemplate     = "ui/count_ring.jet"
	InlineEditTemplate    = "ui/inline_edit.jet"
	DismissChipTemplate   = "ui/dismiss_chip.jet"
	SplitButtonTemplate   = "ui/split_button.jet"
	PushRangeTemplate     = "ui/push_range.jet"
	AspectLockTemplate    = "ui/aspect_lock.jet"
	TokenSearchTemplate   = "ui/token_search.jet"
	PrivateValueTemplate  = "ui/private_value.jet"
	BudgetGaugeTemplate   = "ui/budget_gauge.jet"
	SpendingDonutTemplate = "ui/spending_donut.jet"
	DotBarsTemplate       = "ui/dot_bars.jet"
	ForecastBandTemplate  = "ui/forecast_band.jet"
	ScanRingTemplate      = "ui/scan_ring.jet"
)

// TemplatesFS 返回公共 UI 模板源，逻辑键以 admin/、partials/ 或 ui/ 开头。
//
// 应用装配时把它与业务模板合并进同一复合 FS，逻辑键不变。
func TemplatesFS() fs.FS {
	sub, err := fs.Sub(templatesFS, "templates")
	if err != nil {
		panic("pkg/view/ui: 公共模板 embed 子目录失败: " + err.Error())
	}
	return sub
}
