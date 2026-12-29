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
	publicationhttp "go_wp/internal/module/publication/http"
	purchasehttp "go_wp/internal/module/purchase/http"
	securityhttp "go_wp/internal/module/security/http"
	seohttp "go_wp/internal/module/seo/http"
	skillhttp "go_wp/internal/module/skill/http"
	subscriptionhttp "go_wp/internal/module/subscription/http"
	sysconfighttp "go_wp/internal/module/sysconfig/http"
	userhttp "go_wp/internal/module/user/http"
	webhookhttp "go_wp/internal/module/webhook/http"
	workbenchhttp "go_wp/internal/module/workbench/http"
)

// moduleRoutes 是主路由。普通后台模块只需在下表增加 admin(模块.Manifest, 模块.NewXxxModule)。
// 共享模块复用已接线的实例，独立模块用 module 就地声明额外依赖。读取清单时不执行构造。
func (w *moduleWiring) moduleRoutes() []moduleRoute {
	return []moduleRoute{
		// AI 自带工具先占用名称，再登记各域扩展。
		mounted(aihttp.Manifest, w.ai),
		mounted(imbothttp.Manifest, w.imbot),
		mounted(livechathttp.Manifest, w.livechat),
		mounted(adminhttp.Manifest, w.admin),
		mounted(sysconfighttp.Manifest, w.sysconfig),
		mounted(securityhttp.Manifest, w.security),
		mounted(fxhttp.Manifest, w.fx),
		module(overviewhttp.Manifest, func(w *moduleWiring) *overviewhttp.OverviewModule {
			return overviewhttp.NewOverviewModule(overviewhttp.OverviewDeps{
				Platform: w.platform, Projects: w.projects.Service, Stock: w.inventories.Service, Purchase: w.purchases.Service,
			})
		}),
		mounted(correctionhttp.Manifest, w.corrections),
		mounted(artifacthttp.Manifest, w.artifacts),
		mounted(publicationhttp.Manifest, w.publications),
		mounted(blueprinthttp.Manifest, w.blueprints),
		mounted(buildhttp.Manifest, w.builds),
		mounted(masterdatahttp.Manifest, w.masterdata),
		mounted(membershiphttp.Manifest, w.membership),
		mounted(orderhttp.Manifest, w.orders),
		mounted(paymenthttp.Manifest, w.payments),
		mounted(carthttp.Manifest, w.carts),
		mounted(giftcardhttp.Manifest, w.giftCards),
		module(loyaltyhttp.Manifest, func(w *moduleWiring) *loyaltyhttp.LoyaltyModule {
			return loyaltyhttp.NewLoyaltyModule(loyaltyhttp.LoyaltyDeps{
				Platform: w.platform, Projects: w.projects.Service, Sites: w.projects.Sites, Orders: w.orders.Service,
				PublicMiddleware: w.visitorWrites,
			})
		}),
		module(affiliatehttp.Manifest, func(w *moduleWiring) *affiliatehttp.AffiliateModule {
			return affiliatehttp.NewAffiliateModule(affiliatehttp.AffiliateDeps{
				Platform: w.platform, Projects: w.projects.Service, Sites: w.projects.Sites, Orders: w.orders.Service,
				PublicMiddleware: w.visitorWrites,
			})
		}),
		module(subscriptionhttp.Manifest, func(w *moduleWiring) *subscriptionhttp.SubscriptionModule {
			return subscriptionhttp.NewSubscriptionModule(subscriptionhttp.SubscriptionDeps{
				Platform: w.platform, Projects: w.projects.Service, Sites: w.projects.Sites, Orders: w.orders.Service,
				Products: w.products.Service, Payments: w.payments.Service, PublicMiddleware: w.visitorWrites,
			})
		}),
		module(funnelhttp.Manifest, func(w *moduleWiring) *funnelhttp.FunnelModule {
			return funnelhttp.NewFunnelModule(funnelhttp.FunnelDeps{
				Platform: w.platform, Projects: w.projects.Service, Sites: w.projects.Sites, Orders: w.orders.Service,
				Products: w.products.Service, Payments: w.payments.Service, PublicMiddleware: w.visitorWrites,
			})
		}),
		mounted(contenthttp.Manifest, w.content),
		mounted(commenthttp.Manifest, w.comments),
		mounted(analyticshttp.Manifest, w.analytics),
		mounted(seohttp.Manifest, w.seo),
		mounted(knowledgehttp.Manifest, w.knowledge),
		mounted(skillhttp.Manifest, w.skill),
		mounted(workbenchhttp.Manifest, w.workbench),
		mounted(userhttp.Manifest, w.users),
		mounted(customerhttp.Manifest, w.customers),
		mounted(projecthttp.Manifest, w.projects),
		mounted(mediahttp.Manifest, w.media),
		mounted(mailhttp.Manifest, w.mail),
		mounted(webhookhttp.Manifest, w.webhooks),
		mounted(inventoryhttp.Manifest, w.inventories),
		mounted(purchasehttp.Manifest, w.purchases),
		mounted(producthttp.Manifest, w.products),
		mounted(contenttemplatehttp.Manifest, w.templates),
		mounted(blockhttp.Manifest, w.blocks),
		mounted(navigationhttp.Manifest, w.navigation),
		mounted(pagehttp.Manifest, w.page),
		mounted(presentationhttp.Manifest, w.presentations),
		module(i18nhttp.Manifest, func(w *moduleWiring) *i18nhttp.Module {
			return i18nhttp.NewModule(i18nhttp.Deps{Platform: w.platform, Pages: w.pageSvc, Dict: w.sysconfig.Service})
		}),
		mounted(l10nhttp.Manifest, w.l10nCenter),
		// 新增普通后台模块在此登记。
	}
}
