package service

import workbenchdto "go_wp/internal/module/workbench/dto"

// OverviewTrendBar 将百分比换算为后台趋势图的纵向布局。
func OverviewTrendBar(percent int) workbenchdto.OverviewTrendBar {
	const axis = 135
	height := float64(percent*axis) / 100
	return workbenchdto.OverviewTrendBar{Y: axis - height, Height: height}
}
