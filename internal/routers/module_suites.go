package routers

import (
	adminhttp "go_wp/internal/module/admin/inbound/http"
	affiliatehttp "go_wp/internal/module/affiliate/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	correctionhttp "go_wp/internal/module/correction/inbound/http"
	customerhttp "go_wp/internal/module/customer/inbound/http"
	funnelhttp "go_wp/internal/module/funnel/inbound/http"
	fxhttp "go_wp/internal/module/fx/inbound/http"
	giftcardhttp "go_wp/internal/module/giftcard/inbound/http"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	imbothttp "go_wp/internal/module/imbot/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	l10nhttp "go_wp/internal/module/l10n/inbound/http"
	livechathttp "go_wp/internal/module/livechat/inbound/http"
	loyaltyhttp "go_wp/internal/module/loyalty/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	overviewhttp "go_wp/internal/module/overview/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	pubhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	securityhttp "go_wp/internal/module/security/inbound/http"
	seohttp "go_wp/internal/module/seo/inbound/http"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	subscriptionhttp "go_wp/internal/module/subscription/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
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
