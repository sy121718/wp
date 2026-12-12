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

//go:embed content-article-detail-journal.v1.json
var contentArticleDetailJournalV1 []byte

//go:embed content-article-detail-docs.v1.json
var contentArticleDetailDocsV1 []byte

//go:embed commerce-goods-card.v1.json
var commerceGoodsCardV1 []byte

//go:embed content-post-card.v1.json
var contentPostCardV1 []byte

type businessPresetEntry struct {
	meta     BusinessPreset
	document []byte
}

var businessPresetEntries = []businessPresetEntry{{
	meta: BusinessPreset{PresetKey: "commerce.product-center", PresetVersion: 1,
		Label: "商品中心", Description: "按当前站点的已发布商品展示分页目录并链接到详情。", Category: "commerce", Kind: PresetKindBlock},
	document: commerceProductCenterV1,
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
