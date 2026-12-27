package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:templates
var templatesFS embed.FS

// SelectTemplate 等是公共 Jet 原子控件在后台及组件模板集中的唯一逻辑键。
const (
	SelectTemplate        = "ui/select.html"
	HoldButtonTemplate    = "ui/hold_button.html"
	StepperTemplate       = "ui/stepper.html"
	VernierRangeTemplate  = "ui/vernier_range.html"
	SegmentedTemplate     = "ui/segmented.html"
	ResetDotTemplate      = "ui/reset_dot.html"
	GuardedSwitchTemplate = "ui/guarded_switch.html"
	CountRingTemplate     = "ui/count_ring.html"
	InlineEditTemplate    = "ui/inline_edit.html"
	DismissChipTemplate   = "ui/dismiss_chip.html"
	SplitButtonTemplate   = "ui/split_button.html"
	PushRangeTemplate     = "ui/push_range.html"
	AspectLockTemplate    = "ui/aspect_lock.html"
	TokenSearchTemplate   = "ui/token_search.html"
	PrivateValueTemplate  = "ui/private_value.html"
	BudgetGaugeTemplate   = "ui/budget_gauge.html"
	SpendingDonutTemplate = "ui/spending_donut.html"
	DotBarsTemplate       = "ui/dot_bars.html"
	ForecastBandTemplate  = "ui/forecast_band.html"
	ScanRingTemplate      = "ui/scan_ring.html"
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
