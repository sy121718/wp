package core

import _ "embed"

// 轨道、效果和导航共用一个样式源，由各组件在自己的节点作用域内编译。
//
//go:embed carousel.css
var carouselCSS string

func CarouselCSS() string { return carouselCSS }

// CarouselPageCount 最后一页的起点最多为 total - perView。
func CarouselPageCount(total, perView, step int) int {
	perView = max(1, perView)
	if total <= perView {
		return 1
	}
	return 2 + (total-perView-1)/max(1, step)
}
