package presets

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"go_wp/pkg/builder"

	json "go_wp/pkg/jsonx"
)

// BusinessPreset 是工作台预设目录里的一条元数据。
//
// Kind 区分两类：block 是可拖入画布的局部组合区块；template 是文档级云模板，
// 选中后按 EntityType + TemplateRole 直接套用成内容模板的初始文档。
type BusinessPreset struct {
	PresetKey     string `json:"presetKey"`
	PresetVersion int    `json:"presetVersion"`
	Label         string `json:"label"`
	Description   string `json:"description,omitempty"`
	Category      string `json:"category,omitempty"`
	Kind          string `json:"kind,omitempty"`
	EntityType    string `json:"entityType,omitempty"`
	TemplateRole  string `json:"templateRole,omitempty"`
}

const (
	// PresetKindBlock 是可拖入画布的局部组合区块。
	PresetKindBlock = "block"
	// PresetKindTemplate 是文档级云模板，带实体类型与模板角色。
	PresetKindTemplate = "template"
)

//go:embed commerce-product-center.v1.json
var commerceProductCenterV1 []byte

//go:embed commerce-product-market.v1.json
var commerceProductMarketV1 []byte

//go:embed commerce-product-gallery.v1.json
var commerceProductGalleryV1 []byte

//go:embed commerce-product-directory.v1.json
var commerceProductDirectoryV1 []byte

//go:embed commerce-product-lookbook.v1.json
var commerceProductLookbookV1 []byte

//go:embed commerce-product-shelves.v1.json
var commerceProductShelvesV1 []byte

//go:embed commerce-product-pricefinder.v1.json
var commerceProductPricefinderV1 []byte

//go:embed commerce-cart-checkout.v1.json
var commerceCartCheckoutV1 []byte

//go:embed user-account.v1.json
var userAccountV1 []byte

//go:embed commerce-orders.v1.json
var commerceOrdersV1 []byte

//go:embed commerce-product-detail-classic.v1.json
var commerceProductDetailClassicV1 []byte

//go:embed commerce-product-detail-magazine.v1.json
var commerceProductDetailMagazineV1 []byte

//go:embed commerce-product-detail-industrial.v1.json
var commerceProductDetailIndustrialV1 []byte

//go:embed commerce-product-detail-diptych.v1.json
var commerceProductDetailDiptychV1 []byte

//go:embed commerce-product-detail-triptych.v1.json
var commerceProductDetailTriptychV1 []byte

//go:embed commerce-product-detail-handbook.v1.json
var commerceProductDetailHandbookV1 []byte

//go:embed content-article-detail-journal.v1.json
var contentArticleDetailJournalV1 []byte

//go:embed content-article-detail-docs.v1.json
var contentArticleDetailDocsV1 []byte

//go:embed commerce-goods-card.v1.json
var commerceGoodsCardV1 []byte

//go:embed content-post-card.v1.json
var contentPostCardV1 []byte

//go:embed layout-header-minimal.v1.json
var layoutHeaderMinimalV1 []byte

//go:embed layout-header-centered.v1.json
var layoutHeaderCenteredV1 []byte

//go:embed layout-header-floating-glass.v1.json
var layoutHeaderFloatingGlassV1 []byte

//go:embed layout-header-dark-geek.v1.json
var layoutHeaderDarkGeekV1 []byte

//go:embed layout-header-fullscreen.v1.json
var layoutHeaderFullscreenV1 []byte

//go:embed layout-header-commerce-mega.v1.json
var layoutHeaderCommerceMegaV1 []byte

//go:embed layout-footer-minimal.v1.json
var layoutFooterMinimalV1 []byte

//go:embed layout-footer-giant-brand.v1.json
var layoutFooterGiantBrandV1 []byte

//go:embed layout-footer-marquee.v1.json
var layoutFooterMarqueeV1 []byte

//go:embed layout-footer-cta-banded.v1.json
var layoutFooterCtaBandedV1 []byte

//go:embed layout-footer-commerce-trust.v1.json
var layoutFooterCommerceTrustV1 []byte

//go:embed layout-footer-floating-dock.v1.json
var layoutFooterFloatingDockV1 []byte

type businessPresetEntry struct {
	meta     BusinessPreset
	document []byte
}

