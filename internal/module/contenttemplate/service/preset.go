package contenttemplateservice

import (
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	json "go_wp/pkg/jsonx"
	"strings"
)

// DeleteRequestOf 统一单条和批量删除表单的目标，拒绝混用两种输入形态。
func DeleteRequestOf(form *contenttemplatedto.DeleteForm) (*contenttemplatedto.BulkDeleteReq, error) {
	id := strings.TrimSpace(form.ID)
	if (id == "") == (len(form.IDs) == 0) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	if id != "" {
		return &contenttemplatedto.BulkDeleteReq{IDs: []string{id}}, nil
	}
	return &contenttemplatedto.BulkDeleteReq{IDs: form.IDs}, nil
}

// PresetRequestOf 用表单选择的实体和角色构造带初始文档的创建请求。
func PresetRequestOf(form *contenttemplatedto.TemplateCreateFormReq) (*contenttemplatedto.CreateReq, error) {
	name, entityType := strings.TrimSpace(form.Name), strings.TrimSpace(form.EntityType)
	if name == "" || entityType == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	role := resolveDefaultTemplateRole(entityType, form.TemplateRole)
	return &contenttemplatedto.CreateReq{
		EntityType: entityType, Name: name, TemplateRole: role,
		ProjectID:     strings.TrimSpace(form.ProjectID),
		DraftDocument: json.RawMessage(defaultTemplateDocument(entityType, role)),
	}, nil
}

// ArticleDetailPreset 返回新建文章详情模板的初始文档。
func ArticleDetailPreset() json.RawMessage { return json.RawMessage(defaultArticleDetailDocument) }

// defaultArticleDetailDocument 与 public/schema/defaults.sql 的文章默认详情模板一致
// （seed 159 等价物）：新建工程在下次 schema.Apply 之前没有默认模板，本入口用它作为起点。
const defaultArticleDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-header","type":"core.articleHeader","props":{"dataMode":"current","layout":"stacked","titleTag":"h1","showCategory":true,"showExcerpt":true,"showAuthor":true,"showDate":true,"showReadTime":true,"showImage":true,"showShare":true}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"preset":{"desktop":"2-1"},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-author","type":"core.authorBox","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}`

const defaultProductDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pd-section","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pd-main-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"pd-gallery","type":"core.productGallery","props":{"dataMode":"current","thumbPos":"bottom","mainRatio":"1:1","enableZoom":true,"enableLightbox":true}},{"id":"pd-buy-col","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.25rem"}}},"children":[{"id":"pd-summary","type":"core.productSummary","props":{"dataMode":"current","titleTag":"h1","currency":"¥","showCategory":true,"showBrand":true,"showRating":true,"showSku":true,"showExcerpt":true,"showShare":true,"showGuarantees":true}},{"id":"pd-selector","type":"core.productSelector","props":{"swatchStyle":"pill","optionsField":"product.options","variantsField":"product.variants","currency":"¥"}},{"id":"pd-atc","type":"core.addToCart","props":{"showQuantity":true,"showBuyNow":true}}]}]},{"id":"pd-tabs","type":"core.productTabsSection","props":{"dataMode":"current","navStyle":"underline"}}]}]}`

const (
	defaultHeaderDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hdr-wrap","type":"core.container","props":{"tag":"header","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"hdr-brand","type":"core.heading","props":{"text":"站点名称","level":3}},{"id":"hdr-cta","type":"core.button","props":{"text":"立即选购","action":"internal","value":"/products"}}]}]}`
	defaultFooterDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ftr-wrap","type":"core.container","props":{"tag":"footer","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"ftr-copy","type":"core.text","props":{"text":"© 2026 版权所有"}}]}]}`
	defaultAnnouncementDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ann-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"center"}}},"children":[{"id":"ann-text","type":"core.text","props":{"text":"新品上线：全场满减优惠限时开启"}}]}]}`
	defaultPopupDocument        = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pop-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem"}}},"children":[{"id":"pop-title","type":"core.heading","props":{"text":"新客专属礼遇","level":2}},{"id":"pop-desc","type":"core.text","props":{"text":"立即订阅获取首单专属优惠。"}},{"id":"pop-btn","type":"core.button","props":{"text":"立即领取","action":"internal","value":"/products"}}]}]}`
	defaultProductArchiveDoc    = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"pa-title","type":"core.heading","props":{"text":"全部商品","level":1}},{"id":"pa-list","type":"core.productList","props":{"collectionSource":"content:product","limit":12,"columns":4,"showPrice":true,"showBadge":true}}]}]}`
	defaultArticleArchiveDoc    = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"aa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"aa-title","type":"core.heading","props":{"text":"资讯专栏","level":1}},{"id":"aa-list","type":"core.articleList","props":{"collectionSource":"content:article","limit":12,"columns":3,"showExcerpt":true,"showDate":true}}]}]}`
	defaultCartDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"cart-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"cart-title","type":"core.heading","props":{"text":"购物车","level":1}},{"id":"cart-main","type":"core.cartSection","props":{}}]}]}`
	defaultCheckoutDocument     = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"chk-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"chk-title","type":"core.heading","props":{"text":"订单结算","level":1}},{"id":"chk-main","type":"core.checkoutForm","props":{}}]}]}`
	defaultOrdersDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ord-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"ord-title","type":"core.heading","props":{"text":"我的订单","level":1}},{"id":"ord-main","type":"core.orderList","props":{}}]}]}`
	defaultAccountDocument      = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"acc-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"acc-title","type":"core.heading","props":{"text":"会员中心","level":1}},{"id":"acc-main","type":"core.userForms","props":{"mode":"login"}}]}]}`
	defaultSearchDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sch-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"sch-title","type":"core.heading","props":{"text":"搜索结果","level":1}},{"id":"sch-main","type":"core.searchResults","props":{}}]}]}`
	defaultNotFoundDocument     = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"nf-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem","align":"center"}}},"children":[{"id":"nf-title","type":"core.heading","props":{"text":"404 页面未找到","level":1}},{"id":"nf-desc","type":"core.text","props":{"text":"抱歉，您访问的页面已移动或不存在。"}},{"id":"nf-btn","type":"core.button","props":{"text":"返回首页","action":"internal","value":"/"}}]}]}`
)

func resolveDefaultTemplateRole(entityType, role string) string {
	r := strings.TrimSpace(role)
	if r != "" {
		return r
	}
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeCommerce:
		return contenttemplatecontract.TemplateRoleCart
	case contenttemplatecontract.EntityTypeSystem:
		return contenttemplatecontract.TemplateRoleNotFound
	default:
		return contenttemplatecontract.TemplateRoleDetail
	}
}

func defaultTemplateDocument(entityType, role string) string {
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeHeader:
		return defaultHeaderDocument
	case contenttemplatecontract.EntityTypeFooter:
		return defaultFooterDocument
	case contenttemplatecontract.EntityTypeAnnouncement:
		return defaultAnnouncementDocument
	case contenttemplatecontract.EntityTypePopup:
		return defaultPopupDocument
	case "product":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultProductArchiveDoc
		}
		return defaultProductDetailDocument
	case "article":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultArticleArchiveDoc
		}
		return defaultArticleDetailDocument
	case contenttemplatecontract.EntityTypeCommerce:
		switch role {
		case contenttemplatecontract.TemplateRoleCheckout:
			return defaultCheckoutDocument
		case contenttemplatecontract.TemplateRoleOrders:
			return defaultOrdersDocument
		case contenttemplatecontract.TemplateRoleAccount:
			return defaultAccountDocument
		default:
			return defaultCartDocument
		}
	case contenttemplatecontract.EntityTypeSystem:
		if role == contenttemplatecontract.TemplateRoleSearch {
			return defaultSearchDocument
		}
		return defaultNotFoundDocument
	default:
		return defaultArticleArchiveDoc
	}
}
