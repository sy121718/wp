package commerceport

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/optional"
)

// FeatureOption 将站点开关的只读快照传入本次构建，文档属性只影响当前实例。
func FeatureOption(mask projectcontract.FeatureSet) func(*core.RenderContext) {
	return optional.Option(optional.Options{
		OrderTracking:    mask.Has(projectcontract.FeatureOrderTracking),
		Reorder:          mask.Has(projectcontract.FeatureReorder),
		RecentlyViewed:   mask.Has(projectcontract.FeatureRecentlyViewed),
		ShippingProgress: mask.Has(projectcontract.FeatureShippingProgress),

		Wishlist:      mask.Has(projectcontract.FeatureWishlist),
		Compare:       mask.Has(projectcontract.FeatureCompare),
		MemberContent: mask.Has(projectcontract.FeatureMemberContent),
		GiftCard:      mask.Has(projectcontract.FeatureGiftCard),
		Loyalty:       mask.Has(projectcontract.FeatureLoyalty),
		Affiliate:     mask.Has(projectcontract.FeatureAffiliate),
		Subscription:  mask.Has(projectcontract.FeatureSubscription),
		Funnel:        mask.Has(projectcontract.FeatureFunnel),
	})
}
