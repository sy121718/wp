package routers

import (
	adminhttp "go_wp/internal/module/admin/http"
	affiliatehttp "go_wp/internal/module/affiliate/http"
	aihttp "go_wp/internal/module/ai/http"
	analyticshttp "go_wp/internal/module/analytics/http"
	artifacthttp "go_wp/internal/module/artifact/http"
	blockhttp "go_wp/internal/module/block/http"
	blueprinthttp "go_wp/internal/module/blueprint/http"
	buildhttp "go_wp/internal/module/build/http"
	carthttp "go_wp/internal/module/cart/http"
	commenthttp "go_wp/internal/module/comment/http"
	contenthttp "go_wp/internal/module/content/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/http"
	correctionhttp "go_wp/internal/module/correction/http"
	customerhttp "go_wp/internal/module/customer/http"
	funnelhttp "go_wp/internal/module/funnel/http"
	fxhttp "go_wp/internal/module/fx/http"
	giftcardhttp "go_wp/internal/module/giftcard/http"
	i18nhttp "go_wp/internal/module/i18n/http"
	imbothttp "go_wp/internal/module/imbot/http"
	inventoryhttp "go_wp/internal/module/inventory/http"
	knowledgehttp "go_wp/internal/module/knowledge/http"
	l10nhttp "go_wp/internal/module/l10n/http"
	livechathttp "go_wp/internal/module/livechat/http"
	loyaltyhttp "go_wp/internal/module/loyalty/http"
	mailhttp "go_wp/internal/module/mail/http"
	masterdatahttp "go_wp/internal/module/masterdata/http"
	mediahttp "go_wp/internal/module/media/http"
	membershiphttp "go_wp/internal/module/membership/http"
	navigationhttp "go_wp/internal/module/navigation/http"
	orderhttp "go_wp/internal/module/order/http"
	overviewhttp "go_wp/internal/module/overview/http"
	pagehttp "go_wp/internal/module/page/http"
	paymenthttp "go_wp/internal/module/payment/http"
	presentationhttp "go_wp/internal/module/presentation/http"
	producthttp "go_wp/internal/module/product/http"
	projecthttp "go_wp/internal/module/project/http"
	pubhttp "go_wp/internal/module/publication/http"
	purchasehttp "go_wp/internal/module/purchase/http"
	securityhttp "go_wp/internal/module/security/http"
	seohttp "go_wp/internal/module/seo/http"
	skillhttp "go_wp/internal/module/skill/http"
	subscriptionhttp "go_wp/internal/module/subscription/http"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	userhttp "go_wp/internal/module/user/http"
	webhookhttp "go_wp/internal/module/webhook/http"
	workbenchhttp "go_wp/internal/module/workbench/http"
	"go_wp/pkg/modulekit"
)

// ModuleManifests 是组合根的显式模块清单（T38 阶段 2/3）。
//
// 不反射、不自动发现：新增模块在这里加一行，并由 cmd/module-info 与
// public/test/architecture 的模块门禁核对归属。
func ModuleManifests() []modulekit.Manifest {
	return []modulekit.Manifest{
		giftcardhttp.Manifest(), loyaltyhttp.Manifest(), affiliatehttp.Manifest(), subscriptionhttp.Manifest(), funnelhttp.Manifest(),
		adminhttp.Manifest(),
		aihttp.Manifest(),
		analyticshttp.Manifest(),
		artifacthttp.Manifest(),
		blockhttp.Manifest(),
		blueprinthttp.Manifest(),
		buildhttp.Manifest(),
		carthttp.Manifest(),
		commenthttp.Manifest(),
		contenthttp.Manifest(),
		contenttemplatehttp.Manifest(),
		correctionhttp.Manifest(),
		customerhttp.Manifest(),
		fxhttp.Manifest(),
		i18nhttp.Manifest(),
		imbothttp.Manifest(),
		inventoryhttp.Manifest(),
		knowledgehttp.Manifest(),
		l10nhttp.Manifest(),
		livechathttp.Manifest(),
		mailhttp.Manifest(),
		masterdatahttp.Manifest(),
		mediahttp.Manifest(),
		membershiphttp.Manifest(),
		navigationhttp.Manifest(),
		orderhttp.Manifest(),
		overviewhttp.Manifest(),
		pagehttp.Manifest(),
		paymenthttp.Manifest(),
		presentationhttp.Manifest(),
		producthttp.Manifest(),
		projecthttp.Manifest(),
		pubhttp.Manifest(),
		purchasehttp.Manifest(),
		seohttp.Manifest(),
		securityhttp.Manifest(),
		skillhttp.Manifest(),
		sysconfighttp.Manifest(),
		userhttp.Manifest(),
		webhookhttp.Manifest(),
		workbenchhttp.Manifest(),
	}
}

// ModuleSuites 是可选业务套件；不在任何套件里的模块是核心底座。
//
// 套件开关只影响装配/裁剪清单，不改变显式 Setup 的调用顺序；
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
