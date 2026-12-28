package projectcontract

// FeatureSet 为工程与站点持久化的功能位集。已发布的位不重排、不复用。
type FeatureSet uint64

const (
	FeatureGiftCard FeatureSet = 1 << iota
	FeatureMemberContent
	FeatureWishlist
	FeatureCompare
	FeatureLoyalty
	FeatureAffiliate
	FeatureSubscription
	FeatureFunnel
	FeatureRecovery
	FeatureTax
	FeatureCouponBatch
	FeatureTracking
	FeaturePricing
	FeatureBundle
	FeatureBogo
	FeatureFormNotify
	FeatureFormSpam
	FeatureMediaSitemap
	FeatureSEOAudit
	FeatureMediaOptimize
	FeatureOrderTracking
	FeatureReorder
	FeatureRecentlyViewed
	FeatureShippingProgress

	FeatureAll FeatureSet = (1 << iota) - 1
	// FeatureProjectOnly 仅由工程控制，不能在站点单独授权。
	FeatureProjectOnly = FeatureMediaOptimize | FeatureCouponBatch
)

// Has 判断至少一项功能已启用。
func (set FeatureSet) Has(mask FeatureSet) bool { return set&mask != 0 }

// FeatureReader 从不可变快照读取功能。空站点读工程设置，指定站点取工程与本站的交集。
// 工程独占的功能无需有效站点，其余枚举只返回存在有效站点的范围。订阅立即收到当前状态，此后仅在是否有可运行站点变化时触发。
type FeatureReader interface {
	Features(project, site string) FeatureSet
	FeatureProjects(mask FeatureSet) []string
	FeatureSites(project string, mask FeatureSet) []string
	WatchFeatures(mask FeatureSet, notify func(bool)) func()
}