var businessPresetEntries = []businessPresetEntry{{
	meta: BusinessPreset{PresetKey: "commerce.product-center", PresetVersion: 1,
		Label: "商品中心", Description: "按当前站点的已发布商品展示分页目录并链接到详情。", Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductCenterV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-market", PresetVersion: 1,
		Label: "商品中心 · 双列商城", Description: "手机双列方图，突出价格和商品名称，适合快速浏览多个品类。", Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductMarketV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-gallery", PresetVersion: 1,
		Label: "商品中心 · 品牌橱窗", Description: "手机单列竖幅大图，展示品牌和商品细节，支持快速预览。", Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductGalleryV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-directory", PresetVersion: 1,
		Label: "商品中心 · 选型清单", Description: "小图横排展示品牌、标签和价格，可按商品属性筛选，适合逐项选型。", Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductDirectoryV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-lookbook", PresetVersion: 1,
		Label: "商品中心 · 新品画册", Description: "双列横幅按上新时间排列，悬停切换附图，顶部可展开筛选。",
		Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductLookbookV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-shelves", PresetVersion: 1,
		Label: "商品中心 · 品牌货架", Description: "左栏按品牌和属性筛选，桌面五列居中陈列，手机双列。",
		Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductShelvesV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-pricefinder", PresetVersion: 1,
		Label: "商品中心 · 按价选购", Description: "按价格升序浏览，可用右侧价格档位缩小范围，对照现价与原价。",
		Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductPricefinderV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.cart-checkout", PresetVersion: 1,
		Label: "购物车与结算", Description: "完整的商品确认、收货信息与订单结果流程。", Category: "commerce", Kind: "block"},
	document: commerceCartCheckoutV1,
}, {
	meta: BusinessPreset{PresetKey: "user.account", PresetVersion: 1,
		Label: "账号中心", Description: "登录注册、找回密码、资料与登录设备的一体账号流程。", Category: "account", Kind: "block"},
	document: userAccountV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.orders", PresetVersion: 1,
		Label: "订单与售后", Description: "账号登录、订单详情、退货申请与售后进度的完整流程。", Category: "commerce", Kind: "block"},
	document: commerceOrdersV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-classic", PresetVersion: 1,
		Label: "经典双栏·商品详情", Description: "左图右购双栏，价格与规格信息集中在一张购买卡里。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailClassicV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-magazine", PresetVersion: 1,
		Label: "杂志视觉流·商品详情", Description: "全宽主图与居中标题，长文描述与购买区并排。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailMagazineV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-industrial", PresetVersion: 1,
		Label: "参数工业风·商品详情", Description: "型号与订货号前置，参数分组卡片突出技术规格。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailIndustrialV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-diptych", PresetVersion: 1,
		Label: "双图画廊·商品详情", Description: "并排竖幅展示细节，图下分栏排列介绍和购买操作，适合服装与家居。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailDiptychV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-triptych", PresetVersion: 1,
		Label: "三栏选购·商品详情", Description: "左侧商品说明、中间图集、右侧规格与价格，下方分签查看详情和参数。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailTriptychV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.product-detail-handbook", PresetVersion: 1,
		Label: "折叠手册·商品详情", Description: "主图与附图组合展示，购买操作下方就近展开说明和参数。",
		Category: "commerce", Kind: PresetKindTemplate, EntityType: "product", TemplateRole: "detail"},
	document: commerceProductDetailHandbookV1,
}, {
	meta: BusinessPreset{PresetKey: "content.article-detail-journal", PresetVersion: 1,
		Label: "杂志文·文章详情", Description: "大标题与封面图开头，单栏长文阅读，标签与上下文导航收尾。",
		Category: "content", Kind: PresetKindTemplate, EntityType: "article", TemplateRole: "detail"},
	document: contentArticleDetailJournalV1,
}, {
	meta: BusinessPreset{PresetKey: "content.article-detail-docs", PresetVersion: 1,
		Label: "文档风·文章详情", Description: "左侧常驻目录配正文，适合说明与手册类长文。",
		Category: "content", Kind: PresetKindTemplate, EntityType: "article", TemplateRole: "detail"},
	document: contentArticleDetailDocsV1,
}, {
	meta: BusinessPreset{PresetKey: "commerce.goods-card", PresetVersion: 1,
		Label: "商品卡片", Description: "图 + 名称 + 价格的三段卡片，可直接放进商品集合循环。",
		Category: "commerce", Kind: PresetKindBlock},
	document: commerceGoodsCardV1,
}, {
	meta: BusinessPreset{PresetKey: "content.post-card", PresetVersion: 1,
		Label: "文章卡片", Description: "封面 + 分类 + 标题 + 摘要的文章卡片，适合文章集合循环。",
		Category: "content", Kind: PresetKindBlock},
	document: contentPostCardV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-minimal", PresetVersion: 1,
		Label: "页眉 · 极简纯白单行", Description: "纯白留白吸顶单行页眉：左品牌标志，右精简四项导航与圆角主按钮。",
		Category: "header", Kind: "header"},
	document: layoutHeaderMinimalV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-centered", PresetVersion: 1,
		Label: "页眉 · 居中标志对称", Description: "经典三栏居中对称页眉：左导航、中大字标志、右搜索与购物袋抽屉。",
		Category: "header", Kind: "header"},
	document: layoutHeaderCenteredV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-floating-glass", PresetVersion: 1,
		Label: "页眉 · 悬浮液态玻璃胶囊", Description: "炫酷悬浮液态玻璃胶囊吸顶导航，自带磁吸果冻主按钮。",
		Category: "header", Kind: "header"},
	document: layoutHeaderFloatingGlassV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-dark-geek", PresetVersion: 1,
		Label: "页眉 · 暗夜极客信号栏", Description: "暗夜极客吸顶导航：含呼吸信号状态灯、弹窗搜索与磁吸高亮按钮。",
		Category: "header", Kind: "header"},
	document: layoutHeaderDarkGeekV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-fullscreen", PresetVersion: 1,
		Label: "页眉 · 全屏大字抽屉", Description: "极简画廊风页眉：常驻品牌标与全屏大字汉堡展开菜单。",
		Category: "header", Kind: "header"},
	document: layoutHeaderFullscreenV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.header-commerce-mega", PresetVersion: 1,
		Label: "页眉 · 电商双层全功能", Description: "电商旗舰双层页眉：公告条揭开优惠码 + 内联搜索框 + 账号与购物车抽屉 + 分类导航。",
		Category: "header", Kind: "header"},
	document: layoutHeaderCommerceMegaV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-minimal", PresetVersion: 1,
		Label: "页脚 · 极简单行", Description: "浅灰底紧凑单行页脚：左版权、中精简链接、右社交图标圆钮。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterMinimalV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-giant-brand", PresetVersion: 1,
		Label: "页脚 · 巨幕品牌大字", Description: "炫酷暗黑画廊风页脚：上方三栏链接，中部巨幕品牌大字标题，底部版权与返回首页。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterGiantBrandV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-marquee", PresetVersion: 1,
		Label: "页脚 · 动态跑马灯宣言", Description: "深炭微粒纹理尾栏：无限横向大字跑马灯标语 + 双行动按钮转化带 + 社交与版权。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterMarqueeV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-cta-banded", PresetVersion: 1,
		Label: "页脚 · 转化横幅双层", Description: "双层高转化页脚：上层圆角深靛蓝 CTA 卡片 + 下层四列结构化导航。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterCtaBandedV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-commerce-trust", PresetVersion: 1,
		Label: "页脚 · 电商服务保障五栏", Description: "电商高信任度页脚：顶部 4 列履约保障图标卡 + 商城导航与内联优惠订阅表单。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterCommerceTrustV1,
}, {
	meta: BusinessPreset{PresetKey: "layout.footer-floating-dock", PresetVersion: 1,
		Label: "页脚 · 极客悬浮 Dock 尾栏", Description: "暗夜极客尾栏（预留底部安全留白）+ 底部居中固定悬停放大的 macOS 风格 Dock 导航栏。",
		Category: "footer", Kind: "footer"},
	document: layoutFooterFloatingDockV1,
}}

func BusinessPresets() []BusinessPreset {
	out := make([]BusinessPreset, len(businessPresetEntries))
	for i, entry := range businessPresetEntries {
		out[i] = entry.meta
	}
	return out
}

type BusinessPresetRegistry struct{}

func (BusinessPresetRegistry) ResolvePreset(_ context.Context, key string, version int) (json.RawMessage, error) {
	for _, entry := range businessPresetEntries {
		if entry.meta.PresetKey == key && entry.meta.PresetVersion == version {
			page, err := builder.ParsePage(entry.document)
			if err != nil {
				return nil, fmt.Errorf("受控预设%s版本%d解析失败: %w", key, version, err)
			}
			if err := builder.ValidatePage(page); err != nil {
				return nil, fmt.Errorf("受控预设%s版本%d无效: %w", key, version, err)
			}
			return append(json.RawMessage(nil), entry.document...), nil
		}
	}
	return nil, ErrPresetUnavailable
}

// ErrPresetUnavailable 表示受控预设不存在。
var ErrPresetUnavailable = errors.New("受控预设不可用")
