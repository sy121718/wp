package routers

import (
	"go_wp/pkg/modulekit"

	adminhttp "go_wp/internal/module/admin/http"
	affiliatehttp "go_wp/internal/module/affiliate/http"
	aihttp "go_wp/internal/module/ai/http"
	analyticshttp "go_wp/internal/module/analytics/http"
	artifacthttp "go_wp/internal/module/artifact/http"
	blockhttp "go_wp/internal/module/block/http"
	blueprinthttp "go_wp/internal/module/blueprint/http"
	buildhttp "go_wp/internal/module/build/http"
	businessentityhttp "go_wp/internal/module/businessentity/http"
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

//go:generate go run ../../cmd/module-wire

// ModuleManifests 是主路由的唯一模块清单。新增模块在此登记一项，再运行 go run ./cmd/wp wire。
// 清单顺序决定挂载顺序，构造顺序由依赖决定。读取清单不构造业务服务。
func ModuleManifests() []modulekit.Manifest {
	return []modulekit.Manifest{
		// AI 自带工具先占用名称，再登记各域扩展。
		aihttp.Manifest(),
		imbothttp.Manifest(),
		livechathttp.Manifest(),
		adminhttp.Manifest(),
		businessentityhttp.Manifest(),
		sysconfighttp.Manifest(),
		securityhttp.Manifest(),
		fxhttp.Manifest(),
		overviewhttp.Manifest(),
		correctionhttp.Manifest(),
		artifacthttp.Manifest(),
		publicationhttp.Manifest(),
		blueprinthttp.Manifest(),
		buildhttp.Manifest(),
		masterdatahttp.Manifest(),
		membershiphttp.Manifest(),
		orderhttp.Manifest(),
		paymenthttp.Manifest(),
		carthttp.Manifest(),
		giftcardhttp.Manifest(),
		loyaltyhttp.Manifest(),
		affiliatehttp.Manifest(),
		subscriptionhttp.Manifest(),
		funnelhttp.Manifest(),
		contenthttp.Manifest(),
		commenthttp.Manifest(),
		analyticshttp.Manifest(),
		seohttp.Manifest(),
		knowledgehttp.Manifest(),
		skillhttp.Manifest(),
		workbenchhttp.Manifest(),
		userhttp.Manifest(),
		customerhttp.Manifest(),
		projecthttp.Manifest(),
		mediahttp.Manifest(),
		mailhttp.Manifest(),
		webhookhttp.Manifest(),
		inventoryhttp.Manifest(),
		purchasehttp.Manifest(),
		producthttp.Manifest(),
		contenttemplatehttp.Manifest(),
		blockhttp.Manifest(),
		navigationhttp.Manifest(),
		pagehttp.Manifest(),
		presentationhttp.Manifest(),
		i18nhttp.Manifest(),
		l10nhttp.Manifest(),
	}
}
