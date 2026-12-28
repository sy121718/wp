// Package optional 定义站点允许编译到可选组件的能力；组件自身的选项不能扩大允许范围。
package optional

import "go_wp/pkg/builder/core"

type Options struct {
	OrderTracking    bool
	Reorder          bool
	RecentlyViewed   bool
	ShippingProgress bool

	Wishlist      bool
	Compare       bool
	MemberContent bool
	GiftCard      bool
	Loyalty       bool
	Affiliate     bool
	Subscription  bool
	Funnel        bool
}

var key = core.NewAttachmentKey[Options]("builder.optional")

func Option(o Options) func(*core.RenderContext) {
	return func(ctx *core.RenderContext) { core.SetAttachment(ctx, key, o) }
}

func Of(ctx *core.RenderContext) Options {
	v, _ := core.Attachment(ctx, key)
	return v
}
