package routers

import "go_wp/pkg/modulekit"

// ModuleSuites 是可选业务套件；不在任何套件里的模块是核心底座。
//
// 套件开关只影响装配/裁剪清单，不改变主路由 Setup 的调用顺序；
// 需要独立二进制时按 ModulePlan 的结果裁剪组合根。
func ModuleSuites() []modulekit.Suite {
	return []modulekit.Suite{
		{Name: "commerce", Modules: []string{"product", "inventory", "order", "payment", "cart", "membership", "purchase", "customer", "giftcard", "loyalty", "affiliate", "subscription", "funnel"}},
		{Name: "mail", Modules: []string{"mail"}},
		{Name: "insight", Modules: []string{"analytics", "seo", "knowledge", "skill", "ai", "imbot", "livechat"}},
	}
}

// ModulePlan 按显式套件开关计算装配/裁剪清单（核心模块恒选中）。
func ModulePlan(enabled ...string) (modulekit.Plan, error) {
	return modulekit.BuildPlan(ModuleManifests(), ModuleSuites(), enabled)
}
